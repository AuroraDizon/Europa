package main

// Changing what's written in a song: its name, artist, album, number and cover, and the name of its file.
// For MP3 and FLAC it goes into the file itself. The file is written anew beside the old one, the sound in it
// is compared, and only then does it take the old one's place. For other kinds it's kept in Europa.

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// change says what's new; what isn't there stays as it is.
type change struct {
	Title       *string `json:"t,omitempty"`
	Artist      *string `json:"a,omitempty"`
	Album       *string `json:"al,omitempty"`
	AlbumArtist *string `json:"aa,omitempty"`
	Genre       *string `json:"g,omitempty"`
	Year        *string `json:"y,omitempty"`
	No          *string `json:"n,omitempty"`
	Disc        *string `json:"d,omitempty"`
	pic         []byte  // a new cover
}

func (c change) empty() bool {
	return c.Title == nil && c.Artist == nil && c.Album == nil && c.AlbumArtist == nil && c.Genre == nil && c.Year == nil && c.No == nil && c.Disc == nil && c.pic == nil
}

func (c *change) tidy() {
	for _, p := range []*string{c.Title, c.Artist, c.Album, c.AlbumArtist, c.Genre, c.Year, c.No, c.Disc} {
		if p != nil {
			*p = clip(strings.Join(strings.Fields(strings.ReplaceAll(*p, "\x00", " ")), " "), 400)
		}
	}
}

// onto puts the changes on what's known of a song: for kinds of files they can't be written into.
func (c change) onto(t *Track) {
	set := func(to *string, from *string) {
		if from != nil {
			*to = *from
		}
	}
	num := func(to *int, from *string) {
		if from != nil {
			*to, _ = strconv.Atoi(strings.SplitN(*from, "/", 2)[0])
		}
	}
	set(&t.Artist, c.Artist)
	set(&t.Album, c.Album)
	set(&t.AlbumArtist, c.AlbumArtist)
	set(&t.Genre, c.Genre)
	if c.Title != nil && *c.Title != "" {
		t.Title = *c.Title
	}
	num(&t.Year, c.Year)
	num(&t.No, c.No)
	num(&t.DiscNo, c.Disc)
}

// and adds newer changes to older ones.
func (c change) and(n change) change {
	pick := func(a, b *string) *string {
		if b != nil {
			return b
		}
		return a
	}
	return change{pick(c.Title, n.Title), pick(c.Artist, n.Artist), pick(c.Album, n.Album), pick(c.AlbumArtist, n.AlbumArtist), pick(c.Genre, n.Genre), pick(c.Year, n.Year), pick(c.No, n.No), pick(c.Disc, n.Disc), nil}
}

var errInUse = errors.New("The file is being used right now. Stop the song, wait a moment and try again.")

// rewrite makes the new file. make writes it; from and to say where the sound starts in the old and new one.
func rewrite(p string, build func(old []byte) (head []byte, from int, err error)) error {
	old, err := os.ReadFile(p)
	if err != nil {
		return errors.New("The file can't be read. Is its drive connected?")
	}
	i, err := os.Stat(p)
	if err != nil {
		return err
	}
	head, from, err := build(old)
	if err != nil {
		return err
	}
	tmp := filepath.Join(filepath.Dir(p), ".europa-edit-"+newID(4)+filepath.Ext(p))
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, i.Mode().Perm())
	if err != nil {
		return errors.New("Europa may not write in this song's folder.")
	}
	defer os.Remove(tmp)
	_, err = f.Write(head)
	if err == nil {
		_, err = f.Write(old[from:])
	}
	if err == nil {
		err = f.Sync()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return errors.New("The new file couldn't be written. " + err.Error())
	}
	// read it back: the sound must be the same to the last byte
	now, err := os.ReadFile(tmp)
	if err != nil || len(now) != len(head)+len(old)-from || sha256.Sum256(now[len(head):]) != sha256.Sum256(old[from:]) || !bytes.Equal(now[:len(head)], head) {
		return errors.New("The new file didn't come out right, so the old one was left as it is.")
	}
	if err := os.Rename(tmp, p); err != nil {
		if os.IsPermission(err) || strings.Contains(err.Error(), "used by another") {
			return errInUse
		}
		return err
	}
	return nil
}

// ---- MP3

func syncsafe(b []byte) int {
	return int(b[0]&127)<<21 | int(b[1]&127)<<14 | int(b[2]&127)<<7 | int(b[3]&127)
}
func safe(n int) []byte {
	return []byte{byte(n >> 21 & 127), byte(n >> 14 & 127), byte(n >> 7 & 127), byte(n & 127)}
}

type id3Frame struct {
	id    string
	flags [2]byte
	data  []byte
}

// readID3 takes a tag apart. ok is false for ones in an old or unusual form; those are made anew.
func readID3(old []byte) (version byte, frames []id3Frame, from int, ok bool) {
	if len(old) < 10 || string(old[:3]) != "ID3" {
		return 3, nil, 0, true
	}
	version, from = old[3], 10+syncsafe(old[6:])
	if from > len(old) {
		return 3, nil, 0, false
	}
	b := old[10:from]
	if old[5]&0x10 != 0 {
		from = min(len(old), from+10) // a footer
	}
	if version != 3 && version != 4 {
		return 3, nil, from, false
	}
	if old[5]&0x80 != 0 && version == 3 {
		b = bytes.ReplaceAll(b, []byte{0xFF, 0}, []byte{0xFF})
	}
	if old[5]&0x40 != 0 && len(b) >= 4 { // more about the tag itself; it isn't needed
		n := int(binary.BigEndian.Uint32(b)) + 4
		if version == 4 {
			n = syncsafe(b)
		}
		if n > len(b) {
			return 3, nil, from, false
		}
		b = b[n:]
	}
	for len(b) >= 10 && b[0] != 0 {
		n := int(binary.BigEndian.Uint32(b[4:]))
		if version == 4 {
			n = syncsafe(b[4:])
		}
		if n < 0 || n > len(b)-10 {
			return version, frames, from, false
		}
		frames = append(frames, id3Frame{string(b[:4]), [2]byte{b[8], b[9]}, b[10 : 10+n]})
		b = b[10+n:]
	}
	return version, frames, from, true
}

func id3Text(s string) []byte {
	d := []byte{1, 0xFF, 0xFE}
	for _, u := range utf16s(s) {
		d = append(d, byte(u), byte(u>>8))
	}
	return d
}

func editMP3(p string, c change) error {
	return rewrite(p, func(old []byte) ([]byte, int, error) {
		version, frames, from, ok := readID3(old)
		if !ok { // keep at least what Europa knows of it
			i, err := os.Stat(p)
			if err != nil {
				return nil, 0, err
			}
			t := readTrack(p, i)
			s := func(v string) *string { return &v }
			was := change{Title: s(t.Title), Artist: s(t.Artist), Album: s(t.Album), AlbumArtist: s(t.AlbumArtist), Genre: s(t.Genre)}
			if t.Year > 0 {
				was.Year = s(strconv.Itoa(t.Year))
			}
			if t.No > 0 {
				was.No = s(strconv.Itoa(t.No))
			}
			pic := c.pic
			if pic == nil {
				pic = ownCover(p)
			}
			c = was.and(c)
			c.pic, version, frames = pic, 3, nil
		}
		year := "TYER"
		if version == 4 {
			year = "TDRC"
		}
		for _, x := range []struct {
			id string
			v  *string
		}{{"TIT2", c.Title}, {"TPE1", c.Artist}, {"TALB", c.Album}, {"TPE2", c.AlbumArtist}, {"TCON", c.Genre}, {year, c.Year}, {"TRCK", c.No}, {"TPOS", c.Disc}} {
			if x.v == nil {
				continue
			}
			frames = slices.DeleteFunc(frames, func(f id3Frame) bool {
				return f.id == x.id || x.id == year && (f.id == "TYER" || f.id == "TDRC")
			})
			if *x.v != "" {
				frames = append(frames, id3Frame{id: x.id, data: id3Text(*x.v)})
			}
		}
		if c.pic != nil {
			frames = slices.DeleteFunc(frames, func(f id3Frame) bool { return f.id == "APIC" })
			frames = append(frames, id3Frame{id: "APIC", data: append([]byte("\x00"+pictureKind(c.pic)+"\x00\x03\x00"), c.pic...)})
		}
		var b bytes.Buffer
		for _, f := range frames {
			b.WriteString(f.id)
			if version == 4 {
				b.Write(safe(len(f.data)))
			} else {
				b.Write(binary.BigEndian.AppendUint32(nil, uint32(len(f.data))))
			}
			b.Write(f.flags[:])
			b.Write(f.data)
		}
		b.Write(make([]byte, 1024)) // room for later
		if b.Len() >= 1<<28 {
			return nil, 0, errors.New("That cover is too large for an MP3.")
		}
		if from >= len(old) {
			return nil, 0, errors.New("There's no sound in this file.")
		}
		return append(append([]byte{'I', 'D', '3', version, 0, 0}, safe(b.Len())...), b.Bytes()...), from, nil
	})
}

// ---- FLAC

func editFLAC(p string, c change) error {
	return rewrite(p, func(old []byte) ([]byte, int, error) {
		bad := errors.New("This FLAC file is built in a way Europa doesn't know, so it was left as it is.")
		if len(old) < 42 || string(old[:4]) != "fLaC" {
			return nil, 0, bad
		}
		type block struct {
			kind byte
			data []byte
		}
		var blocks []block
		vendor, tags := "Europa", []string{}
		from := 4
		for last := false; !last; {
			if from+4 > len(old) {
				return nil, 0, bad
			}
			n := int(old[from+1])<<16 | int(old[from+2])<<8 | int(old[from+3])
			kind := old[from] & 127
			last = old[from]&128 != 0
			if from+4+n > len(old) {
				return nil, 0, bad
			}
			d := old[from+4 : from+4+n]
			from += 4 + n
			switch {
			case kind == 1: // empty room
			case kind == 4:
				var ok bool
				if vendor, tags, ok = readComments(d); !ok {
					return nil, 0, bad
				}
			case kind == 6 && c.pic != nil && len(d) > 4 && binary.BigEndian.Uint32(d) == 3:
			default:
				blocks = append(blocks, block{kind, d})
			}
		}
		if len(blocks) == 0 || blocks[0].kind != 0 || from >= len(old) {
			return nil, 0, bad
		}
		for _, x := range []struct {
			names string
			v     *string
		}{{"TITLE", c.Title}, {"ARTIST", c.Artist}, {"ALBUM", c.Album}, {"ALBUMARTIST ALBUM_ARTIST", c.AlbumArtist}, {"GENRE", c.Genre}, {"DATE YEAR", c.Year}, {"TRACKNUMBER", c.No}, {"DISCNUMBER", c.Disc}} {
			if x.v == nil {
				continue
			}
			names := strings.Fields(x.names)
			tags = slices.DeleteFunc(tags, func(t string) bool {
				n, _, _ := strings.Cut(t, "=")
				return slices.Contains(names, strings.ReplaceAll(strings.ToUpper(n), " ", ""))
			})
			if *x.v != "" {
				tags = append(tags, names[0]+"="+*x.v)
			}
		}
		le, be := binary.LittleEndian, binary.BigEndian
		vc := append(le.AppendUint32(nil, uint32(len(vendor))), vendor...)
		vc = le.AppendUint32(vc, uint32(len(tags)))
		for _, t := range tags {
			vc = append(le.AppendUint32(vc, uint32(len(t))), t...)
		}
		blocks = slices.Insert(blocks, 1, block{4, vc})
		if c.pic != nil {
			k := pictureKind(c.pic)
			d := append(be.AppendUint32(be.AppendUint32(nil, 3), uint32(len(k))), k...)
			d = append(d, make([]byte, 20)...)
			d = append(be.AppendUint32(d, uint32(len(c.pic))), c.pic...)
			blocks = append(blocks, block{6, d})
		}
		blocks = append(blocks, block{1, make([]byte, 4096)})
		head := []byte("fLaC")
		for i, b := range blocks {
			if len(b.data) >= 1<<24 {
				return nil, 0, errors.New("That cover is too large for a FLAC file.")
			}
			k := b.kind
			if i == len(blocks)-1 {
				k |= 128
			}
			head = append(append(head, k, byte(len(b.data)>>16), byte(len(b.data)>>8), byte(len(b.data))), b.data...)
		}
		return head, from, nil
	})
}

func readComments(d []byte) (vendor string, tags []string, ok bool) {
	le := binary.LittleEndian
	next := func() (string, bool) {
		if len(d) < 4 {
			return "", false
		}
		n := int(le.Uint32(d))
		if n < 0 || n > len(d)-4 {
			return "", false
		}
		s := string(d[4 : 4+n])
		d = d[4+n:]
		return s, true
	}
	if vendor, ok = next(); !ok || len(d) < 4 {
		return "", nil, false
	}
	n := int(le.Uint32(d))
	d = d[4:]
	for range n {
		s, ok := next()
		if !ok {
			return "", nil, false
		}
		tags = append(tags, s)
	}
	return vendor, tags, true
}

// ownCover is the picture inside a file, if it has one.
func ownCover(p string) (b []byte) {
	defer func() { recover() }()
	f, err := os.Open(p)
	if err != nil {
		return nil
	}
	defer f.Close()
	i, _ := f.Stat()
	if m, _ := readTag(f, i.Size(), strings.ToLower(filepath.Ext(p))); m != nil && m.Picture() != nil {
		return bytes.Clone(m.Picture().Data)
	}
	return nil
}

// ---- the library's side

func canWrite(p string) bool {
	e := strings.ToLower(filepath.Ext(p))
	return e == ".mp3" || e == ".flac"
}

// edit changes one song. inside is false when the changes are only kept in Europa.
func (l *Library) edit(id string, c change) (inside bool, err error) {
	l.scanMu.Lock() // not while the folders are being read
	defer l.scanMu.Unlock()
	t, ok := l.get(id)
	if !ok {
		return false, errors.New("That song isn't in the library any more.")
	}
	switch strings.ToLower(filepath.Ext(t.Path)) {
	case ".mp3":
		inside, err = true, editMP3(t.Path, c)
	case ".flac":
		inside, err = true, editFLAC(t.Path, c)
	default:
		c.pic = nil
		l.mu.Lock()
		l.edits[id] = l.edits[id].and(c)
		err = saveKept(l.dir, "edits", l.edits)
		l.mu.Unlock()
	}
	if err != nil {
		return
	}
	i, err := os.Stat(t.Path)
	if err != nil {
		return inside, err
	}
	n := readTrack(t.Path, i)
	n.Added, n.Loose = t.Added, t.Loose
	l.mu.Lock()
	defer l.mu.Unlock()
	l.edits[id].onto(n)
	l.tracks[id] = n
	l.sortBooks()
	return inside, nil
}

// rename gives a song's file another name, in the same folder. The song then has another ID.
func (l *Library) rename(id, name string) (string, error) {
	l.scanMu.Lock()
	defer l.scanMu.Unlock()
	t, ok := l.get(id)
	if !ok {
		return "", errors.New("That song isn't in the library any more.")
	}
	ext := filepath.Ext(t.Path)
	if len(name) > len(ext) && strings.EqualFold(name[len(name)-len(ext):], ext) {
		name = name[:len(name)-len(ext)]
	}
	if strings.TrimSpace(name) == "" {
		return "", errors.New("The file needs a name.")
	}
	to := filepath.Join(filepath.Dir(t.Path), fileName(name)+ext)
	if to == t.Path {
		return id, nil
	}
	if a, err := os.Stat(to); err == nil {
		if b, err := os.Stat(t.Path); err != nil || !os.SameFile(a, b) { // the same one: only capitals change
			return "", fmt.Errorf("There's already a file named “%s” in that folder.", filepath.Base(to))
		}
	}
	if err := os.Rename(t.Path, to); err != nil {
		return "", errInUse
	}
	new_ := trackID(to)
	l.mu.Lock()
	defer l.mu.Unlock()
	n := t
	n.ID, n.Path = new_, to
	delete(l.tracks, id)
	l.tracks[new_] = &n
	if e, ok := l.edits[id]; ok {
		delete(l.edits, id)
		l.edits[new_] = e
		saveKept(l.dir, "edits", l.edits)
	}
	l.sortBooks()
	return new_, nil
}

// moved tells everything that knows songs by their ID that one has another now.
func (a *App) moved(old, now string) {
	if old == now {
		return
	}
	swap := func(l []string) (out []string, did bool) {
		out = slices.Clone(l)
		for i := range out {
			if out[i] == old {
				out[i], did = now, true
			}
		}
		return
	}
	a.lists.mu.Lock()
	next, any := slices.Clone(a.lists.list), false
	for i := range next {
		if t, did := swap(next[i].Tracks); did {
			next[i].Tracks, any = t, true
		}
	}
	if any && saveKept(a.dir, "playlists", next) == nil {
		a.lists.list = next
	}
	a.lists.mu.Unlock()
	h := a.heard
	h.mu.Lock()
	for i := range h.plays {
		if h.plays[i].ID == old {
			h.plays[i].ID = now
		}
	}
	save(h.dir, "played", h.plays)
	h.mu.Unlock()
	a.pods.mu.Lock()
	if x, ok := a.pods.heard[old]; ok {
		delete(a.pods.heard, old)
		a.pods.heard[now] = x
		save(a.dir, "progress", a.pods.heard)
	}
	a.pods.mu.Unlock()
}

func (a *App) editAPI(w http.ResponseWriter, r *http.Request, what string) bool {
	switch r.Method + " " + what {
	case "GET edit":
		t, ok := a.lib.get(r.URL.Query().Get("id"))
		if !ok {
			fail(w, 404, "That song isn't in the library any more.")
			return true
		}
		reply(w, 200, map[string]any{"file": strings.TrimSuffix(filepath.Base(t.Path), filepath.Ext(t.Path)), "ext": filepath.Ext(t.Path), "inside": canWrite(t.Path)})
	case "POST edit":
		var ask struct {
			Songs map[string]change
			Files map[string]string // new file names, by song
			Cover []byte
		}
		if err := read(r, &ask); err != nil {
			fail(w, 400, "That's too large. Choose a smaller picture for the cover.")
			return true
		}
		if len(ask.Cover) > 0 {
			c, kind, err := image.DecodeConfig(bytes.NewReader(ask.Cover))
			if err != nil || kind != "jpeg" && kind != "png" || c.Width*c.Height > 40e6 {
				fail(w, 400, "That picture can't be a cover. Use a JPEG or PNG.")
				return true
			}
		}
		done_, only, problems, moved := 0, 0, []string{}, map[string]string{}
		for id, c := range ask.Songs {
			c.tidy()
			if len(ask.Cover) > 0 {
				c.pic = ask.Cover
			}
			t, _ := a.lib.get(id)
			if !c.empty() {
				inside, err := a.lib.edit(id, c)
				if err != nil {
					problems = append(problems, fmt.Sprintf("“%s”: %s", t.Title, err))
					continue
				}
				if !inside {
					only++
				}
			}
			if name, ok := ask.Files[id]; ok {
				now, err := a.lib.rename(id, name)
				if err != nil {
					problems = append(problems, fmt.Sprintf("“%s”: %s", t.Title, err))
					continue
				}
				if now != id {
					moved[id] = now
					a.moved(id, now)
				}
			}
			done_++
		}
		a.lib.mu.Lock()
		err := a.lib.keep()
		a.lib.mu.Unlock()
		if err != nil {
			problems = append(problems, "The library couldn't be saved. "+err.Error())
		}
		a.tell("playlists", nil)
		reply(w, 200, map[string]any{"done": done_, "only": only, "problems": problems, "moved": moved})
	default:
		return false
	}
	return true
}
