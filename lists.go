package main

// Playlists and Winamp skins.

import (
	"archive/zip"
	"bytes"
	"errors"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
)

type Playlist struct {
	ID     string   `json:"id"`
	Name   string   `json:"name"`
	Tracks []string `json:"tracks"`
	From   string   `json:"from,omitempty"` // the YouTube playlist it was made from
}

type Playlists struct {
	mu   sync.Mutex
	dir  string
	list []Playlist
}

func openPlaylists(dir string) *Playlists {
	return &Playlists{dir: dir, list: load[[]Playlist](dir, "playlists")}
}

func (p *Playlists) all() []Playlist {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]Playlist{}, p.list...)
}

func (p *Playlists) get(id string) (Playlist, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	i := slices.IndexFunc(p.list, func(x Playlist) bool { return x.ID == id })
	if i < 0 {
		return Playlist{}, false
	}
	return p.list[i], true
}

func (p *Playlists) save(x Playlist) (Playlist, error) {
	if x.Name = strings.TrimSpace(x.Name); x.Name == "" {
		return x, errors.New("A playlist needs a name.")
	}
	if r := []rune(x.Name); len(r) > 200 {
		x.Name = string(r[:200])
	}
	if x.Tracks == nil {
		x.Tracks = []string{}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	next := slices.Clone(p.list)
	if i := slices.IndexFunc(next, func(y Playlist) bool { return y.ID == x.ID }); x.ID != "" && i >= 0 {
		next[i] = x
	} else {
		x.ID = newID(8)
		next = append(next, x)
	}
	if err := saveKept(p.dir, "playlists", next); err != nil {
		return x, errors.New("The playlist couldn't be saved. " + err.Error())
	}
	p.list = next
	return x, nil
}

func (p *Playlists) delete(id string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.list = slices.DeleteFunc(slices.Clone(p.list), func(x Playlist) bool { return x.ID == id })
	saveKept(p.dir, "playlists", p.list)
}

var badInNames = regexp.MustCompile(`[<>:"/\\|?*\x00-\x1f]+`)
var reserved = regexp.MustCompile(`(?i)^(con|prn|aux|nul|com\d|lpt\d)(\..*)?$`)

// fileName makes a name that Windows, Linux and Android all accept for a file or folder.
func fileName(s string) string {
	s = strings.Join(strings.Fields(badInNames.ReplaceAllString(s, "_")), " ")
	if r := []rune(s); len(r) > 100 {
		s = string(r[:100])
	}
	s = strings.Trim(s, " .")
	if s == "" || reserved.MatchString(s) {
		s = "_" + s
	}
	return s
}

func urlName(s string) string { return strings.ReplaceAll(url.QueryEscape(s), "+", "%20") }

func skins(dir string) []string {
	out := []string{}
	files, _ := filepath.Glob(filepath.Join(dir, "skins", "*.wsz"))
	for _, f := range files {
		out = append(out, strings.TrimSuffix(filepath.Base(f), ".wsz"))
	}
	return out
}

func addSkin(dir, name string, from io.Reader) error {
	b, err := io.ReadAll(io.LimitReader(from, 32<<20))
	if err != nil {
		return err
	}
	z, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return errors.New("That isn't a Winamp skin. Classic skins are .wsz files.")
	}
	if !slices.ContainsFunc(z.File, func(f *zip.File) bool {
		n := strings.ToLower(f.Name)
		return n == "main.bmp" || strings.HasSuffix(n, "/main.bmp")
	}) {
		return errors.New("That skin is for newer Winamp versions, or isn't a skin. Europa uses the classic kind (.wsz).")
	}
	if err := os.MkdirAll(filepath.Join(dir, "skins"), 0o700); err != nil {
		return err
	}
	return swapIn(filepath.Join(dir, "skins", fileName(name)+".wsz"), b)
}

// inOrder puts the lists in the order of these IDs; ones that aren't named stay behind them.
func inOrder(l []Playlist, ids []string) []Playlist {
	l = slices.Clone(l)
	at := func(x Playlist) int {
		if i := slices.Index(ids, x.ID); i >= 0 {
			return i
		}
		return len(ids)
	}
	slices.SortStableFunc(l, func(a, b Playlist) int { return at(a) - at(b) })
	return l
}

func (p *Playlists) order(ids []string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.list = inOrder(p.list, ids)
	return saveKept(p.dir, "playlists", p.list)
}
