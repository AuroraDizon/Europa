package main

// Music videos on YouTube: their links, small pictures and playlists are kept here. The videos themselves
// stay on YouTube and are watched in its own player.

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

type video struct {
	ID    string  `json:"id"`
	Title string  `json:"t"`
	By    string  `json:"by,omitempty"`
	Added int64   `json:"at"`
	Seen  int64   `json:"seen,omitempty"` // when it was last watched
	Pos   float64 `json:"pos,omitempty"`  // where it was left
	Len   float64 `json:"len,omitempty"`
}

type videoFile struct {
	Videos []video    `json:"videos"`
	Lists  []Playlist `json:"lists"` // of video IDs
}

type Videos struct {
	app *App
	mu  sync.Mutex
	videoFile
}

func openVideos(a *App) *Videos { return &Videos{app: a, videoFile: load[videoFile](a.dir, "videos")} }

var (
	oembed   = "https://www.youtube.com/oembed"
	pictures = "https://i.ytimg.com/vi/"
	videoID  = regexp.MustCompile(`^[A-Za-z0-9_-]{11}$`)
)

// videoOf takes the video's ID out of any of YouTube's kinds of links.
func videoOf(s string) (string, error) {
	s = strings.TrimSpace(s)
	if !strings.Contains(s, "://") {
		s = "https://" + s
	}
	bad := errors.New("That isn't a link to a YouTube video. Copy it from the address bar, or with YouTube's Share button.")
	u, err := url.Parse(s)
	if err != nil {
		return "", bad
	}
	id := ""
	switch strings.TrimPrefix(strings.TrimPrefix(strings.ToLower(u.Hostname()), "www."), "m.") {
	case "youtu.be":
		id = strings.Trim(u.Path, "/")
	case "youtube.com", "music.youtube.com", "youtube-nocookie.com":
		id = u.Query().Get("v")
		for _, p := range []string{"/shorts/", "/live/", "/embed/"} {
			if x, ok := strings.CutPrefix(u.Path, p); ok {
				id = strings.Trim(x, "/")
			}
		}
		if id == "" && u.Query().Get("list") != "" {
			return "", errors.New("That's a whole YouTube playlist. Use “Import a playlist” for it.")
		}
	}
	if !videoID.MatchString(id) {
		return "", bad
	}
	return id, nil
}

// keep saves; v.mu is held.
func (v *Videos) keep() error {
	if err := saveKept(v.app.dir, "videos", v.videoFile); err != nil {
		return errors.New("The videos couldn't be saved. " + err.Error())
	}
	go v.app.tell("videos", nil)
	return nil
}

func (v *Videos) at(id string) int {
	return slices.IndexFunc(v.Videos, func(x video) bool { return x.ID == id })
}

type titled struct {
	Title string
	By    string `json:"author_name"`
}

var errGone = errors.New("YouTube doesn't have that, or it's private.")

// titleOf asks YouTube what a video or playlist is called.
func titleOf(what string) (d titled, err error) {
	r, err := ask(oembed + "?format=json&url=" + url.QueryEscape("https://www.youtube.com/"+what))
	if err != nil {
		return d, errors.New("YouTube couldn't be reached. Is there an internet connection?")
	}
	defer r.Body.Close()
	switch {
	case r.StatusCode == 401 || r.StatusCode == 403: // it's there, but may only be watched on YouTube
		d.Title = "Only on YouTube (" + what[strings.IndexByte(what, '=')+1:] + ")"
	case r.StatusCode == 400 || r.StatusCode == 404:
		return d, errGone
	case r.StatusCode != 200 || json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&d) != nil || d.Title == "":
		return d, errors.New("YouTube didn't answer properly. Try again in a moment.")
	}
	d.By = strings.TrimSuffix(d.By, " - Topic")
	return d, nil
}

type imported struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Added   int    `json:"added"`
	Missing int    `json:"missing"`
}

var playlistID = regexp.MustCompile(`^[A-Za-z0-9_-]{10,80}$`)

// take makes a playlist of a YouTube one, whose videos the page has found. When it was taken before, only
// what's new is added.
func (v *Videos) take(from string, ids []string) (out imported, err error) {
	if !playlistID.MatchString(from) || len(ids) == 0 || len(ids) > 1000 || slices.ContainsFunc(ids, func(x string) bool { return !videoID.MatchString(x) }) {
		return out, errors.New("That isn't a YouTube playlist.")
	}
	name, err := titleOf("playlist?list=" + from)
	if err != nil {
		if err != errGone {
			return out, err
		}
		name.Title = "YouTube playlist"
	}
	found := make([]titled, len(ids))
	var wg sync.WaitGroup
	line := make(chan int)
	for range 6 {
		wg.Go(func() {
			for i := range line {
				v.mu.Lock()
				known := v.at(ids[i]) >= 0
				v.mu.Unlock()
				if known {
					found[i].Title = "-"
				} else if found[i], _ = titleOf("watch?v=" + ids[i]); found[i].Title == "" {
					time.Sleep(400 * time.Millisecond)
					found[i], _ = titleOf("watch?v=" + ids[i])
				}
			}
		})
	}
	for i := range ids {
		line <- i
	}
	close(line)
	wg.Wait()
	v.mu.Lock()
	defer v.mu.Unlock()
	k := slices.IndexFunc(v.Lists, func(l Playlist) bool { return l.From == from })
	if k < 0 {
		k = len(v.Lists)
		v.Lists = append(v.Lists, Playlist{ID: newID(8), Name: name.Title, Tracks: []string{}, From: from})
	}
	l := v.Lists[k]
	l.Tracks = slices.Clone(l.Tracks)
	for i, id := range ids {
		if v.at(id) < 0 {
			if found[i].Title == "" || found[i].Title == "-" {
				out.Missing++
				continue
			}
			v.Videos = append(v.Videos, video{ID: id, Title: found[i].Title, By: found[i].By, Added: time.Now().Unix()})
		}
		if !slices.Contains(l.Tracks, id) {
			l.Tracks = append(l.Tracks, id)
			out.Added++
		}
	}
	if len(l.Tracks) == 0 {
		v.Lists = slices.Delete(v.Lists, k, k+1)
		return out, errors.New("YouTube couldn't be reached. Try again in a moment.")
	}
	v.Lists[k] = l
	out.ID, out.Name = l.ID, l.Name
	return out, v.keep()
}

func (v *Videos) add(link, list string) (video, error) {
	id, err := videoOf(link)
	if err != nil {
		return video{}, err
	}
	v.mu.Lock()
	i := v.at(id)
	v.mu.Unlock()
	x := video{ID: id, Added: time.Now().Unix()}
	if i < 0 {
		d, err := titleOf("watch?v=" + id)
		if err != nil {
			return x, err
		}
		x.Title, x.By = d.Title, d.By
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if i = v.at(id); i < 0 {
		v.Videos = append(v.Videos, x)
	} else {
		x = v.Videos[i]
	}
	if k := slices.IndexFunc(v.Lists, func(l Playlist) bool { return l.ID == list }); list != "" && k >= 0 && !slices.Contains(v.Lists[k].Tracks, id) {
		v.Lists[k].Tracks = append(slices.Clone(v.Lists[k].Tracks), id)
	}
	return x, v.keep()
}

// picture gives a video's small picture. It's fetched once and then kept.
func (v *Videos) picture(id string) []byte {
	if !videoID.MatchString(id) {
		return nil
	}
	v.mu.Lock()
	known := v.at(id) >= 0 // others are only on a friend's profile, and aren't kept
	v.mu.Unlock()
	p := filepath.Join(v.app.dir, "thumbs", id+".jpg")
	if b, err := os.ReadFile(p); err == nil {
		return b
	}
	r, err := ask(pictures + id + "/mqdefault.jpg")
	if err != nil {
		return nil
	}
	defer r.Body.Close()
	b, err := io.ReadAll(io.LimitReader(r.Body, 2<<20))
	if err != nil || r.StatusCode != 200 || !strings.HasPrefix(string(b), "\xFF\xD8") {
		return nil
	}
	if known && os.MkdirAll(filepath.Dir(p), 0o700) == nil {
		swapIn(p, b)
	}
	return b
}

func (v *Videos) api(w http.ResponseWriter, r *http.Request, what string, window bool) bool {
	q := r.URL.Query()
	switch r.Method + " " + what {
	case "GET videos":
		v.mu.Lock()
		f := videoFile{append([]video{}, v.Videos...), append([]Playlist{}, v.Lists...)}
		v.mu.Unlock()
		reply(w, 200, f)
	case "GET thumb":
		b := v.picture(q.Get("id"))
		if b == nil {
			w.WriteHeader(404)
			return true
		}
		w.Header().Set("Content-Type", "image/jpeg")
		w.Header().Set("Cache-Control", "private, max-age=604800")
		w.Write(b)
	case "POST videos/add":
		var ask struct{ URL, List string }
		if err := read(r, &ask); err != nil {
			done(w, err)
			return true
		}
		x, err := v.add(ask.URL, ask.List)
		if err != nil {
			done(w, err)
			return true
		}
		reply(w, 200, x)
	case "POST videos/import":
		var ask struct {
			List string
			IDs  []string
		}
		if err := read(r, &ask); err != nil {
			done(w, err)
			return true
		}
		x, err := v.take(ask.List, ask.IDs)
		if err != nil {
			done(w, err)
			return true
		}
		reply(w, 200, x)
	case "POST videos/seen":
		var ask struct {
			ID       string
			Pos, Len float64
		}
		if err := read(r, &ask); err != nil {
			done(w, err)
			return true
		}
		v.mu.Lock()
		defer v.mu.Unlock()
		i := v.at(ask.ID)
		if i < 0 {
			fail(w, 404, "That video isn't in the list any more.")
			return true
		}
		x := &v.Videos[i]
		x.Seen, x.Pos = time.Now().Unix(), max(0, ask.Pos)
		if ask.Len > 0 {
			x.Len = ask.Len
		}
		done(w, v.keep())
	case "POST videos/remove":
		id := q.Get("id")
		v.mu.Lock()
		defer v.mu.Unlock()
		v.Videos = slices.DeleteFunc(slices.Clone(v.Videos), func(x video) bool { return x.ID == id })
		for i, l := range v.Lists {
			v.Lists[i].Tracks = slices.DeleteFunc(slices.Clone(l.Tracks), func(x string) bool { return x == id })
		}
		if videoID.MatchString(id) {
			os.Remove(filepath.Join(v.app.dir, "thumbs", id+".jpg"))
		}
		done(w, v.keep())
	case "POST videos/list": // makes one, or changes one
		var p Playlist
		if err := read(r, &p); err != nil {
			done(w, err)
			return true
		}
		if p.Name = strings.TrimSpace(p.Name); p.Name == "" || len(p.Name) > 400 {
			fail(w, 400, "A playlist needs a name.")
			return true
		}
		v.mu.Lock()
		defer v.mu.Unlock()
		p.Tracks = slices.DeleteFunc(append([]string{}, p.Tracks...), func(x string) bool { return v.at(x) < 0 })
		if i := slices.IndexFunc(v.Lists, func(l Playlist) bool { return l.ID == p.ID }); p.ID != "" && i >= 0 {
			v.Lists[i] = p
		} else {
			p.ID = newID(8)
			v.Lists = append(v.Lists, p)
		}
		if err := v.keep(); err != nil {
			done(w, err)
			return true
		}
		reply(w, 200, p)
	case "POST videos/order":
		var ids []string
		if err := read(r, &ids); err != nil {
			done(w, err)
			return true
		}
		v.mu.Lock()
		defer v.mu.Unlock()
		v.Lists = inOrder(v.Lists, ids)
		done(w, v.keep())
	case "POST videos/unlist":
		v.mu.Lock()
		defer v.mu.Unlock()
		v.Lists = slices.DeleteFunc(slices.Clone(v.Lists), func(l Playlist) bool { return l.ID == q.Get("id") })
		done(w, v.keep())
	case "POST videos/open": // on YouTube itself, in Brave when it's there
		if !window {
			return false
		}
		u := "https://www.youtube.com/"
		if id := q.Get("id"); videoID.MatchString(id) {
			u += "watch?v=" + id
		}
		openInBrave(u)
		done(w, nil)
	default:
		return false
	}
	return true
}

// ---- which browser Europa's window is drawn by

// windowBrowser is the one chosen in the settings; "" means Brave when it's there, since it keeps
// advertisements out of the videos.
func (a *App) windowBrowser() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	var v struct {
		Browser string `json:"browser"`
	}
	json.Unmarshal(a.prefs, &v)
	return v.Browser
}

// browserOrder puts the chosen browser first and drops the ones that aren't here.
func browserOrder(pref string) (out []browser) {
	all := browsers()
	for _, first := range []bool{true, false} {
		for _, b := range all {
			if (b.ID == pref) == first {
				out = append(out, b)
			}
		}
	}
	return
}

type browser struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	path string
}

// profileOf keeps every browser's own folder for the window: two of them must never share one.
func profileOf(profile string, b browser) string {
	if b.ID == "edge" || b.ID == "" {
		return profile
	}
	return profile + "-" + b.ID
}
