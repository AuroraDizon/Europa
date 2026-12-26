package main

// Copying CDs to files, and burning songs to CDs. What differs between Windows and Linux is in
// disc_windows.go and disc_linux.go.

import (
	"bytes"
	"crypto/sha1"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

type driveInfo struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type cdTrack struct {
	No    int  `json:"no"`
	Start int  `json:"-"` // sector, counted from the start of the music
	Len   int  `json:"-"`
	Data  bool `json:"data,omitempty"`
}

type toc struct {
	Tracks []cdTrack
	End    int // the first sector after the music
}

type cdDrive interface {
	toc() (toc, error)
	read(sector, n int, buf []byte) error // n sectors of sound, at most 26
	Close() error
}

type blank struct { // what's in the drive, for burning
	Disc       bool   `json:"disc"`       // there's one
	Blank      bool   `json:"blank"`      // it can be written
	Rewritable bool   `json:"rewritable"` // it can be emptied first
	Seconds    int    `json:"seconds"`    // room for music
	Problem    string `json:"problem,omitempty"`
}

type jobState struct {
	Kind   string  `json:"kind"` // rip, burn or erase
	Busy   bool    `json:"busy"`
	Stage  string  `json:"stage"`
	Track  int     `json:"track"`
	Of     int     `json:"of"`
	Part   float64 `json:"part"` // of this track, 0 to 1; -1 when it can't be told
	Error  string  `json:"error,omitempty"`
	Done   string  `json:"done,omitempty"`
	Damage int     `json:"damage,omitempty"`
}

type Disc struct {
	app  *App
	mu   sync.Mutex
	job  jobState
	stop bool
	last time.Time
}

func (d *Disc) working() bool  { d.mu.Lock(); defer d.mu.Unlock(); return d.job.Busy }
func (d *Disc) stopping() bool { d.mu.Lock(); defer d.mu.Unlock(); return d.stop }
func (d *Disc) cancel()        { d.mu.Lock(); d.stop = true; d.mu.Unlock() }

func (d *Disc) step(change func(*jobState)) {
	d.mu.Lock()
	was := d.job
	change(&d.job)
	j := d.job
	quietly := was.Stage == j.Stage && was.Track == j.Track && was.Busy == j.Busy && time.Since(d.last) < 250*time.Millisecond
	if !quietly {
		d.last = time.Now()
	}
	d.mu.Unlock()
	if !quietly {
		d.app.tell("disc", j)
	}
}

// begin runs one job at a time.
func (d *Disc) begin(kind, stage string, of int, fn func() (string, error)) error {
	d.mu.Lock()
	if d.job.Busy {
		d.mu.Unlock()
		return errors.New("The CD drive is busy.")
	}
	d.job, d.stop = jobState{Kind: kind, Busy: true, Stage: stage, Of: of}, false
	d.mu.Unlock()
	d.app.tell("disc", d.job)
	go func() {
		say, err := "", error(nil)
		func() {
			defer func() {
				if r := recover(); r != nil {
					err = fmt.Errorf("Something went wrong with the CD drive. (%v)", r)
				}
			}()
			say, err = fn()
		}()
		d.step(func(j *jobState) {
			j.Busy, j.Done = false, say
			if err != nil {
				j.Error, j.Done = err.Error(), ""
			}
		})
	}()
	return nil
}

func (d *Disc) open(id string) (cdDrive, error) {
	if d.app.pretend != "" {
		return openPretend(d.app.pretend)
	}
	return openDrive(id)
}

type ripTrack struct {
	No     int    `json:"no"`
	Title  string `json:"title"`
	Artist string `json:"artist"`
}
type ripAsk struct {
	Drive, Artist, Album, Genre, Folder, Kind, Release string
	Year                                               string
	Tracks                                             []ripTrack
}

func (d *Disc) api(w http.ResponseWriter, r *http.Request, what string) bool {
	q := r.URL.Query()
	drive := q.Get("drive")
	switch r.Method + " " + what {
	case "GET disc/drives":
		if d.app.pretend != "" {
			reply(w, 200, []driveInfo{{"pretend", "Pretend CD drive (for testing)"}})
			return true
		}
		reply(w, 200, append([]driveInfo{}, drives()...))
	case "GET disc/job":
		d.mu.Lock()
		j := d.job
		d.mu.Unlock()
		reply(w, 200, j)
	case "GET disc/toc":
		if d.working() {
			fail(w, 409, "The CD drive is busy.")
			return true
		}
		c, err := d.open(drive)
		if err != nil {
			fail(w, 400, err.Error())
			return true
		}
		defer c.Close()
		t, err := c.toc()
		if err != nil {
			fail(w, 400, err.Error())
			return true
		}
		type row struct {
			No   int     `json:"no"`
			Len  float64 `json:"len"`
			Data bool    `json:"data,omitempty"`
		}
		rows := []row{}
		for _, x := range t.Tracks {
			rows = append(rows, row{x.No, float64(x.Len) / 75, x.Data})
		}
		reply(w, 200, map[string]any{"id": t.discID(), "toc": t.lookup(), "tracks": rows})
	case "GET disc/names":
		out, err := lookUp(q.Get("id"), q.Get("toc"))
		if err != nil {
			fail(w, 502, err.Error())
			return true
		}
		reply(w, 200, out)
	case "GET disc/blank":
		if d.working() {
			fail(w, 409, "The CD drive is busy.")
			return true
		}
		if d.app.pretend != "" {
			reply(w, 200, blank{Disc: true, Blank: true, Seconds: 80 * 60})
			return true
		}
		reply(w, 200, inDrive(drive))
	case "POST disc/folder":
		d.app.choosing(1)
		dir, err := pickFolder("Choose where to keep the music", q.Get("now"))
		d.app.choosing(-1)
		reply(w, 200, map[string]any{"folder": dir, "type": err != nil})
	case "GET disc/folder":
		dir := d.app.lib.lastFolder()
		if dir == "" {
			dir = musicFolder()
		}
		reply(w, 200, map[string]string{"folder": dir})
	case "POST disc/rip":
		var ask ripAsk
		err := read(r, &ask)
		if err == nil && len(ask.Tracks) == 0 {
			err = errors.New("Tick at least one song.")
		}
		if err == nil && !filepath.IsAbs(ask.Folder) {
			err = errors.New("Choose a folder to keep the music in.")
		}
		if err == nil && !slices.Contains([]string{"flac", "wav", "mp3"}, ask.Kind) {
			err = errors.New("Choose a kind of file.")
		}
		if err == nil {
			err = d.begin("rip", "Reading the CD", len(ask.Tracks), func() (string, error) { return d.rip(ask) })
		}
		done(w, err)
	case "POST disc/burn":
		var ask struct {
			Drive  string
			Tracks []string
			Erase  bool
		}
		if err := read(r, &ask); err != nil {
			done(w, err)
			return true
		}
		var songs []Track
		for _, id := range ask.Tracks {
			if t, ok := d.app.lib.get(id); ok {
				songs = append(songs, t)
			}
		}
		if len(songs) == 0 || len(songs) > 99 {
			fail(w, 400, "A CD holds 1 to 99 songs.")
			return true
		}
		done(w, d.begin("burn", "Getting the songs ready", len(songs), func() (string, error) { return d.burn(ask.Drive, songs, ask.Erase) }))
	case "POST disc/erase":
		done(w, d.begin("erase", "Emptying the CD", 0, func() (string, error) { return "The CD is empty again.", eraseDisc(drive) }))
	case "POST disc/eject":
		if d.working() {
			fail(w, 409, "The CD drive is busy.")
			return true
		}
		if d.app.pretend == "" {
			done(w, eject(drive))
			return true
		}
		done(w, nil)
	case "POST disc/cancel":
		d.cancel()
		done(w, nil)
	default:
		return false
	}
	return true
}

// ---- copying

func (d *Disc) rip(ask ripAsk) (string, error) {
	c, err := d.open(ask.Drive)
	if err != nil {
		return "", err
	}
	defer c.Close()
	t, err := c.toc()
	if err != nil {
		return "", err
	}
	artist, album := strings.TrimSpace(ask.Artist), strings.TrimSpace(ask.Album)
	if artist == "" {
		artist = "Unknown artist"
	}
	if album == "" {
		album = "CD " + time.Now().Format("2006-01-02 1504")
	}
	dir := filepath.Join(ask.Folder, fileName(artist), fileName(album))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", errors.New("The folder couldn't be made. " + err.Error())
	}
	var pic []byte
	if ask.Release != "" {
		pic = coverOf(ask.Release)
	}
	if pic == nil {
		if p := folderCover(filepath.Join(dir, "x")); p != "" {
			pic, _ = os.ReadFile(p)
		}
	} else if folderCover(filepath.Join(dir, "x")) == "" {
		n := "cover.jpg"
		if pictureKind(pic) == "image/png" {
			n = "cover.png"
		}
		os.WriteFile(filepath.Join(dir, n), pic, 0o644)
	}
	damage := 0
	for i, x := range ask.Tracks {
		k := slices.IndexFunc(t.Tracks, func(y cdTrack) bool { return y.No == x.No && !y.Data })
		if k < 0 {
			return "", errors.New("The CD in the drive has changed.")
		}
		from := t.Tracks[k]
		if x.Title = strings.TrimSpace(x.Title); x.Title == "" {
			x.Title = fmt.Sprintf("Track %02d", x.No)
		}
		who := strings.TrimSpace(x.Artist)
		if who == "" {
			who = artist
		}
		d.step(func(j *jobState) { j.Stage, j.Track, j.Part = x.Title, i+1, 0 })
		name := filepath.Join(dir, fileName(fmt.Sprintf("%02d %s", x.No, x.Title))+"."+ask.Kind)
		src := &cdSource{c: c, at: from.Start, left: from.Len, all: from.Len, stop: d.stopping, each: func(p float64) { d.step(func(j *jobState) { j.Part = p }) }}
		tags := song{Title: x.Title, Artist: who, Album: album, AlbumArtist: artist, Genre: strings.TrimSpace(ask.Genre), Year: strings.TrimSpace(ask.Year), No: x.No, Of: len(t.Tracks), Pic: pic}
		tmp := filepath.Join(dir, ".europa-part."+ask.Kind)
		err := writeSong(tmp, ask.Kind, src, tags)
		if err != nil {
			os.Remove(tmp)
			return "", err
		}
		if err := os.Rename(tmp, name); err != nil {
			return "", err
		}
		damage += src.bad
		d.step(func(j *jobState) { j.Damage = damage })
	}
	if d.app.lib.addFolders([]string{ask.Folder}); true {
		go d.app.lib.scan()
	}
	say := fmt.Sprintf("“%s” is in your library.", album)
	if damage > 0 {
		say += fmt.Sprintf(" The CD has scratches: about %.1f seconds couldn't be read and are silent.", float64(damage)/75)
	}
	return say, nil
}

// cdSource is one song on a CD, as sound.
type cdSource struct {
	c             cdDrive
	at, left, all int
	bad           int
	stop          func() bool
	each          func(float64)
	buf           []byte
}

func (s *cdSource) format() (int, int, int) { return cdRate, 2, 16 }
func (s *cdSource) Close() error            { return nil }
func (s *cdSource) read(out []int32) (int, error) {
	n := 0
	for n < len(out) {
		if len(s.buf) == 0 {
			if s.left == 0 {
				if n == 0 {
					return 0, io.EOF
				}
				break
			}
			if s.stop() {
				return 0, errStopped
			}
			if err := s.fill(); err != nil {
				return 0, err
			}
		}
		k := min(len(s.buf), (len(out)-n)*2) &^ 3
		if k == 0 {
			break
		}
		unpack(s.buf[:k], out[n:], 2, 16, false, false, false)
		n += k / 2
		s.buf = s.buf[k:]
	}
	return n, nil
}

func (s *cdSource) fill() error {
	n := min(26, s.left)
	b := make([]byte, n*cdSector)
	var err error
	for range 4 {
		if err = s.c.read(s.at, n, b); err == nil {
			break
		}
	}
	if err != nil { // find out which parts are damaged, and leave only those silent
		lost := 0
		for i := range n {
			one := b[i*cdSector : (i+1)*cdSector]
			var e error
			for range 6 {
				if s.stop() {
					return errStopped
				}
				if e = s.c.read(s.at+i, 1, one); e == nil {
					break
				}
			}
			if e != nil {
				clear(one)
				lost++
			}
		}
		s.bad += lost
		if s.bad > 75*60 || lost == n && s.bad >= 26*8 && s.bad > (s.all-s.left)/2 {
			return errors.New("The CD can't be read. It may be too scratched, or it was taken out.")
		}
	}
	s.at += n
	s.left -= n
	s.buf = b
	s.each(1 - float64(s.left)/float64(s.all))
	return nil
}

type song struct {
	Title, Artist, Album, AlbumArtist, Genre, Year string
	No, Of                                         int
	Pic                                            []byte
}

func writeSong(p, kind string, src audio, t song) error {
	f, err := os.Create(p)
	if err != nil {
		return err
	}
	defer f.Close()
	switch kind {
	case "flac":
		tags := []string{}
		for _, x := range [][2]string{{"TITLE", t.Title}, {"ARTIST", t.Artist}, {"ALBUM", t.Album}, {"ALBUMARTIST", t.AlbumArtist}, {"GENRE", t.Genre}, {"DATE", t.Year}} {
			if x[1] != "" {
				tags = append(tags, x[0]+"="+x[1])
			}
		}
		tags = append(tags, fmt.Sprintf("TRACKNUMBER=%d", t.No), fmt.Sprintf("TRACKTOTAL=%d", t.Of))
		err = writeFLAC(f, src, tags, t.Pic, nil)
	case "wav":
		f.Write(make([]byte, 44))
		var n int64
		if n, err = toCD(f, src, func() bool { return false }); err == nil {
			tag := id3(t) // most players find a song's names here
			chunk := append([]byte("id3 "), byte(len(tag)), byte(len(tag)>>8), byte(len(tag)>>16), byte(len(tag)>>24))
			chunk = append(chunk, tag...)
			if len(tag)&1 == 1 {
				chunk = append(chunk, 0)
			}
			f.Write(chunk)
			h := wavHeader(n)
			all := uint32(36 + n + int64(len(chunk)))
			copy(h[4:], []byte{byte(all), byte(all >> 8), byte(all >> 16), byte(all >> 24)})
			_, err = f.WriteAt(h, 0)
		}
	case "mp3":
		if _, err = f.Write(id3(t)); err == nil {
			err = writeMP3(f, src)
		}
	}
	if err != nil {
		return err
	}
	return f.Sync()
}

// id3 is the block at the start of an MP3 that says what it is.
func id3(t song) []byte {
	var b bytes.Buffer
	frame := func(id string, data []byte) {
		n := len(data)
		b.WriteString(id)
		b.Write([]byte{byte(n >> 24), byte(n >> 16), byte(n >> 8), byte(n), 0, 0})
		b.Write(data)
	}
	text := func(id, s string) {
		if s == "" {
			return
		}
		d := []byte{1, 0xFF, 0xFE}
		for _, r := range utf16s(s) {
			d = append(d, byte(r), byte(r>>8))
		}
		frame(id, d)
	}
	text("TIT2", t.Title)
	text("TPE1", t.Artist)
	text("TALB", t.Album)
	text("TPE2", t.AlbumArtist)
	text("TCON", t.Genre)
	text("TYER", t.Year)
	text("TRCK", fmt.Sprintf("%d/%d", t.No, t.Of))
	if t.Pic != nil {
		frame("APIC", append([]byte("\x00"+pictureKind(t.Pic)+"\x00\x03\x00"), t.Pic...))
	}
	n := b.Len()
	return append([]byte{'I', 'D', '3', 3, 0, 0, byte(n >> 21 & 127), byte(n >> 14 & 127), byte(n >> 7 & 127), byte(n & 127)}, b.Bytes()...)
}

// ---- burning

func (d *Disc) burn(drive string, songs []Track, erase bool) (string, error) {
	tmp, err := os.MkdirTemp("", "europa-burn-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)
	room := blank{Blank: true, Seconds: 80 * 60}
	if d.app.pretend == "" {
		if room = inDrive(drive); room.Problem != "" && !(erase && room.Rewritable) {
			return "", errors.New(room.Problem)
		}
	}
	// all songs are made ready first, so that the drive never has to wait for one
	var files []string
	sectors := 0
	for i, t := range songs {
		d.step(func(j *jobState) { j.Stage, j.Track, j.Part = "Getting ready: "+t.Title, i+1, -1 })
		src, err := openAudio(t.Path)
		if err != nil {
			return "", fmt.Errorf("“%s” can't be burned. %w", t.Title, err)
		}
		p := filepath.Join(tmp, fmt.Sprintf("%02d.wav", i+1))
		f, err := os.Create(p)
		if err != nil {
			src.Close()
			return "", err
		}
		f.Write(make([]byte, 44))
		n, err := toCD(f, src, d.stopping)
		src.Close()
		if err == nil && n < 75*cdSector/2 {
			err = errors.New("There's no sound in it.")
		}
		if err == nil { // whole sectors, and at least the four seconds a CD asks for
			full := max((n+cdSector-1)/cdSector, 300) * cdSector
			_, err = f.Write(make([]byte, full-n))
			n = full
		}
		if err == nil {
			_, err = f.WriteAt(wavHeader(n), 0)
		}
		if e := f.Close(); err == nil {
			err = e
		}
		if err != nil {
			if err == errStopped {
				return "", err
			}
			return "", fmt.Errorf("“%s” can't be burned. %w", t.Title, err)
		}
		files = append(files, p)
		sectors += int(n/cdSector) + 150
	}
	if room.Seconds > 0 && !erase && sectors > room.Seconds*75 {
		over := (sectors - room.Seconds*75 + 74) / 75
		return "", fmt.Errorf("These songs are %d:%02d too long for this CD. Take some out.", over/60, over%60)
	}
	if d.stopping() {
		return "", errStopped
	}
	if erase && d.app.pretend == "" {
		d.step(func(j *jobState) { j.Stage, j.Track, j.Part = "Emptying the CD", 0, -1 })
		if err := eraseDisc(drive); err != nil {
			return "", err
		}
	}
	step := func(stage string, track int, part float64) {
		d.step(func(j *jobState) { j.Stage, j.Track, j.Part = stage, track, part })
	}
	if d.app.pretend != "" {
		err = burnPretend(d.app.pretend, files, step, d.stopping)
	} else {
		err = burnDisc(drive, files, step, d.stopping)
	}
	if err != nil {
		return "", err
	}
	return "The CD is ready.", nil
}

// ---- what a CD is called

// discID is the name MusicBrainz knows a CD by: worked out from where its songs start.
func (t toc) discID() string {
	var at [100]int
	first, last := 0, 0
	for _, x := range t.Tracks {
		if x.Data {
			continue
		}
		if first == 0 {
			first = x.No
		}
		last = x.No
		at[x.No] = x.Start + 150
	}
	at[0] = t.End + 150
	h := sha1.New()
	fmt.Fprintf(h, "%02X%02X", first, last)
	for _, v := range at {
		fmt.Fprintf(h, "%08X", v)
	}
	return strings.NewReplacer("+", ".", "/", "_", "=", "-").Replace(base64.StdEncoding.EncodeToString(h.Sum(nil)))
}

func (t toc) lookup() string {
	var s []string
	first, last := 0, 0
	for _, x := range t.Tracks {
		if x.Data {
			continue
		}
		if first == 0 {
			first = x.No
		}
		last = x.No
		s = append(s, fmt.Sprint(x.Start+150))
	}
	return fmt.Sprintf("%d %d %d %s", first, last, t.End+150, strings.Join(s, " "))
}

// settle works out how long each song is. A CD with files after the music has a gap of 11,400 sectors
// before them, which isn't music.
func (t *toc) settle() {
	for i := range t.Tracks {
		end := t.End
		if i+1 < len(t.Tracks) {
			end = t.Tracks[i+1].Start
			if t.Tracks[i+1].Data && !t.Tracks[i].Data {
				end -= 11400
			}
		}
		t.Tracks[i].Len = max(0, end-t.Tracks[i].Start)
	}
	for n := len(t.Tracks); n > 0; n-- {
		if x := t.Tracks[n-1]; !x.Data {
			t.End = x.Start + x.Len
			break
		}
	}
}

type release struct {
	ID     string     `json:"id"`
	Title  string     `json:"title"`
	Artist string     `json:"artist"`
	Year   string     `json:"year"`
	Tracks []ripTrack `json:"tracks"`
}

var (
	musicBrainz = "https://musicbrainz.org"
	coverArt    = "https://coverartarchive.org"
	online      = &http.Client{Timeout: 20 * time.Second}
	patience    = 1500 * time.Millisecond
)

func ask(u string) (*http.Response, error) {
	req, err := http.NewRequest("GET", u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Europa/"+appVersion+" (Solless music player)")
	return online.Do(req)
}

// lookUp asks MusicBrainz for the CDs that have songs of exactly these lengths. Only that is sent.
func lookUp(id, toc string) ([]release, error) {
	if len(id) != 28 {
		return nil, errors.New("There's no music CD to look up.")
	}
	var r *http.Response
	var err error
	for try := range 4 { // it's often busy for a moment
		if try > 0 {
			time.Sleep(patience)
		}
		if r, err = ask(musicBrainz + "/ws/2/discid/" + url.PathEscape(id) + "?fmt=json&inc=artist-credits+recordings&toc=" + url.QueryEscape(toc)); err != nil || r.StatusCode != 503 || try == 3 {
			break
		}
		r.Body.Close()
	}
	if err != nil {
		return nil, errors.New("MusicBrainz couldn't be reached. You can type the names yourself.")
	}
	defer r.Body.Close()
	if r.StatusCode == 404 {
		return []release{}, nil
	}
	if r.StatusCode != 200 {
		return nil, fmt.Errorf("MusicBrainz is busy (%d). Try again in a moment, or type the names yourself.", r.StatusCode)
	}
	type credit []struct{ Name, Joinphrase string }
	name := func(c credit) (s string) {
		for _, x := range c {
			s += x.Name + x.Joinphrase
		}
		return
	}
	var v struct {
		Releases []struct {
			ID, Title, Date string
			Artist          credit `json:"artist-credit"`
			Media           []struct {
				Position int
				Discs    []struct{ ID string }
				Tracks   []struct {
					Position int
					Title    string
					Artist   credit `json:"artist-credit"`
				}
			}
		}
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 16<<20)).Decode(&v); err != nil {
		return nil, errors.New("MusicBrainz' answer couldn't be read.")
	}
	songs := len(strings.Fields(toc)) - 3
	out := []release{}
	for _, x := range v.Releases {
		best := -1
		for i, m := range x.Media {
			if slices.ContainsFunc(m.Discs, func(d struct{ ID string }) bool { return d.ID == id }) {
				best = i
				break
			}
			if best < 0 && len(m.Tracks) == songs {
				best = i
			}
		}
		if best < 0 {
			continue
		}
		o := release{ID: x.ID, Title: x.Title, Artist: name(x.Artist), Year: x.Date[:min(4, len(x.Date))]}
		if len(x.Media) > 1 {
			o.Title += fmt.Sprintf(" (disc %d)", x.Media[best].Position)
		}
		for _, t := range x.Media[best].Tracks {
			o.Tracks = append(o.Tracks, ripTrack{t.Position, t.Title, name(t.Artist)})
		}
		if out = append(out, o); len(out) == 12 {
			break
		}
	}
	return out, nil
}

func coverOf(id string) []byte {
	r, err := ask(coverArt + "/release/" + url.PathEscape(id) + "/front-500")
	if err != nil {
		return nil
	}
	defer r.Body.Close()
	b, err := io.ReadAll(io.LimitReader(r.Body, 8<<20))
	if err != nil || r.StatusCode != 200 || len(b) < 100 || !bytes.HasPrefix(b, []byte("\xFF\xD8")) && !bytes.HasPrefix(b, []byte("\x89PNG")) {
		return nil
	}
	return b
}

// ---- a drive that isn't there, made of a folder of songs: for trying this without one

type pretendCD struct {
	b []byte
	t toc
}

func openPretend(dir string) (cdDrive, error) {
	p := &pretendCD{}
	all, _ := filepath.Glob(filepath.Join(dir, "*.*"))
	var b bytes.Buffer
	for _, f := range all {
		if _, ok := mimes[strings.ToLower(filepath.Ext(f))]; !ok || len(p.t.Tracks) == 20 {
			continue
		}
		a, err := openAudio(f)
		if err != nil {
			continue
		}
		p.t.Tracks = append(p.t.Tracks, cdTrack{No: len(p.t.Tracks) + 1, Start: b.Len() / cdSector})
		n, err := toCD(&b, a, func() bool { return false })
		a.Close()
		if err != nil {
			return nil, err
		}
		b.Write(make([]byte, (cdSector-n%cdSector)%cdSector))
	}
	if len(p.t.Tracks) == 0 {
		return nil, errors.New("There's no CD in the drive.")
	}
	p.b, p.t.End = b.Bytes(), b.Len()/cdSector
	p.t.settle()
	return p, nil
}
func (p *pretendCD) toc() (toc, error) { return p.t, nil }
func (p *pretendCD) Close() error      { return nil }
func (p *pretendCD) read(at, n int, b []byte) error {
	time.Sleep(time.Millisecond)
	copy(b, p.b[at*cdSector:(at+n)*cdSector])
	return nil
}

func burnPretend(dir string, files []string, step func(string, int, float64), stop func() bool) error {
	out := filepath.Join(dir, "burned")
	os.MkdirAll(out, 0o755)
	for i, f := range files {
		for p := 0.; p < 1; p += .1 {
			if stop() {
				return errStopped
			}
			step("Burning", i+1, p)
			time.Sleep(60 * time.Millisecond)
		}
		b, err := os.ReadFile(f)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(out, filepath.Base(f)), b, 0o644); err != nil {
			return err
		}
	}
	return nil
}
