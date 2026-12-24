package tagwrite

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// M4A (MP4) files keep their tags as iTunes does: items in moov/udta/meta/
// ilst, each an atom holding "data" atoms. Only the ilst atom (and a "free"
// atom right after it, its padding) changes; the moov's other atoms are kept
// byte for byte, except the sizes of the atoms holding ilst and, when the moov
// comes before the sound and changes size, the sound's chunk offsets (stco,
// co64), which move with it.

// mp4Tags is an M4A file's moov atom, with its ilst items.
type mp4Tags struct {
	moov    []byte
	end     int64 // where the moov ends in the file: chunk offsets past it move with it
	parents []int // where the atoms holding ilst start in moov (moov's own, at 0, first)
	ilst    int   // where ilst starts in moov
	tail    int   // where what follows ilst, and the free atom after it, starts
	items   [][]byte
	tables  []int // where each stco and co64 atom starts in moov
	// size is ilst and the free atom after it, as they were. When none, the
	// file had no ilst, and size is how many of udta, meta and ilst it
	// lacked (3, 2 or 1): they're made when tags are added, and taken away
	// again on undo.
	size  int
	none  bool
	found bool // the moov has an ilst
}

// itemAtom is the kind of item for an iTunes tag item.
const itemAtom = "atom"

type mp4Atom struct {
	typ     string
	at, end int
}

// mp4Children reads the atoms in b[from:to]; they must fill it exactly.
func mp4Children(b []byte, from, to int) ([]mp4Atom, error) {
	var out []mp4Atom
	for off := from; off < to; {
		if off+8 > to {
			return nil, errors.New("its MP4 tags are damaged")
		}
		n := int(binary.BigEndian.Uint32(b[off:]))
		if n < 8 || off+n > to {
			return nil, errors.New("its MP4 tags are damaged, or use atom sizes this can't follow")
		}
		out = append(out, mp4Atom{string(b[off+4 : off+8]), off, off + n})
		off += n
	}
	return out, nil
}

// readMP4 finds an MP4 file's moov atom, and reads it. The atoms must fill
// the file exactly.
func (l *layout) readMP4(f *os.File) ([]byte, error) {
	found := false
	for off := int64(0); off < l.size; {
		h, err := at(f, off, 16)
		if err != nil {
			return nil, err
		}
		if len(h) < 8 {
			return nil, layoutError("its last MP4 atom is cut short")
		}
		n := int64(binary.BigEndian.Uint32(h))
		switch {
		case n == 0:
			n = l.size - off // to the end of the file
		case n == 1 && len(h) == 16:
			n = int64(binary.BigEndian.Uint64(h[8:]))
		}
		if n < 8 || n > l.size-off {
			return nil, layoutError("its MP4 atoms don't add up (cut short, or data after them)")
		}
		switch string(h[4:8]) {
		case "moov":
			if found {
				return nil, layoutError("it has two moov atoms")
			}
			found, l.start, l.end = true, off, off+n
		case "moof":
			return nil, layoutError("it's a fragmented MP4 (as streamed), which can't be changed")
		}
		off += n
	}
	switch {
	case !found:
		return nil, layoutError("it has no moov atom, where an M4A file keeps its details")
	case l.end-l.start > maxHead:
		return nil, fmt.Errorf("%w: they're over 64 MB", ErrUnsupported)
	}
	return at(f, l.start, int(l.end-l.start))
}

// parseMP4 reads a moov atom, from the file's byte start.
func parseMP4(b []byte, start int64) (*mp4Tags, int, error) {
	if len(b) < 8 || string(b[4:8]) != "moov" || int(binary.BigEndian.Uint32(b)) != len(b) {
		return nil, 0, errors.New("its moov atom can't be read (or uses a size this can't follow)")
	}
	t := &mp4Tags{moov: b, end: start + int64(len(b)), parents: []int{0}, ilst: -1}
	top, err := mp4Children(b, 8, len(b))
	if err != nil {
		return nil, 0, err
	}
	var udta []mp4Atom
	for _, a := range top {
		switch a.typ {
		case "mvex":
			return nil, 0, errors.New("it's a fragmented MP4 (as streamed), which can't be changed")
		case "udta":
			udta = append(udta, a)
		case "meta":
			// Tags kept outside udta: not where iTunes keeps them, and a
			// second set would be made.
			return nil, 0, errors.New("it keeps its tags in a place this can't change (a meta atom outside udta)")
		case "trak":
			if err := t.findTables(a, 0); err != nil {
				return nil, 0, err
			}
		}
	}
	if err := t.findIlst(udta); err != nil {
		return nil, 0, err
	}
	return t, len(b), nil
}

// findTables finds the chunk offset tables in an atom of a track, depth
// deep, and checks they read whole.
func (t *mp4Tags) findTables(a mp4Atom, depth int) error {
	path := []string{"mdia", "minf", "stbl"}
	kids, err := mp4Children(t.moov, a.at+8, a.end)
	if err != nil {
		return err
	}
	for _, k := range kids {
		switch {
		case depth < len(path) && k.typ == path[depth]:
			if err := t.findTables(k, depth+1); err != nil {
				return err
			}
		case depth == len(path) && (k.typ == "stco" || k.typ == "co64"):
			w := map[string]int{"stco": 4, "co64": 8}[k.typ]
			if k.end-k.at < 16 || k.end-k.at != 16+w*int(binary.BigEndian.Uint32(t.moov[k.at+12:])) {
				return errors.New("its sound's chunk table is damaged")
			}
			t.tables = append(t.tables, k.at)
		}
	}
	return nil
}

// findIlst finds moov/udta/meta/ilst: there must be one.
func (t *mp4Tags) findIlst(udta []mp4Atom) error {
	two := errors.New("it has two sets of iTunes tags (ilst atoms)")
	for _, u := range udta {
		kids, err := mp4Children(t.moov, u.at+8, u.end)
		if err != nil {
			return err
		}
		for _, m := range kids {
			if m.typ != "meta" {
				continue
			}
			if m.end-m.at < 12 {
				return errors.New("its MP4 tags are damaged")
			}
			metaKids, err := mp4Children(t.moov, m.at+12, m.end) // meta has 4 bytes of version and flags
			if err != nil {
				return err
			}
			for i, il := range metaKids {
				if il.typ != "ilst" {
					continue
				}
				if t.ilst >= 0 {
					return two
				}
				t.parents = append(t.parents, u.at, m.at)
				t.ilst, t.tail = il.at, il.end
				if i+1 < len(metaKids) && metaKids[i+1].typ == "free" {
					t.tail = metaKids[i+1].end
				}
				t.size = t.tail - t.ilst
				items, err := mp4Children(t.moov, il.at+8, il.end)
				if err != nil {
					return err
				}
				for _, it := range items {
					if _, err := mp4Children(t.moov, it.at+8, it.end); err != nil {
						return err
					}
					t.items = append(t.items, t.moov[it.at:it.end])
				}
			}
		}
	}
	if t.ilst >= 0 {
		t.found = true
		return nil
	}
	// No tags yet: where they'll go, and what's missing.
	t.none = true
	switch {
	case len(udta) > 1:
		return errors.New("it has no iTunes tags yet, and two places (udta atoms) they could go")
	case len(udta) == 0:
		t.size, t.ilst = 3, len(t.moov)
	default:
		u := udta[0]
		kids, _ := mp4Children(t.moov, u.at+8, u.end) // read above
		var metas []mp4Atom
		for _, k := range kids {
			if k.typ == "meta" {
				metas = append(metas, k)
			}
		}
		switch len(metas) {
		case 0:
			t.parents = append(t.parents, u.at)
			t.size, t.ilst = 2, u.end
		case 1:
			t.parents = append(t.parents, u.at, metas[0].at)
			t.size, t.ilst = 1, metas[0].end
		default:
			return errors.New("it has no iTunes tags yet, and two places (meta atoms) they could go")
		}
	}
	t.tail = t.ilst
	return nil
}

// mp4Keys are the items a field is kept in; the first is written.
func mp4Keys(f Field) []string {
	switch f {
	case Title:
		return []string{"\xa9nam"}
	case Artist:
		return []string{"\xa9ART"}
	case AlbumArtist:
		return []string{"aART"}
	case Album:
		return []string{"\xa9alb"}
	case Genre:
		return []string{"\xa9gen", "gnre"}
	case Year:
		return []string{"\xa9day"}
	case Track:
		return []string{"trkn"}
	case Disc:
		return []string{"disk"}
	case Compilation:
		return []string{"cpil"}
	}
	return nil
}

// mp4Data is an item's data atoms: each one's type and value.
type mp4Data struct {
	typ   uint32
	value []byte
}

// parts reads an item: its key ("----:mean:name" for a free-form one) and
// its data.
func mp4Parts(it []byte) (key string, data []mp4Data) {
	key = string(it[4:8])
	kids, _ := mp4Children(it, 8, len(it)) // checked when parsed
	var mean, name string
	for _, k := range kids {
		body := it[k.at+8 : k.end]
		switch {
		case k.typ == "data" && len(body) >= 8:
			data = append(data, mp4Data{binary.BigEndian.Uint32(body) & 0xffffff, body[8:]})
		case k.typ == "mean" && len(body) >= 4:
			mean = string(body[4:])
		case k.typ == "name" && len(body) >= 4:
			name = string(body[4:])
		}
	}
	if key == "----" {
		key = "----:" + mean + ":" + name
	}
	return key, data
}

// matches says whether an item holds the field: one of its own items, or a
// free-form one named for it.
func mp4Matches(it []byte, f Field) bool {
	key, _ := mp4Parts(it)
	if slices.Contains(mp4Keys(f), key) {
		return true
	}
	if len(key) < 5 || key[:5] != "----:" {
		return false
	}
	_, txxx := (&id3Tags{ver: 3}).id3Keys(f)
	return containsFold(txxx, key[strings.LastIndex(key, ":")+1:])
}

// mp4Value reads one data atom as a field's value, or says why it can't.
func mp4Value(key string, f Field, d mp4Data) (string, error) {
	bad := fmt.Errorf("its %s is stored in a way that can't be read here", f.Label())
	switch key {
	case "trkn", "disk":
		if len(d.value) < 6 || d.typ != 0 {
			return "", bad
		}
		n, total := binary.BigEndian.Uint16(d.value[2:]), binary.BigEndian.Uint16(d.value[4:])
		if total > 0 {
			return fmt.Sprintf("%d/%d", n, total), nil
		}
		return strconv.Itoa(int(n)), nil
	case "cpil":
		if len(d.value) != 1 || d.typ != 21 && d.typ != 0 {
			return "", bad
		}
		return strconv.Itoa(int(d.value[0])), nil
	case "gnre":
		if len(d.value) != 2 || d.typ != 0 {
			return "", bad
		}
		n := int(binary.BigEndian.Uint16(d.value)) - 1
		if n >= 0 && n < len(id3Genres) {
			return id3Genres[n], nil
		}
		return fmt.Sprintf("genre %d", n+1), nil
	}
	if d.typ != 1 || !utf8.Valid(d.value) {
		return "", bad
	}
	return string(d.value), nil
}

func (t *mp4Tags) values(f Field) []string {
	var out []string
	for _, it := range t.items {
		if mp4Matches(it, f) {
			key, data := mp4Parts(it)
			for _, d := range data {
				if v, err := mp4Value(key, f, d); err == nil {
					out = append(out, v)
				}
			}
		}
	}
	return out
}

// check: every item holding the field can be read.
func (t *mp4Tags) check(f Field) error {
	for _, it := range t.items {
		if mp4Matches(it, f) {
			key, data := mp4Parts(it)
			if len(data) == 0 {
				return fmt.Errorf("its %s is stored in a way that can't be read here", f.Label())
			}
			for _, d := range data {
				if _, err := mp4Value(key, f, d); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func (t *mp4Tags) remove(f Field) (removed []item) {
	var keep [][]byte
	for _, it := range t.items {
		if mp4Matches(it, f) {
			removed = append(removed, item{Kind: itemAtom, Data: it, Index: len(keep)})
		} else {
			keep = append(keep, it)
		}
	}
	t.items = keep
	return removed
}

// mp4Item makes an item: key, holding one data atom.
func mp4Item(key string, typ uint32, value []byte) []byte {
	data := binary.BigEndian.AppendUint32(nil, uint32(16+len(value)))
	data = append(data, "data"...)
	data = binary.BigEndian.AppendUint32(data, typ)
	data = append(data, 0, 0, 0, 0) // no locale
	data = append(data, value...)
	out := binary.BigEndian.AppendUint32(nil, uint32(8+len(data)))
	return append(append(out, key...), data...)
}

func (t *mp4Tags) add(f Field, value string) {
	key := mp4Keys(f)[0]
	var it []byte
	switch f {
	case Track, Disc:
		num, total, _ := strings.Cut(value, "/")
		n, _ := strconv.Atoi(num)
		m, _ := strconv.Atoi(total)
		b := []byte{0, 0, byte(n >> 8), byte(n), byte(m >> 8), byte(m)}
		if f == Track {
			b = append(b, 0, 0) // as iTunes writes them: trkn 8 bytes, disk 6
		}
		it = mp4Item(key, 0, b)
	case Compilation:
		it = mp4Item(key, 21, []byte{1})
	default:
		it = mp4Item(key, 1, []byte(value))
	}
	// Before the cover, so a player that reads only the start still finds it.
	at := slices.IndexFunc(t.items, func(it []byte) bool { return string(it[4:8]) == "covr" })
	if at < 0 {
		at = len(t.items)
	}
	t.items = slices.Insert(t.items, at, it)
}

func (t *mp4Tags) removeCovers() (removed []item) {
	var keep [][]byte
	for _, it := range t.items {
		if string(it[4:8]) == "covr" {
			removed = append(removed, item{Kind: itemPicture, Data: it, Index: len(keep)})
		} else {
			keep = append(keep, it)
		}
	}
	t.items = keep
	return removed
}

func (t *mp4Tags) covers() [][]byte {
	var out [][]byte
	for _, it := range t.items {
		if string(it[4:8]) == "covr" {
			out = append(out, it)
		}
	}
	return out
}

// picData is a covr item's first picture whose data type is a JPEG's (13) or
// a PNG's (14), and its kind: an item may hold several, each in its own data
// atom.
func (t *mp4Tags) picData(it []byte) (string, []byte) {
	for d := it[8:]; len(d) >= 16; {
		n := int(binary.BigEndian.Uint32(d))
		if n < 16 || n > len(d) || string(d[4:8]) != "data" {
			return "", nil
		}
		switch binary.BigEndian.Uint32(d[8:]) & 0xffffff {
		case 13:
			return "jpeg", d[16:n]
		case 14:
			return "png", d[16:n]
		}
		d = d[n:]
	}
	return "", nil
}

func (t *mp4Tags) addPicture(p picture) []byte {
	typ := uint32(14) // PNG
	if p.mime == "image/jpeg" {
		typ = 13
	}
	it := mp4Item("covr", typ, p.data)
	t.items = append(t.items, it)
	return it
}

func (t *mp4Tags) restore(it item) error {
	if it.Kind != itemAtom && it.Kind != itemPicture || len(it.Data) < 8 ||
		int(binary.BigEndian.Uint32(it.Data)) != len(it.Data) {
		return fmt.Errorf("a kept item of kind %q isn't an iTunes tag", it.Kind)
	}
	if it.Index < 0 || it.Index > len(t.items) {
		return errors.New("a kept iTunes tag's place is out of range")
	}
	t.items = slices.Insert(t.items, it.Index, it.Data)
	return nil
}

func (t *mp4Tags) removePicture(data []byte) bool {
	for i, it := range t.items {
		if bytes.Equal(it, data) {
			t.items = append(t.items[:i], t.items[i+1:]...)
			return true
		}
	}
	return false
}

// mp4Padding is the free space left after the tags when they outgrow it.
const mp4Padding = 2048

// bytes is the new moov: the items in ilst, then a free atom to keep the old
// size when they fit, else with 2 KB of it.
func (t *mp4Tags) bytes() ([]byte, error) {
	ilst := []byte{0, 0, 0, 0, 'i', 'l', 's', 't'}
	for _, it := range t.items {
		ilst = append(ilst, it...)
	}
	binary.BigEndian.PutUint32(ilst, uint32(len(ilst)))
	size := t.size
	if t.none {
		size = len(ilst) + mp4Padding
	}
	if free := size - len(ilst); free != 0 && free < 8 {
		size = len(ilst) + mp4Padding
	}
	region := ilst
	if free := size - len(ilst); free > 0 {
		region = binary.BigEndian.AppendUint32(region, uint32(free))
		region = append(region, "free"...)
		region = append(region, make([]byte, free-8)...)
	}
	from, to, parents := t.ilst, t.tail, t.parents
	switch {
	case t.none && !t.found && len(t.items) == 0:
		return t.moov, nil // none, and still none
	case t.none && !t.found:
		// Made, with what holds them: meta needs its handler, as iTunes writes it.
		if t.size >= 2 {
			hdlr := []byte("\x00\x00\x00\x21hdlr\x00\x00\x00\x00\x00\x00\x00\x00mdirappl\x00\x00\x00\x00\x00\x00\x00\x00\x00")
			region = atom4("meta", slices.Concat([]byte{0, 0, 0, 0}, hdlr, region))
		}
		if t.size == 3 {
			region = atom4("udta", region)
		}
	case t.none:
		// Undone: the tags, and what was made to hold them, taken away.
		if len(t.items) > 0 || t.size < 1 || t.size > 3 || len(parents) != 3 {
			return nil, errors.New("its tags can't be taken away as they were added")
		}
		region = nil
		if t.size > 1 {
			p := parents[4-t.size] // meta (2) or udta (3)
			from, to = p, p+int(binary.BigEndian.Uint32(t.moov[p:]))
			parents = parents[:4-t.size]
		}
	}
	delta := len(region) - (to - from)
	out := slices.Concat(t.moov[:from], region, t.moov[to:])
	for _, p := range parents {
		n := int64(binary.BigEndian.Uint32(out[p:])) + int64(delta)
		if n > 1<<32-1 {
			return nil, errors.New("its tags would be too big")
		}
		binary.BigEndian.PutUint32(out[p:], uint32(n))
	}
	if delta == 0 {
		return out, nil
	}
	// The sound after the moov moves with it.
	for _, p := range t.tables {
		if p > from {
			p += delta
		}
		wide := string(out[p+4:p+8]) == "co64"
		n := int(binary.BigEndian.Uint32(out[p+12:]))
		for i := range n {
			if wide {
				q := p + 16 + 8*i
				if v := binary.BigEndian.Uint64(out[q:]); v >= uint64(t.end) {
					binary.BigEndian.PutUint64(out[q:], uint64(int64(v)+int64(delta)))
				}
				continue
			}
			q := p + 16 + 4*i
			if v := int64(binary.BigEndian.Uint32(out[q:])); v >= t.end {
				if v+int64(delta) > 1<<32-1 {
					return nil, errors.New("its sound would move past where its chunk table can point")
				}
				binary.BigEndian.PutUint32(out[q:], uint32(v+int64(delta)))
			}
		}
	}
	return out, nil
}

// atom4 makes an atom of type typ holding body.
func atom4(typ string, body []byte) []byte {
	return append(append(binary.BigEndian.AppendUint32(nil, uint32(8+len(body))), typ...), body...)
}

func (t *mp4Tags) headSize() *int { return &t.size }

func (t *mp4Tags) noBlock() *bool { return &t.none }

// id3Genres are the ID3v1 genres (with Winamp's), as ffmpeg names them,
// which an M4A's "gnre" item numbers from 1.
var id3Genres = []string{
	"Blues", "Classic Rock", "Country", "Dance", "Disco", "Funk", "Grunge", "Hip-Hop",
	"Jazz", "Metal", "New Age", "Oldies", "Other", "Pop", "R&B", "Rap",
	"Reggae", "Rock", "Techno", "Industrial", "Alternative", "Ska", "Death Metal", "Pranks",
	"Soundtrack", "Euro-Techno", "Ambient", "Trip-Hop", "Vocal", "Jazz+Funk", "Fusion", "Trance",
	"Classical", "Instrumental", "Acid", "House", "Game", "Sound Clip", "Gospel", "Noise",
	"AlternRock", "Bass", "Soul", "Punk", "Space", "Meditative", "Instrumental Pop", "Instrumental Rock",
	"Ethnic", "Gothic", "Darkwave", "Techno-Industrial", "Electronic", "Pop-Folk", "Eurodance", "Dream",
	"Southern Rock", "Comedy", "Cult", "Gangsta", "Top 40", "Christian Rap", "Pop/Funk", "Jungle",
	"Native American", "Cabaret", "New Wave", "Psychedelic", "Rave", "Showtunes", "Trailer", "Lo-Fi",
	"Tribal", "Acid Punk", "Acid Jazz", "Polka", "Retro", "Musical", "Rock & Roll", "Hard Rock",
	"Folk", "Folk-Rock", "National Folk", "Swing", "Fast Fusion", "Bebop", "Latin", "Revival",
	"Celtic", "Bluegrass", "Avantgarde", "Gothic Rock", "Progressive Rock", "Psychedelic Rock", "Symphonic Rock", "Slow Rock",
	"Big Band", "Chorus", "Easy Listening", "Acoustic", "Humour", "Speech", "Chanson", "Opera",
	"Chamber Music", "Sonata", "Symphony", "Booty Bass", "Primus", "Porn Groove", "Satire", "Slow Jam",
	"Club", "Tango", "Samba", "Folklore", "Ballad", "Power Ballad", "Rhythmic Soul", "Freestyle",
	"Duet", "Punk Rock", "Drum Solo", "A Cappella", "Euro-House", "Dance Hall", "Goa", "Drum & Bass",
	"Club-House", "Hardcore Techno", "Terror", "Indie", "BritPop", "Negerpunk", "Polsk Punk", "Beat",
	"Christian Gangsta Rap", "Heavy Metal", "Black Metal", "Crossover", "Contemporary Christian", "Christian Rock", "Merengue", "Salsa",
	"Thrash Metal", "Anime", "Jpop", "Synthpop", "Abstract", "Art Rock", "Baroque", "Bhangra",
	"Big Beat", "Breakbeat", "Chillout", "Downtempo", "Dub", "EBM", "Eclectic", "Electro",
	"Electroclash", "Emo", "Experimental", "Garage", "Global", "IDM", "Illbient", "Industro-Goth",
	"Jam Band", "Krautrock", "Leftfield", "Lounge", "Math Rock", "New Romantic", "Nu-Breakz", "Post-Punk",
	"Post-Rock", "Psytrance", "Shoegaze", "Space Rock", "Trop Rock", "World Music", "Neoclassical", "Audiobook",
	"Audio Theatre", "Neue Deutsche Welle", "Podcast", "Indie Rock", "G-Funk", "Dubstep", "Garage Rock",
}
