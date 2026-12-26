package main

// The music library: which files there are, and what's written in them.

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

type Track struct {
	ID          string  `json:"id"`
	Title       string  `json:"t"`
	Artist      string  `json:"a,omitempty"`
	Album       string  `json:"al,omitempty"`
	AlbumArtist string  `json:"aa,omitempty"`
	Genre       string  `json:"g,omitempty"`
	Year        int     `json:"y,omitempty"`
	No          int     `json:"n,omitempty"`
	DiscNo      int     `json:"d,omitempty"`
	Length      float64 `json:"len,omitempty"` // seconds
	Rate        int     `json:"hz,omitempty"`
	Kbps        int     `json:"kbps,omitempty"`
	Kind        string  `json:"f"`
	Cover       bool    `json:"c,omitempty"`
	Added       int64   `json:"at,omitempty"`
	Path        string  `json:"-"`
	Mod         int64   `json:"-"`
	Size        int64   `json:"-"`
	Loose       bool    `json:"loose,omitempty"` // opened from a folder outside the library
	Book        bool    `json:"b,omitempty"`     // part of an audiobook
}

// stored is a Track with the parts that aren't sent to phones.
type stored struct {
	Track
	Path string `json:"path"`
	Mod  int64  `json:"mod"`
	Size int64  `json:"size"`
}

// What each kind is called on the web. Those that players can't play themselves have no type; they're
// turned into FLAC when they're wanted.
var mimes = map[string]string{".mp3": "audio/mpeg", ".flac": "audio/flac", ".wav": "audio/wav", ".ogg": "audio/ogg", ".oga": "audio/ogg", ".opus": "audio/ogg",
	".m4a": "audio/mp4", ".aac": "audio/aac", ".webm": "audio/webm", ".m4b": "audio/mp4", ".mp4": "audio/mp4",
	".wma": "", ".aif": "", ".aiff": "", ".ape": "", ".wv": "", ".dsf": "", ".mpc": "", ".tta": "", ".alac": ""}

type Library struct {
	dir  string
	tell func(string, any)

	scanMu sync.Mutex // one scan at a time
	mu     sync.Mutex
	dirs   []string
	books  []string          // folders that were said to hold audiobooks
	tracks map[string]*Track // by ID
	edits  map[string]change // for files that can't hold them
	notes  map[string]string // what the last scan says about each folder
	busy   bool
	found  int
	cached []byte
	etag   string

	convMu sync.Mutex

	opening atomic.Int32 // songs being opened to play them
	played  atomic.Int64 // when the last one was, in milliseconds
}

// warm reads the start of a song that's about to play, while a scan keeps off the drive.
func (l *Library) warm(f io.ReadSeeker) {
	l.opening.Add(1)
	defer l.opening.Add(-1)
	l.played.Store(time.Now().UnixMilli())
	io.CopyN(io.Discard, f, 512<<10)
	f.Seek(0, io.SeekStart)
	l.played.Store(time.Now().UnixMilli())
}

// giveWay lets songs that play go first: a scan stops while one is opened, and reads no more than two
// files at a time for some minutes after. At the end of the scan it doesn't wait.
func (l *Library) giveWay(reader int, last <-chan struct{}) {
	for {
		ago := time.Since(time.UnixMilli(l.played.Load()))
		if l.opening.Load() == 0 && ago > time.Second && (reader < 2 || ago > 5*time.Minute) {
			return
		}
		select {
		case <-last:
			return
		case <-time.After(50 * time.Millisecond):
		}
	}
}

// readerVersion goes up when songs are to be read again, because Europa understands more of them.
const readerVersion = 2

type libraryFile struct {
	Reader  int      `json:"reader"`
	Folders []string `json:"folders"`
	Books   []string `json:"books,omitempty"`
	Tracks  []stored `json:"tracks"`
}

func openLibrary(dir string, tell func(string, any)) *Library {
	f := load[libraryFile](dir, "library")
	l := &Library{dir: dir, tell: tell, dirs: f.Folders, books: f.Books, tracks: map[string]*Track{}}
	if l.edits = load[map[string]change](dir, "edits"); l.edits == nil {
		l.edits = map[string]change{}
	}
	for _, s := range f.Tracks {
		t := s.Track
		t.Path, t.Mod, t.Size = s.Path, s.Mod, s.Size
		if f.Reader != readerVersion {
			t.Mod = 0 // the next look round reads it again
		}
		l.tracks[t.ID] = &t
	}
	return l
}

func (l *Library) folders() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]string{}, l.dirs...)
}

type folderRow struct {
	Path string `json:"path"`
	Book bool   `json:"book"`
	Note string `json:"note,omitempty"`
}

func (l *Library) foldersNow() []folderRow {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := []folderRow{}
	for _, d := range l.dirs {
		out = append(out, folderRow{d, slices.ContainsFunc(l.books, func(b string) bool { return within(d, b) }), l.notes[d]})
	}
	return out
}

func (l *Library) lastFolder() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.dirs) == 0 {
		return ""
	}
	return l.dirs[len(l.dirs)-1]
}

func (l *Library) addFolders(dirs []string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, d := range dirs {
		d = filepath.Clean(d)
		if !slices.ContainsFunc(l.dirs, func(x string) bool { return within(d, x) }) {
			l.dirs = slices.DeleteFunc(l.dirs, func(x string) bool { return within(x, d) }) // it's inside the new one
			l.dirs = append(l.dirs, d)
		}
	}
	l.keep()
}

func (l *Library) removeFolder(d string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.dirs = slices.DeleteFunc(l.dirs, func(x string) bool { return x == d })
	l.keep()
}

func within(p, dir string) bool {
	if onWindows {
		p, dir = strings.ToLower(p), strings.ToLower(dir)
	}
	return p == dir || strings.HasPrefix(p, strings.TrimSuffix(dir, string(filepath.Separator))+string(filepath.Separator))
}

// keep saves the library; l.mu is held.
func (l *Library) keep() error {
	f := libraryFile{Reader: readerVersion, Folders: l.dirs, Books: l.books}
	for _, t := range l.tracks {
		f.Tracks = append(f.Tracks, stored{*t, t.Path, t.Mod, t.Size})
	}
	l.cached = nil
	return save(l.dir, "library", f)
}

func trackID(p string) string {
	if onWindows {
		p = strings.ToLower(p)
	}
	h := sha256.Sum256([]byte(p))
	return hex.EncodeToString(h[:8])
}

func (l *Library) get(id string) (Track, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if t := l.tracks[id]; t != nil {
		return *t, true
	}
	return Track{}, false
}

// page is the library as it's sent, with a mark that changes when it does.
func (l *Library) page() ([]byte, string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.cached == nil {
		all := make([]*Track, 0, len(l.tracks))
		for _, t := range l.tracks {
			all = append(all, t)
		}
		slices.SortFunc(all, func(a, b *Track) int { return strings.Compare(a.Path, b.Path) })
		l.cached, _ = json.Marshal(map[string]any{"tracks": all, "folders": len(l.dirs), "scanning": l.busy})
		h := sha256.Sum256(l.cached)
		l.etag = `"` + hex.EncodeToString(h[:8]) + `"`
	}
	return l.cached, l.etag
}

func whyNot(err error) string {
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return "This folder isn't there. Is its drive connected, and is the name spelled exactly like this?"
	case errors.Is(err, fs.ErrPermission):
		return "Europa isn't allowed to read this folder."
	}
	return "This folder can't be read."
}

func folderNote(songs, shut int, others map[string]int) string {
	s := fmt.Sprintf("%d songs.", songs)
	if songs == 1 {
		s = "1 song."
	} else if songs == 0 {
		s = "No songs found."
		if len(others) > 0 {
			kinds := slices.SortedFunc(maps.Keys(others), func(a, b string) int { return cmp.Or(others[b]-others[a], strings.Compare(a, b)) })
			for i, k := range kinds[:min(3, len(kinds))] {
				kinds[i] = fmt.Sprintf("%d %s", others[k], cmp.Or(k, "without a kind"))
			}
			s += " Other files: " + strings.Join(kinds[:min(3, len(kinds))], ", ") + "."
		} else if shut == 0 {
			s += " It's empty."
		}
	}
	if shut > 0 {
		s += fmt.Sprintf(" Folders inside that Europa isn't allowed to read: %d.", shut)
	}
	return s
}

func (l *Library) watch() {
	for {
		l.scan()
		time.Sleep(time.Hour)
	}
}

var scanTick, partEvery = time.Second, 3 * time.Second // how often a scan tells how far it is, and shows its first songs

// scan looks through the folders. Files that haven't changed aren't read again. When a folder can't be
// reached (a drive that's unplugged), its songs stay in the library.
func (l *Library) scan() {
	l.scanMu.Lock()
	defer l.scanMu.Unlock()
	l.mu.Lock()
	dirs := slices.Clone(l.dirs)
	old := make(map[string]*Track, len(l.tracks))
	for k, t := range l.tracks {
		old[k] = t
	}
	l.busy, l.found, l.cached = true, 0, nil
	l.mu.Unlock()
	l.tell("scan", map[string]any{"busy": true, "found": 0})

	type job struct {
		path string
		info fs.FileInfo
	}
	jobs := make(chan job, 64)
	seen, failed := map[string]bool{}, []string{}
	next := map[string]*Track{}
	var nextMu sync.Mutex
	fresh := 0 // files that had to be read
	var wg sync.WaitGroup
	last := make(chan struct{})
	for n := range min(8, max(2, runtime.NumCPU()/2)) {
		wg.Go(func() {
			for {
				l.giveWay(n, last)
				j, ok := <-jobs
				if !ok {
					return
				}
				id := trackID(j.path)
				t, read := old[id], false
				if t == nil || t.Mod != j.info.ModTime().Unix() || t.Size != j.info.Size() || t.Loose {
					was := t
					read = true
					t = readTrack(j.path, j.info)
					l.mu.Lock()
					l.edits[id].onto(t)
					l.mu.Unlock()
					if t.Added = time.Now().Unix(); was != nil && was.Added != 0 {
						t.Added = was.Added
					}
				}
				nextMu.Lock()
				next[id] = t
				if read {
					fresh++
				}
				nextMu.Unlock()
			}
		})
	}
	// A large collection on a slow drive takes a while the first time. What's there already is shown and saved
	// along the way, so that it can be played, and isn't read again when Europa is closed in the middle.
	scanned, told := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(told)
		shown, wait, last := 0, partEvery, time.Now()
		for {
			select {
			case <-scanned:
				return
			case <-time.After(scanTick):
			}
			nextMu.Lock()
			n, f := len(next), fresh
			var part map[string]*Track
			if f > shown && time.Since(last) >= wait {
				part = maps.Clone(next)
			}
			nextMu.Unlock()
			if part != nil {
				l.mu.Lock()
				for id, t := range l.tracks {
					if part[id] == nil {
						part[id] = t
					}
				}
				l.tracks = part
				l.sortBooks()
				l.keep() // if it can't be saved, the end of the scan says so
				l.mu.Unlock()
				shown, last, wait = f, time.Now(), min(wait*2, 16*partEvery)
			}
			l.tell("scan", map[string]any{"busy": true, "found": n, "more": part != nil})
		}
	}()
	roots, been := []string{}, map[string]bool{}
	for _, d := range dirs {
		if r, err := filepath.EvalSymlinks(d); err == nil {
			roots = append(roots, r)
		}
	}
	notes := map[string]string{}
	for _, d := range dirs {
		songs, shut, others := 0, 0, map[string]int{}
		var walk func(string)
		walk = func(in string) {
			all, err := os.ReadDir(in)
			if err != nil {
				failed = append(failed, in)
				if shut++; in == d {
					notes[d] = whyNot(err)
				}
			}
			for _, e := range all {
				n, p := e.Name(), filepath.Join(in, e.Name())
				folder := e.IsDir()
				if e.Type()&fs.ModeSymlink != 0 { // a link to a folder is followed, once, unless its songs are found anyway
					if i, err := os.Stat(p); err == nil && i.IsDir() {
						real, err := filepath.EvalSymlinks(p)
						if err != nil || been[real] || slices.ContainsFunc(roots, func(r string) bool { return within(real, r) || within(r, real) }) {
							continue
						}
						been[real], folder = true, true
					}
				}
				if folder {
					if !strings.HasPrefix(n, ".") && !strings.HasPrefix(n, "$") && n != "System Volume Information" {
						walk(p)
					}
					continue
				}
				ext := strings.ToLower(filepath.Ext(p))
				if _, ok := mimes[ext]; !ok {
					others[ext]++
					continue
				}
				if strings.HasPrefix(n, "._") || strings.HasPrefix(n, ".europa-") || seen[p] {
					continue
				}
				i, err := os.Stat(p)
				if err != nil || !i.Mode().IsRegular() {
					continue
				}
				seen[p] = true
				songs++
				jobs <- job{p, i}
			}
		}
		walk(d)
		if notes[d] == "" {
			notes[d] = folderNote(songs, shut, others)
		}
	}
	close(jobs)
	close(last)
	wg.Wait()
	close(scanned)
	<-told

	l.mu.Lock()
	for id, t := range l.tracks {
		if next[id] == nil && (t.Loose || slices.ContainsFunc(failed, func(d string) bool { return within(t.Path, d) }) && slices.ContainsFunc(l.dirs, func(d string) bool { return within(t.Path, d) })) {
			next[id] = t
		}
	}
	l.tracks, l.busy, l.notes = next, false, notes
	l.sortBooks()
	err := l.keep()
	n := len(next)
	l.mu.Unlock()
	msg := map[string]any{"busy": false, "found": n}
	if err != nil {
		msg["error"] = "The library couldn't be saved. " + err.Error()
	}
	l.tell("scan", msg)
}

var bookGenre = regexp.MustCompile(`(?i)audio ?book|h[oö]rbuch|livre audio|audiolibro`)
var bookFolder = regexp.MustCompile(`(?i)(^|[\\\\/])(audio ?books?|h[oö]rb[uü]cher|books on tape)[\\\\/]`)

// sortBooks finds the audiobooks: by their kind of file, what's written in them, or their folder. l.mu is held.
func (l *Library) sortBooks() {
	for id, t := range l.tracks {
		b := strings.EqualFold(filepath.Ext(t.Path), ".m4b") || bookGenre.MatchString(t.Genre) || bookFolder.MatchString(t.Path) || slices.ContainsFunc(l.books, func(d string) bool { return within(t.Path, d) })
		if b != t.Book {
			c := *t
			c.Book = b
			l.tracks[id] = &c
		}
	}
	l.cached = nil
}

func (l *Library) markBooks(ids []string, folder string, on bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	dirs := []string{}
	if folder != "" {
		dirs = append(dirs, filepath.Clean(folder))
	}
	for _, id := range ids {
		if t := l.tracks[id]; t != nil {
			dirs = append(dirs, filepath.Dir(t.Path))
		}
	}
	for _, d := range dirs {
		l.books = slices.DeleteFunc(l.books, func(x string) bool { return within(x, d) || !on && within(d, x) })
		if on {
			l.books = append(l.books, d)
		}
	}
	l.sortBooks()
	l.keep()
}

// loose takes in a file that was opened from a folder.
func (l *Library) loose(p string) (string, bool) {
	i, err := os.Stat(p)
	if _, ok := mimes[strings.ToLower(filepath.Ext(p))]; !ok || err != nil || i.IsDir() {
		return "", false
	}
	id := trackID(p)
	l.mu.Lock()
	have := l.tracks[id] != nil
	l.mu.Unlock()
	if !have {
		t := readTrack(p, i)
		t.Loose = true
		l.mu.Lock()
		l.tracks[id] = t
		l.keep()
		l.mu.Unlock()
	}
	return id, true
}

var numbered = regexp.MustCompile(`^(?:(\d)-)?(\d{1,3})(?:\s*[-._)]\s*|\s+)(\S.*)$`)

var videoCode = regexp.MustCompile(`\s*\[[A-Za-z0-9_-]{11}\]$`) // which video downloaders put at the end
var plainSigns = strings.NewReplacer("\uff1a", ":", "\uff5c", "|", "\uff1f", "?", "\uff02", "\"", "\uff0a", "*", "\u29f8", "/", "_", " ")

// fromName makes what it can of a file's name when nothing is written inside: "01 Artist - Title [code]".
func fromName(base string) (artist, title string, no int) {
	title = strings.TrimSpace(plainSigns.Replace(videoCode.ReplaceAllString(base, "")))
	if m := numbered.FindStringSubmatch(title); m != nil {
		title = m[3]
		no, _ = strconv.Atoi(m[2])
	}
	// brackets before the dash mean that it's a title already: "Canon in D (Pachelbel) - Cello & Piano"
	if a, b, ok := strings.Cut(title, " - "); ok && strings.TrimSpace(a) != "" && strings.TrimSpace(b) != "" && !strings.ContainsAny(a, "([|:") {
		artist, title = strings.TrimSpace(a), strings.TrimSpace(b)
	}
	if title == "" {
		title = base
	}
	return
}

func readTrack(p string, i fs.FileInfo) (t *Track) {
	ext := strings.ToLower(filepath.Ext(p))
	t = &Track{ID: trackID(p), Path: p, Mod: i.ModTime().Unix(), Size: i.Size(), Kind: strings.TrimPrefix(ext, ".")}
	base := strings.TrimSuffix(filepath.Base(p), filepath.Ext(p))
	defer func() {
		recover() // a damaged file mustn't stop the rest; what's known of it so far is kept
		if t.Title == "" {
			artist, title, no := fromName(base)
			if t.Title = title; t.Artist == "" {
				t.Artist = artist
			}
			if t.No == 0 {
				t.No = no
			}
		}
		if t.Album == "" {
			t.Album = filepath.Base(filepath.Dir(p))
		}
		if !t.Cover {
			t.Cover = folderCover(p) != ""
		}
		if t.Length > 0 && t.Kbps == 0 {
			t.Kbps = int(float64(t.Size) * 8 / t.Length / 1000)
		}
	}()
	f, err := os.Open(p)
	if err != nil {
		return t
	}
	defer f.Close()
	t.Length, t.Rate = measure(f, t.Size, ext)
	m, n := readTag(f, t.Size, ext)
	clean := func(s string) string {
		return strings.TrimSpace(strings.ToValidUTF8(strings.ReplaceAll(s, "\x00", " / "), ""))
	}
	if m == nil {
		num := func(s string) int {
			v, _ := strconv.Atoi(strings.TrimSpace(strings.SplitN(strings.SplitN(s, "/", 2)[0], "-", 2)[0]))
			return v
		}
		t.Title, t.Artist, t.Album, t.AlbumArtist, t.Genre = clean(n.title), clean(n.artist), clean(n.album), clean(n.albumArtist), clean(n.genre)
		t.Year, t.No, t.DiscNo = num(n.year), num(n.no), num(n.disc)
		return t
	}
	t.Title, t.Artist, t.Album, t.AlbumArtist, t.Genre = clean(m.Title()), clean(m.Artist()), clean(m.Album()), clean(m.AlbumArtist()), clean(m.Genre())
	t.Year = m.Year()
	t.No, _ = m.Track()
	t.DiscNo, _ = m.Disc()
	t.Cover = m.Picture() != nil && len(m.Picture().Data) > 0
	return t
}

var coverNames = []string{"cover", "folder", "front", "album", "albumart"}

func folderCover(p string) string {
	files, _ := os.ReadDir(filepath.Dir(p))
	for _, want := range coverNames {
		for _, f := range files {
			n := strings.ToLower(f.Name())
			e := filepath.Ext(n)
			if strings.TrimSuffix(n, e) == want && (e == ".jpg" || e == ".jpeg" || e == ".png" || e == ".webp") {
				return filepath.Join(filepath.Dir(p), f.Name())
			}
		}
	}
	return ""
}

// cover gives a song's picture, or a small copy for lists.
func (l *Library) cover(id string, small bool) ([]byte, string) {
	t, ok := l.get(id)
	if !ok || !t.Cover {
		return nil, ""
	}
	kept := filepath.Join(l.dir, "covers", fmt.Sprintf("%s-%x.jpg", id, t.Mod))
	if small {
		if b, err := os.ReadFile(kept); err == nil {
			return b, "image/jpeg"
		}
	}
	var b []byte
	func() {
		defer func() { recover() }()
		if f, err := os.Open(t.Path); err == nil {
			defer f.Close()
			if m, _ := readTag(f, t.Size, strings.ToLower(filepath.Ext(t.Path))); m != nil && m.Picture() != nil {
				b = m.Picture().Data
			}
		}
	}()
	if len(b) == 0 {
		if b, _ = os.ReadFile(folderCover(t.Path)); len(b) == 0 {
			return nil, ""
		}
	}
	c, kind, err := image.DecodeConfig(bytes.NewReader(b))
	if err != nil || c.Width*c.Height > 60e6 {
		return nil, ""
	}
	if !small {
		return b, "image/" + kind
	}
	m, _, err := image.Decode(bytes.NewReader(b))
	if err != nil {
		return nil, ""
	}
	const side = 256
	w, h := m.Bounds().Dx(), m.Bounds().Dy()
	k := min(1, float64(side)/float64(min(w, h)))
	d := image.NewRGBA(image.Rect(0, 0, max(1, int(float64(w)*k)), max(1, int(float64(h)*k))))
	draw.CatmullRom.Scale(d, d.Bounds(), m, m.Bounds(), draw.Src, nil)
	var out bytes.Buffer
	if jpeg.Encode(&out, d, &jpeg.Options{Quality: 85}) != nil {
		return nil, ""
	}
	os.MkdirAll(filepath.Dir(kept), 0o700)
	swapIn(kept, out.Bytes())
	return out.Bytes(), "image/jpeg"
}

const keepConverted = 4 << 30

// playable gives a file every player can play: the song itself, or a FLAC copy of it, made once.
func (l *Library) playable(t Track) (string, error) {
	if mimes[strings.ToLower(filepath.Ext(t.Path))] != "" && !isALAC(t.Path) {
		return t.Path, nil
	}
	dir := filepath.Join(l.dir, "converted")
	p := filepath.Join(dir, fmt.Sprintf("%s-%x.flac", t.ID, t.Mod))
	l.convMu.Lock()
	defer l.convMu.Unlock()
	if _, err := os.Stat(p); err == nil {
		os.Chtimes(p, time.Now(), time.Now())
		return p, nil
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	src, err := openAudio(t.Path)
	if err != nil {
		return "", err
	}
	defer src.Close()
	tmp := p + ".new"
	f, err := os.Create(tmp)
	if err != nil {
		return "", err
	}
	err = writeFLAC(f, src, nil, nil, nil)
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		os.Remove(tmp)
		return "", errors.New("This song couldn't be read. " + err.Error())
	}
	// make room: the ones that weren't played for longest go first
	files, _ := filepath.Glob(filepath.Join(dir, "*.flac"))
	type old struct {
		p    string
		at   time.Time
		size int64
	}
	var all []old
	var sum int64
	for _, x := range files {
		if i, err := os.Stat(x); err == nil {
			all = append(all, old{x, i.ModTime(), i.Size()})
			sum += i.Size()
		}
	}
	slices.SortFunc(all, func(a, b old) int { return a.at.Compare(b.at) })
	for _, x := range all {
		if sum < keepConverted {
			break
		}
		if os.Remove(x.p) == nil {
			sum -= x.size
		}
	}
	return p, os.Rename(tmp, p)
}

// ---- playlists as files

func (l *Library) m3u(p Playlist) string {
	var b strings.Builder
	b.WriteString("#EXTM3U\n#PLAYLIST:" + p.Name + "\n")
	for _, id := range p.Tracks {
		if t, ok := l.get(id); ok {
			n := t.Title
			if t.Artist != "" {
				n = t.Artist + " - " + n
			}
			fmt.Fprintf(&b, "#EXTINF:%d,%s\n%s\n", int(t.Length+.5), n, t.Path)
		}
	}
	return b.String()
}

// fromM3U finds a playlist file's songs: by their whole place, or else by the end of it, since the file
// may come from another computer.
func (l *Library) fromM3U(s string) (ids []string, missing int) {
	key := func(p string) string { return strings.ToLower(strings.ReplaceAll(p, `\`, "/")) }
	byEnd := map[string]string{}
	l.mu.Lock()
	for id, t := range l.tracks {
		parts := strings.Split(key(t.Path), "/")
		for n := 1; n <= 3 && n <= len(parts); n++ {
			byEnd[strings.Join(parts[len(parts)-n:], "/")] = id
		}
	}
	l.mu.Unlock()
	for _, line := range strings.Split(strings.TrimPrefix(s, "\ufeff"), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts := strings.Split(key(strings.TrimPrefix(line, "file:///")), "/")
		id := ""
		for n := min(3, len(parts)); n > 0 && id == ""; n-- {
			id = byEnd[strings.Join(parts[len(parts)-n:], "/")]
		}
		if id == "" {
			missing++
			continue
		}
		ids = append(ids, id)
	}
	return
}
