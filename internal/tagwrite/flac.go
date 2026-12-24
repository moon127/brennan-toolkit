package tagwrite

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// FLAC metadata block types.
const (
	flacStreamInfo    = 0
	flacPadding       = 1
	flacVorbisComment = 4
	flacPicture       = 6
)

// flacTags is a FLAC file's metadata: every block kept as it was, except the
// Vorbis comments (as "KEY=value" entries, in order, repeats kept) and the
// pictures, which can change.
type flacTags struct {
	blocks   []flacBlock // in order, without padding
	vendor   []byte
	comments [][]byte         // "KEY=value", in order
	noVC     bool             // there was no comment block
	keys     map[Field]string // the names the file gave fields that were taken out
	size     int              // the metadata's size as it was: "fLaC" and every block
}

type flacBlock struct {
	typ  byte
	body []byte
}

// parseFLAC reads a FLAC file's metadata from its start; audio is where the
// audio frames begin.
func parseFLAC(b []byte) (t *flacTags, audio int, err error) {
	if len(b) < 4 || string(b[:4]) != "fLaC" {
		return nil, 0, errors.New("it doesn't start as a FLAC file should")
	}
	t = &flacTags{}
	off := 4
	for last := false; !last; {
		if off+4 > len(b) {
			return nil, 0, errors.New("its FLAC metadata is cut short")
		}
		last = b[off]&0x80 != 0
		typ := b[off] & 0x7f
		n := int(b[off+1])<<16 | int(b[off+2])<<8 | int(b[off+3])
		off += 4
		if off+n > len(b) {
			return nil, 0, errors.New("its FLAC metadata is cut short")
		}
		body := b[off : off+n]
		off += n
		switch typ {
		case flacPadding:
		case flacVorbisComment:
			if slices.ContainsFunc(t.blocks, func(b flacBlock) bool { return b.typ == flacVorbisComment }) {
				return nil, 0, errors.New("it has two sets of FLAC tags")
			}
			if t.vendor, t.comments, err = parseVorbis(body); err != nil {
				return nil, 0, err
			}
			t.blocks = append(t.blocks, flacBlock{typ: typ}) // its place; filled in on writing
		case 127:
			return nil, 0, errors.New("its FLAC metadata is damaged")
		default:
			t.blocks = append(t.blocks, flacBlock{typ: typ, body: body})
		}
	}
	if len(t.blocks) == 0 || t.blocks[0].typ != flacStreamInfo {
		return nil, 0, errors.New("its FLAC metadata doesn't start with the stream details")
	}
	if !slices.ContainsFunc(t.blocks, func(b flacBlock) bool { return b.typ == flacVorbisComment }) {
		t.noVC = true
		t.blocks = append(t.blocks, flacBlock{typ: flacVorbisComment})
		t.vendor = []byte("BrennanToolkit")
	}
	t.size = off
	return t, off, nil
}

func parseVorbis(b []byte) (vendor []byte, comments [][]byte, err error) {
	bad := errors.New("its FLAC tags are damaged")
	r := bytes.NewReader(b)
	var n uint32
	if binary.Read(r, binary.LittleEndian, &n) != nil || int(n) > r.Len() {
		return nil, nil, bad
	}
	vendor = make([]byte, n)
	_, _ = r.Read(vendor)
	var count uint32
	if binary.Read(r, binary.LittleEndian, &count) != nil || int(count) > r.Len()/4 {
		return nil, nil, bad
	}
	for range count {
		if binary.Read(r, binary.LittleEndian, &n) != nil || int(n) > r.Len() {
			return nil, nil, bad
		}
		c := make([]byte, n)
		_, _ = r.Read(c)
		comments = append(comments, c)
	}
	return vendor, comments, nil
}

// flacKeys are the Vorbis comment names a field is read from, the one
// written first.
func flacKeys(f Field) []string {
	switch f {
	case AlbumArtist:
		return []string{"ALBUMARTIST", "ALBUM ARTIST", "ALBUM_ARTIST"}
	case Year:
		return []string{"DATE", "YEAR"}
	case Track:
		return []string{"TRACKNUMBER", "TRACK"}
	case Disc:
		return []string{"DISCNUMBER", "DISC"}
	case Compilation:
		return []string{"COMPILATION", "ITUNESCOMPILATION"}
	}
	return []string{strings.ToUpper(string(f))}
}

func commentKey(c []byte) string {
	k, _, _ := bytes.Cut(c, []byte("="))
	return strings.ToUpper(string(k))
}

func (t *flacTags) values(f Field) []string {
	keys := flacKeys(f)
	var out []string
	for _, c := range t.comments {
		if containsFold(keys, commentKey(c)) {
			_, v, _ := bytes.Cut(c, []byte("="))
			out = append(out, string(v))
		}
	}
	return out
}

func (t *flacTags) remove(f Field) (removed []item) {
	keys := flacKeys(f)
	var keep [][]byte
	for _, c := range t.comments {
		if containsFold(keys, commentKey(c)) {
			if _, ok := t.keys[f]; !ok {
				if t.keys == nil {
					t.keys = map[Field]string{}
				}
				k, _, _ := bytes.Cut(c, []byte("="))
				t.keys[f] = string(k)
			}
			removed = append(removed, item{Kind: itemComment, Data: c, Index: len(keep)})
		} else {
			keep = append(keep, c)
		}
	}
	t.comments = keep
	return removed
}

// add sets the field, under the name the file used for it if it had one
// (ALBUM ARTIST, say), else the usual one.
func (t *flacTags) add(f Field, value string) {
	key := flacKeys(f)[0]
	if k, ok := t.keys[f]; ok {
		key = k
	}
	t.comments = append(t.comments, []byte(key+"="+value))
}

// pictures are the front covers (type 3) and unlabelled pictures (type 0),
// which is what a player shows as the cover art.
func (t *flacTags) removeCovers() (removed []item) {
	var keep []flacBlock
	for _, b := range t.blocks {
		if b.typ == flacPicture && len(b.body) >= 4 && isCoverType(binary.BigEndian.Uint32(b.body)) {
			removed = append(removed, item{Kind: itemPicture, Data: b.body, Index: len(keep)})
		} else {
			keep = append(keep, b)
		}
	}
	t.blocks = keep
	return removed
}

func (t *flacTags) covers() [][]byte {
	var out [][]byte
	for _, b := range t.blocks {
		if b.typ == flacPicture && len(b.body) >= 4 && isCoverType(binary.BigEndian.Uint32(b.body)) {
			out = append(out, b.body)
		}
	}
	return out
}

// picData is a PICTURE block's data and its kind ("jpeg" or "png", by its
// MIME type), or "" and nil.
func (t *flacTags) picData(c []byte) (string, []byte) {
	field := func(at int) (int, bool) { // a length at at, and where its bytes end
		if at+4 > len(c) {
			return 0, false
		}
		end := at + 4 + int(binary.BigEndian.Uint32(c[at:]))
		return end, end <= len(c) && end >= at+4
	}
	mimeEnd, ok := field(4)
	if !ok || picKind(string(c[8:mimeEnd])) == "" {
		return "", nil
	}
	descEnd, ok := field(mimeEnd)
	if !ok {
		return "", nil
	}
	dataEnd, ok := field(descEnd + 16)
	if !ok {
		return "", nil
	}
	return picKind(string(c[8:mimeEnd])), c[descEnd+20 : dataEnd]
}

func (t *flacTags) addPicture(p picture) []byte {
	var b bytes.Buffer
	w := func(v uint32) { _ = binary.Write(&b, binary.BigEndian, v) }
	w(3) // front cover
	w(uint32(len(p.mime)))
	b.WriteString(p.mime)
	w(0) // no description
	w(uint32(p.width))
	w(uint32(p.height))
	w(24)
	w(0)
	w(uint32(len(p.data)))
	b.Write(p.data)
	t.blocks = append(t.blocks, flacBlock{typ: flacPicture, body: b.Bytes()})
	return b.Bytes()
}

func (t *flacTags) restore(it item) error {
	switch it.Kind {
	case itemComment:
		if !bytes.Contains(it.Data, []byte("=")) {
			return errors.New("a kept FLAC tag is damaged")
		}
		if it.Index < 0 || it.Index > len(t.comments) {
			return errors.New("a kept FLAC tag's place is out of range")
		}
		t.comments = slices.Insert(t.comments, it.Index, it.Data)
	case itemPicture:
		if it.Index < 1 || it.Index > len(t.blocks) {
			return errors.New("a kept FLAC picture's place is out of range")
		}
		t.blocks = slices.Insert(t.blocks, it.Index, flacBlock{typ: flacPicture, body: it.Data})
	default:
		return fmt.Errorf("a kept item of kind %q isn't a FLAC one", it.Kind)
	}
	return nil
}

func (t *flacTags) removePicture(data []byte) bool {
	for i, b := range t.blocks {
		if b.typ == flacPicture && bytes.Equal(b.body, data) {
			t.blocks = append(t.blocks[:i], t.blocks[i+1:]...)
			return true
		}
	}
	return false
}

// bytes is the new metadata: the blocks in their order, the comments in the
// Vorbis comment block's place, then padding. The metadata keeps its old size
// when it fits (so most of the file stays where it was), else gets 4 KB of
// padding.
func (t *flacTags) bytes() ([]byte, error) {
	var vc bytes.Buffer
	le := func(v uint32) { _ = binary.Write(&vc, binary.LittleEndian, v) }
	le(uint32(len(t.vendor)))
	vc.Write(t.vendor)
	le(uint32(len(t.comments)))
	for _, c := range t.comments {
		le(uint32(len(c)))
		vc.Write(c)
	}
	var blocks []flacBlock
	n := 4 // "fLaC"
	for _, b := range t.blocks {
		if b.typ == flacVorbisComment {
			if t.noVC && len(t.comments) == 0 {
				continue // none at first, and none now
			}
			b.body = vc.Bytes()
		}
		if len(b.body) >= 1<<24 {
			return nil, errors.New("its FLAC tags would be too big")
		}
		blocks = append(blocks, b)
		n += 4 + len(b.body)
	}
	// Padding to keep the old size: none if it fits exactly, else 4 KB if it
	// doesn't fit at all.
	switch pad := t.size - n - 4; {
	case pad >= 1<<24: // more than a block holds (big pictures removed): the file shrinks
		blocks = append(blocks, flacBlock{typ: flacPadding, body: make([]byte, 4096)})
	case pad >= 0:
		blocks = append(blocks, flacBlock{typ: flacPadding, body: make([]byte, pad)})
	case pad < -4:
		blocks = append(blocks, flacBlock{typ: flacPadding, body: make([]byte, 4096)})
	}
	var out bytes.Buffer
	out.WriteString("fLaC")
	for i, b := range blocks {
		h := b.typ
		if i == len(blocks)-1 {
			h |= 0x80
		}
		out.Write([]byte{h, byte(len(b.body) >> 16), byte(len(b.body) >> 8), byte(len(b.body))})
		out.Write(b.body)
	}
	return out.Bytes(), nil
}

func containsFold(list []string, s string) bool {
	for _, x := range list {
		if strings.EqualFold(x, s) {
			return true
		}
	}
	return false
}

// isCoverType: an ID3 or FLAC picture type a player shows as the cover:
// front cover (3) or other (0).
func isCoverType(t uint32) bool { return t == 3 || t == 0 }

func (t *flacTags) headSize() *int { return &t.size }

func (t *flacTags) noBlock() *bool { return &t.noVC }
