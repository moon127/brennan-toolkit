package tagwrite

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// fileKind is how a kind of file keeps its tags.
type fileKind int

const (
	kindMP3  fileKind = iota // an ID3v2 tag at the start
	kindFLAC                 // metadata blocks at the start
	kindAIFF                 // an ID3v2 tag in an "ID3 " chunk, anywhere
	kindMP4                  // iTunes tags in the moov atom, anywhere
)

// kindByName is the kind a file's name says it is (Supported has checked
// it's so).
func kindByName(path string) fileKind {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".flac":
		return kindFLAC
	case ".aif", ".aiff", ".aifc":
		return kindAIFF
	case ".m4a", ".mp4", ".m4b":
		return kindMP4
	}
	return kindMP3
}

// isFLAC is for the tests' helpers.
func isFLAC(path string) bool { return kindByName(path) == kindFLAC }

// layout is where a file keeps its tag data, and how new tag data goes in:
// in place of the bytes from start to end. Everything else is copied.
type layout struct {
	kind       fileKind
	start, end int64 // the tag data's place
	size       int64 // the file's
	// AIFF: the chunk's name as it was ("ID3 " or "id3 "), and the FORM
	// header's type ("AIFF" or "AIFC").
	chunk, form string
}

// piece is part of a new file: data, or the original's bytes from..to.
type piece struct {
	data     []byte
	from, to int64
}

// pieces is the new file, with head as its tag data.
func (l layout) pieces(head []byte) ([]piece, error) {
	switch l.kind {
	case kindAIFF:
		var chunk []byte
		if len(head) > 0 {
			chunk = binary.BigEndian.AppendUint32([]byte(l.chunk), uint32(len(head)))
			chunk = append(chunk, head...)
			if len(head)%2 == 1 {
				chunk = append(chunk, 0) // chunks are an even length
			}
		}
		size := l.size - (l.end - l.start) + int64(len(chunk))
		if size-8 > 1<<32-1 {
			return nil, errors.New("it would be too big for an AIFF file")
		}
		hdr := binary.BigEndian.AppendUint32([]byte("FORM"), uint32(size-8))
		hdr = append(hdr, l.form...)
		return []piece{{data: hdr}, {from: 12, to: l.start}, {data: chunk}, {from: l.end, to: l.size}}, nil
	case kindMP4:
		return []piece{{from: 0, to: l.start}, {data: head}, {from: l.end, to: l.size}}, nil
	}
	return []piece{{data: head}, {from: l.end, to: l.size}}, nil
}

// parse reads tag data as this kind of file keeps it, at the layout's
// start; n is how much of b it is.
func (l layout) parse(b []byte) (ts tagSet, n int, err error) {
	switch l.kind {
	case kindFLAC:
		return parseFLAC(b)
	case kindMP4:
		return parseMP4(b, l.start)
	}
	return parseID3(b)
}

// reparse reads new tag data back, which must be whole.
func (l layout) reparse(head []byte) (tagSet, error) {
	ts, n, err := l.parse(head)
	if err == nil && n != len(head) {
		err = errors.New("its new tags didn't read back whole")
	}
	return ts, err
}

// open reads a file's tags, where they are (l), and the SHA-256 of their
// data.
//
// Its tags must come out of this code byte for byte as they went in when
// nothing is changed, or they're refused: only then can a change be undone
// exactly, and nothing in them be lost unseen (data past the last frame, a
// frame size misread, padding in an unusual place).
func open(path string) (ts tagSet, l layout, hash []byte, err error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, layout{}, nil, plainOS(err)
	}
	defer func() { _ = f.Close() }()
	st, err := f.Stat()
	if err != nil {
		return nil, layout{}, nil, plainOS(err)
	}
	l = layout{kind: kindByName(path), size: st.Size()}
	var head []byte
	switch l.kind {
	case kindAIFF:
		head, err = l.readAIFF(f)
	case kindMP4:
		head, err = l.readMP4(f)
	default:
		head, err = readHead(f, l.kind == kindFLAC)
	}
	if err != nil {
		if errors.Is(err, ErrUnsupported) {
			return nil, layout{}, nil, err
		}
		if errors.Is(err, errLayout) {
			return nil, layout{}, nil, fmt.Errorf("%w: %w", ErrUnsupported, err)
		}
		return nil, layout{}, nil, plainOS(err)
	}
	var n int
	ts, n, err = l.parse(head)
	switch {
	case err != nil:
	case l.kind == kindMP3:
		l.end = int64(n)
		err = mpegAt(f, int64(n))
	case l.kind == kindFLAC:
		l.end = int64(n)
	case n != len(head):
		err = errors.New("there's data after them in their chunk")
	}
	if err != nil {
		return nil, layout{}, nil, fmt.Errorf("%w: %w", ErrUnsupported, err)
	}
	if again, err := ts.bytes(); err != nil || !bytes.Equal(again, head[:n]) {
		return nil, layout{}, nil, fmt.Errorf("%w: they're laid out in a way this can't rewrite exactly "+
			"(data after the last tag, or padding in an unusual place)", ErrUnsupported)
	}
	return ts, l, sum(head[:n]), nil
}

// errLayout marks a file laid out in a way that can't be rewritten.
var errLayout = errors.New("layout")

// layoutError is a reason a file can't be rewritten, said plainly.
func layoutError(msg string) error { return plainError{msg, errLayout} }

// mpegAt checks MPEG audio starts at off: what follows an MP3's ID3 tag.
func mpegAt(f *os.File, off int64) error {
	b := make([]byte, 2)
	if _, err := f.ReadAt(b, off); err != nil || b[0] != 0xff || b[1]&0xe0 != 0xe0 {
		if off == 0 {
			return errors.New("it doesn't start with MP3 sound (it may be another kind of file named .mp3, or have something else at its start)")
		}
		return errors.New("its sound doesn't start where its tags end, as an MP3's should")
	}
	return nil
}

// at reads n bytes at off, or fewer at the end of the file.
func at(f *os.File, off int64, n int) ([]byte, error) {
	b := make([]byte, n)
	k, err := f.ReadAt(b, off)
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	return b[:k], nil
}

// readHead reads the file's tag data: a FLAC file's metadata blocks, or an
// ID3v2 tag.
func readHead(f *os.File, flac bool) ([]byte, error) {
	if !flac {
		h, err := at(f, 0, 10)
		if err != nil || len(h) < 10 || string(h[:3]) != "ID3" || syncsafe(h[6:10]) < 0 {
			return h, err
		}
		n := 10 + syncsafe(h[6:10])
		if n > maxHead {
			return nil, fmt.Errorf("%w: they're over 64 MB", ErrUnsupported)
		}
		return at(f, 0, n)
	}
	off := int64(4)
	for {
		h, err := at(f, off, 4)
		if err != nil {
			return nil, err
		}
		if len(h) < 4 {
			break
		}
		off += 4 + (int64(h[1])<<16 | int64(h[2])<<8 | int64(h[3]))
		if off > maxHead {
			return nil, fmt.Errorf("%w: they're over 64 MB", ErrUnsupported)
		}
		if h[0]&0x80 != 0 {
			break
		}
	}
	return at(f, 0, int(off))
}

// readAIFF finds an AIFF file's ID3 chunk and reads its tag; a file with
// none gets one at the end. The chunks must fill the file exactly.
func (l *layout) readAIFF(f *os.File) ([]byte, error) {
	h, err := at(f, 0, 12)
	if err != nil {
		return nil, err
	}
	if len(h) < 12 || string(h[:4]) != "FORM" || string(h[8:]) != "AIFF" && string(h[8:]) != "AIFC" {
		return nil, layoutError("it isn't laid out as an AIFF file should be")
	}
	if int64(binary.BigEndian.Uint32(h[4:8]))+8 != l.size {
		return nil, layoutError("its AIFF size doesn't match the file's (data after its end, or cut short)")
	}
	l.form, l.chunk = string(h[8:]), "ID3 "
	l.start, l.end = l.size, l.size
	found, tagLen := false, int64(0)
	for off := int64(12); off < l.size; {
		c, err := at(f, off, 8)
		if err != nil {
			return nil, err
		}
		if len(c) < 8 {
			return nil, layoutError("its last AIFF chunk is cut short")
		}
		n := int64(binary.BigEndian.Uint32(c[4:]))
		end := off + 8 + n + n%2
		if end > l.size {
			return nil, layoutError("its last AIFF chunk is cut short")
		}
		if id := string(c[:4]); strings.EqualFold(id, "ID3 ") {
			if found {
				return nil, layoutError("it has two ID3 chunks")
			}
			if n%2 == 1 {
				if pad, _ := at(f, end-1, 1); len(pad) != 1 || pad[0] != 0 {
					return nil, layoutError("its ID3 chunk's pad byte isn't 0")
				}
			}
			found, l.chunk, l.start, l.end, tagLen = true, id, off, end, n
		}
		off = end
	}
	if !found {
		return nil, nil
	}
	if tagLen > maxHead {
		return nil, fmt.Errorf("%w: they're over 64 MB", ErrUnsupported)
	}
	b, err := at(f, l.start+8, int(tagLen))
	if err != nil {
		return nil, err
	}
	if len(b) == 0 {
		return nil, layoutError("its ID3 chunk is empty")
	}
	return b, nil
}
