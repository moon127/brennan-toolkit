package tagwrite

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// id3Tags is an MP3's ID3v2 tag (2.2, 2.3 or 2.4): every frame kept as it
// was, byte for byte, except those a change replaces. A tag stays the version
// it was.
type id3Tags struct {
	ver    byte     // 2, 3 or 4
	rev    byte     // the version's revision, kept
	flags  byte     // the tag's flags, kept
	none   bool     // unused: an ID3 tag's absence is its size, 0
	frames [][]byte // each whole: header and body
	size   int      // the tag's size as it was, header and padding included; 0 if there was none
}

// parseID3 reads the ID3v2 tag at the file's start, if any; audio is where
// the rest of the file (the MP3 frames) begins. A file with no tag gets a new,
// empty 2.3 one.
func parseID3(b []byte) (t *id3Tags, audio int, err error) {
	if len(b) < 10 || string(b[:3]) != "ID3" {
		return &id3Tags{ver: 3}, 0, nil
	}
	ver, flags := b[3], b[5]
	switch {
	case ver < 2 || ver > 4:
		return nil, 0, fmt.Errorf("they're ID3 version 2.%d, which can't be changed", ver)
	case flags&0x80 != 0:
		return nil, 0, errors.New("they're stored “unsynchronised” (an old ID3 option), which can't be changed yet")
	case flags&0x40 != 0 && ver == 2:
		return nil, 0, errors.New("they're compressed, which can't be changed")
	case flags&0x40 != 0:
		return nil, 0, errors.New("they have an ID3 extended header, which can't be changed yet")
	case flags&0x10 != 0:
		return nil, 0, errors.New("they have an ID3 footer, which can't be changed yet")
	}
	size := syncsafe(b[6:10])
	if size < 0 || 10+size > len(b) {
		return nil, 0, errors.New("its ID3 tag is damaged or cut short")
	}
	t = &id3Tags{ver: ver, rev: b[4], flags: flags, size: 10 + size}
	body := b[10 : 10+size]
	h, idLen := t.hdr(), t.idLen()
	for off := 0; off+h <= len(body) && body[off] != 0; {
		for _, c := range body[off : off+idLen] {
			if (c < 'A' || c > 'Z') && (c < '0' || c > '9') {
				return nil, 0, errors.New("its ID3 tag is damaged")
			}
		}
		var n int
		switch ver {
		case 2:
			n = int(body[off+3])<<16 | int(body[off+4])<<8 | int(body[off+5])
		case 3:
			n = int(binary.BigEndian.Uint32(body[off+4 : off+8]))
		default:
			n = syncsafe(body[off+4 : off+8])
		}
		if n < 0 || off+h+n > len(body) {
			return nil, 0, errors.New("its ID3 tag is damaged")
		}
		t.frames = append(t.frames, body[off:off+h+n])
		off += h + n
	}
	return t, 10 + size, nil
}

// syncsafe reads a 28-bit number stored 7 bits a byte; -1 if a byte is over 127.
func syncsafe(b []byte) int {
	n := 0
	for _, c := range b {
		if c&0x80 != 0 {
			return -1
		}
		n = n<<7 | int(c)
	}
	return n
}

func putSyncsafe(n int) []byte {
	return []byte{byte(n >> 21 & 0x7f), byte(n >> 14 & 0x7f), byte(n >> 7 & 0x7f), byte(n & 0x7f)}
}

// hdr is a frame header's length: 6 bytes in 2.2, else 10.
func (t *id3Tags) hdr() int {
	if t.ver == 2 {
		return 6
	}
	return 10
}

// idLen is a frame ID's length: 3 letters in 2.2, else 4.
func (t *id3Tags) idLen() int {
	if t.ver == 2 {
		return 3
	}
	return 4
}

func (t *id3Tags) frameID(fr []byte) string { return string(fr[:t.idLen()]) }

// txxx is the user-defined text frame's ID.
func (t *id3Tags) txxx() string {
	if t.ver == 2 {
		return "TXX"
	}
	return "TXXX"
}

// id3v22 are the 2.2 frames for the 2.3 ones.
var id3v22 = map[string]string{
	"TIT2": "TT2", "TPE1": "TP1", "TPE2": "TP2", "TALB": "TAL", "TCON": "TCO",
	"TYER": "TYE", "TRCK": "TRK", "TPOS": "TPA", "TCMP": "TCP", "APIC": "PIC",
}

// id3Keys are the frames a field is read from (the first is written), and
// the TXXX descriptions that stand for it too.
func (t *id3Tags) id3Keys(f Field) (ids, txxx []string) {
	ids, txxx = t.keys34(f)
	// A TXXX frame named for the field, or for one of its frames, is read as
	// the field too (other programs write "TXXX:TCMP", say).
	txxx = append(append(txxx, ids...), f.rawKeys()...)
	if t.ver == 2 {
		var v2 []string
		for _, id := range ids {
			if s, ok := id3v22[id]; ok {
				v2 = append(v2, s)
			}
		}
		ids = v2
	}
	return ids, txxx
}

func (t *id3Tags) keys34(f Field) (ids, txxx []string) {
	switch f {
	case Title:
		return []string{"TIT2"}, nil
	case Artist:
		return []string{"TPE1"}, nil
	case AlbumArtist:
		return []string{"TPE2"}, []string{"ALBUM ARTIST", "ALBUMARTIST", "ALBUM_ARTIST"}
	case Album:
		return []string{"TALB"}, nil
	case Genre:
		return []string{"TCON"}, nil
	case Year:
		if t.ver == 4 {
			return []string{"TDRC", "TYER"}, []string{"YEAR"}
		}
		return []string{"TYER", "TDRC"}, []string{"YEAR"}
	case Track:
		return []string{"TRCK"}, nil
	case Disc:
		return []string{"TPOS"}, nil
	case Compilation:
		return []string{"TCMP"}, []string{"COMPILATION", "ITUNESCOMPILATION"}
	}
	return nil, nil
}

// unreadable: the frame's body is compressed, encrypted or unsynchronised,
// so it can't be read here (2.2 frames have no flags).
func (t *id3Tags) unreadable(fr []byte) bool {
	switch t.ver {
	case 2:
		return false
	case 3:
		return fr[9]&0xc0 != 0
	}
	return fr[9]&0x0f != 0
}

// matches: the frame holds the field.
func (t *id3Tags) matches(fr []byte, f Field) (bool, error) {
	ids, txxx := t.id3Keys(f)
	id := t.frameID(fr)
	if !containsFold(ids, id) && (id != t.txxx() || len(txxx) == 0) {
		return false, nil
	}
	if t.unreadable(fr) {
		return false, fmt.Errorf("its %s is stored compressed or encrypted (%s), which can't be changed", f.Label(), id)
	}
	if id != t.txxx() {
		return true, nil
	}
	values := decodeText(fr[t.hdr():])
	return len(values) > 0 && containsFold(txxx, values[0]), nil
}

func (t *id3Tags) values(f Field) []string {
	var out []string
	for _, fr := range t.frames {
		if ok, err := t.matches(fr, f); ok && err == nil {
			v := decodeText(fr[t.hdr():])
			if t.frameID(fr) == t.txxx() {
				v = v[1:]
			}
			out = append(out, v...)
		}
	}
	return out
}

// check: every frame holding the field can be read.
func (t *id3Tags) check(f Field) error {
	for _, fr := range t.frames {
		if _, err := t.matches(fr, f); err != nil {
			return err
		}
	}
	return nil
}

func (t *id3Tags) remove(f Field) (removed []item) {
	var keep [][]byte
	for _, fr := range t.frames {
		if ok, _ := t.matches(fr, f); ok {
			removed = append(removed, item{Kind: itemFrame, Data: fr, Index: len(keep)})
		} else {
			keep = append(keep, fr)
		}
	}
	t.frames = keep
	return removed
}

func (t *id3Tags) add(f Field, value string) {
	ids, _ := t.id3Keys(f)
	// Before the pictures, so a player that reads only the start of a tag
	// still finds it.
	at := slices.IndexFunc(t.frames, func(fr []byte) bool { id := t.frameID(fr); return id == "APIC" || id == "PIC" })
	if at < 0 {
		at = len(t.frames)
	}
	t.frames = slices.Insert(t.frames, at, t.frame(ids[0], t.text(value)))
}

// text is a text frame's body: Latin-1 when it can be, else UTF-16 in 2.3;
// UTF-8 in 2.4.
func (t *id3Tags) text(s string) []byte {
	if t.ver == 4 {
		return append([]byte{3}, s...)
	}
	latin := true
	for _, r := range s {
		if r > 0xff {
			latin = false
		}
	}
	if latin {
		b := []byte{0}
		for _, r := range s {
			b = append(b, byte(r))
		}
		return b
	}
	b := []byte{1, 0xff, 0xfe}
	for _, u := range utf16.Encode([]rune(s)) {
		b = append(b, byte(u), byte(u>>8))
	}
	return b
}

// frame makes a frame; id is its 2.3 ID, made the 2.2 one for a 2.2 tag.
// comm is the comment frame's ID.
func (t *id3Tags) comm() string {
	if t.ver == 2 {
		return "COM"
	}
	return "COMM"
}

// hasComment: the tag has a comment frame.
func (t *id3Tags) hasComment() bool {
	return slices.ContainsFunc(t.frames, func(fr []byte) bool { return t.frameID(fr) == t.comm() })
}

// addComment adds a comment frame with no description (what ffmpeg reads as
// "comment"), before the pictures as add does.
func (t *id3Tags) addComment(s string) {
	text := t.text(s)
	body := append([]byte{text[0]}, "XXX"...) // "unknown": ffmpeg reads any other language as "comment-eng" and so on
	if text[0] == 1 {
		body = append(body, 0xff, 0xfe, 0, 0) // an empty UTF-16 description
	} else {
		body = append(body, 0)
	}
	body = append(body, text[1:]...)
	at := slices.IndexFunc(t.frames, func(fr []byte) bool { id := t.frameID(fr); return id == "APIC" || id == "PIC" })
	if at < 0 {
		at = len(t.frames)
	}
	t.frames = slices.Insert(t.frames, at, t.frame(t.comm(), body))
}

// removeComments takes out every comment frame.
func (t *id3Tags) removeComments() {
	t.frames = slices.DeleteFunc(t.frames, func(fr []byte) bool { return t.frameID(fr) == t.comm() })
}

func (t *id3Tags) frame(id string, body []byte) []byte {
	n := len(body)
	switch t.ver {
	case 2:
		if v, ok := id3v22[id]; ok {
			id = v
		}
		h := []byte(id)
		h = append(h, byte(n>>16), byte(n>>8), byte(n))
		return append(h, body...)
	case 3:
		h := binary.BigEndian.AppendUint32([]byte(id), uint32(n))
		return append(append(h, 0, 0), body...)
	}
	h := append([]byte(id), putSyncsafe(n)...)
	return append(append(h, 0, 0), body...)
}

// apicType is a picture frame's picture type, or -1 if it can't be read.
func (t *id3Tags) apicType(fr []byte) int {
	id, h := t.frameID(fr), t.hdr()
	switch {
	case t.ver == 2 && id == "PIC" && len(fr) >= h+5:
		return int(fr[h+4]) // after the text encoding and a 3-letter format
	case id != "APIC" || t.unreadable(fr) || len(fr) < h+2:
		return -1
	}
	body := fr[h:]
	i := bytes.IndexByte(body[1:], 0) // the MIME type ends with a NUL
	if i < 0 || 2+i >= len(body) {
		return -1
	}
	return int(body[2+i])
}

func (t *id3Tags) removeCovers() (removed []item) {
	var keep [][]byte
	for _, fr := range t.frames {
		if n := t.apicType(fr); n >= 0 && isCoverType(uint32(n)) {
			removed = append(removed, item{Kind: itemPicture, Data: fr, Index: len(keep)})
		} else {
			keep = append(keep, fr)
		}
	}
	t.frames = keep
	return removed
}

func (t *id3Tags) covers() [][]byte {
	var out [][]byte
	for _, fr := range t.frames {
		if n := t.apicType(fr); n >= 0 && isCoverType(uint32(n)) {
			out = append(out, fr)
		}
	}
	return out
}

// picData is a picture frame's data and its kind ("jpeg" or "png", by its
// format), if the frame is stored plainly; or "" and nil.
func (t *id3Tags) picData(fr []byte) (string, []byte) {
	h := t.hdr()
	if t.apicType(fr) < 0 {
		return "", nil
	}
	body := fr[h:]
	kind, rest := "", []byte(nil)
	if t.ver == 2 { // encoding, a 3-letter format, the type, a description
		kind, rest = picKind(string(body[1:4])), body[5:]
	} else {
		i := bytes.IndexByte(body[1:], 0) // the MIME type ends with a NUL
		kind, rest = picKind(string(body[1:1+i])), body[2+i+1:]
	}
	if kind == "" {
		return "", nil
	}
	if data := afterText(body[0], rest); data != nil {
		return kind, data
	}
	return "", nil
}

// afterText is what follows a NUL-ended text in encoding enc (two NULs, on a
// two-byte boundary, for UTF-16), or nil if it doesn't end.
func afterText(enc byte, b []byte) []byte {
	if enc == 1 || enc == 2 {
		for i := 0; i+1 < len(b); i += 2 {
			if b[i] == 0 && b[i+1] == 0 {
				return b[i+2:]
			}
		}
		return nil
	}
	if i := bytes.IndexByte(b, 0); i >= 0 {
		return b[i+1:]
	}
	return nil
}

func (t *id3Tags) addPicture(p picture) []byte {
	body := append([]byte{0}, p.mime...)
	body = append(body, 0)
	if t.ver == 2 { // a 3-letter format, not a MIME type
		body = []byte{0, 'P', 'N', 'G'}
		if p.mime == "image/jpeg" {
			body = []byte{0, 'J', 'P', 'G'}
		}
	}
	body = append(body, 3, 0) // front cover, no description
	fr := t.frame("APIC", append(body, p.data...))
	t.frames = append(t.frames, fr)
	return fr
}

func (t *id3Tags) restore(it item) error {
	if it.Kind != itemFrame && it.Kind != itemPicture || len(it.Data) < t.hdr() {
		return fmt.Errorf("a kept item of kind %q isn't an ID3 frame", it.Kind)
	}
	if it.Index < 0 || it.Index > len(t.frames) {
		return errors.New("a kept ID3 frame's place is out of range")
	}
	t.frames = slices.Insert(t.frames, it.Index, it.Data)
	return nil
}

func (t *id3Tags) removePicture(data []byte) bool {
	for i, fr := range t.frames {
		if bytes.Equal(fr, data) {
			t.frames = append(t.frames[:i], t.frames[i+1:]...)
			return true
		}
	}
	return false
}

// bytes is the new tag: the frames, then padding, keeping its old size when
// they fit, else with 2 KB of padding.
func (t *id3Tags) bytes() ([]byte, error) {
	if t.size == 0 && len(t.frames) == 0 {
		return nil, nil // no tag at first, and none now
	}
	var frames bytes.Buffer
	for _, fr := range t.frames {
		frames.Write(fr)
	}
	size := t.size - 10
	if frames.Len() > size {
		size = frames.Len() + 2048
	}
	if size >= 1<<28 {
		return nil, errors.New("its ID3 tag would be too big")
	}
	out := append([]byte{'I', 'D', '3', t.ver, t.rev, t.flags}, putSyncsafe(size)...)
	out = append(out, frames.Bytes()...)
	return append(out, make([]byte, size-frames.Len())...), nil
}

// decodeText reads a text frame's body: its values (2.4 separates several
// with NULs; TXXX's first is its description).
func decodeText(b []byte) []string {
	if len(b) == 0 {
		return nil
	}
	enc, b := b[0], b[1:]
	var s string
	switch enc {
	case 0:
		r := make([]rune, len(b))
		for i, c := range b {
			r[i] = rune(c)
		}
		s = string(r)
	case 1, 2:
		big := enc == 2
		var u []uint16
		for i := 0; i+1 < len(b); i += 2 {
			v := uint16(b[i])<<8 | uint16(b[i+1])
			if !big {
				v = uint16(b[i+1])<<8 | uint16(b[i])
			}
			switch {
			case v == 0xfeff && enc == 1:
				continue
			case v == 0xfffe && enc == 1:
				big = !big
				continue
			}
			u = append(u, v)
		}
		s = string(utf16.Decode(u))
	default:
		if !utf8.Valid(b) {
			return nil
		}
		s = string(b)
	}
	return strings.Split(strings.TrimRight(s, "\x00"), "\x00")
}

func (t *id3Tags) headSize() *int { return &t.size }

func (t *id3Tags) noBlock() *bool { return &t.none }
