package main

// Friends belong to this computer, also while another Europa's music is shown. What they see of that music,
// and the songs they hear with us, is fetched from there.

import (
	"context"
	"crypto/cipher"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// farList is a shared playlist of another Europa, as it was when we last saw it.
type farList struct {
	sharedList
	From string `json:"from"` // that Europa's address
}

// recent is something played from another Europa; what's played from here is in played.json.
type recent struct {
	Kind string `json:"kind"`
	item
}

func (f *Far) call(method, what string, body, out any) error {
	ctx, stop := context.WithTimeout(context.Background(), time.Minute)
	defer stop()
	res, err := f.ask(ctx, f.now(), method, what, body)
	if err != nil {
		return errFar
	}
	defer res.Body.Close()
	in := json.NewDecoder(io.LimitReader(res.Body, 200<<20))
	if res.StatusCode != 200 {
		var v struct{ Error string }
		if in.Decode(&v); v.Error == "" {
			v.Error = errFar.Error()
		}
		return errors.New(v.Error)
	}
	if out != nil && in.Decode(out) != nil {
		return errFar
	}
	return nil
}

func (f *Far) songs() ([]*Track, error) {
	var v struct{ Tracks []*Track }
	return v.Tracks, f.call("GET", "library", nil, &v)
}

// lookAgain brings the shared playlists of the other Europa up to date.
func (f *Friends) lookAgain() {
	at := f.app.far.now().URL
	if at == "" {
		return
	}
	f.farMu.Lock()
	defer f.farMu.Unlock()
	f.mu.Lock()
	want := map[string]bool{}
	for k := range f.Shared {
		if p := strings.Split(k, ":"); len(p) > 1 {
			want[p[0]+":"+p[1]] = true
		}
	}
	f.mu.Unlock()
	if len(want) == 0 {
		return
	}
	var music []Playlist
	var films videoFile
	var songs []*Track
	err := f.app.far.call("GET", "playlists", nil, &music)
	if err == nil {
		err = f.app.far.call("GET", "videos", nil, &films)
	}
	music = slices.DeleteFunc(music, func(p Playlist) bool { return !want["music:"+p.ID] })
	if err == nil && len(music) > 0 {
		songs, err = f.app.far.songs()
	}
	if err != nil || f.app.far.now().URL != at {
		return // what's known stays
	}
	found := []farList{}
	by := map[string]*Track{}
	for _, t := range songs {
		by[t.ID] = t
	}
	for _, p := range music {
		l := farList{sharedList{ID: p.ID, Kind: "music", Name: p.Name, Items: []item{}}, at}
		for _, id := range p.Tracks {
			if t := by[id]; t != nil {
				l.Items = append(l.Items, item{Title: t.Title, By: t.by(), Len: t.Length})
			}
		}
		found = append(found, l)
	}
	for _, p := range films.Lists {
		if !want["video:"+p.ID] {
			continue
		}
		l := farList{sharedList{ID: p.ID, Kind: "video", Name: p.Name, Items: []item{}}, at}
		for _, id := range p.Tracks {
			if i := slices.IndexFunc(films.Videos, func(x video) bool { return x.ID == id }); i >= 0 {
				l.Items = append(l.Items, item{ID: id, Title: films.Videos[i].Title, By: films.Videos[i].By})
			}
		}
		found = append(found, l)
	}
	f.mu.Lock()
	was, _ := json.Marshal(f.FarLists)
	f.FarLists = append(slices.DeleteFunc(slices.Clone(f.FarLists), func(l farList) bool { return l.From == at || !want[l.Kind+":"+l.ID] }), found...)
	now, _ := json.Marshal(f.FarLists)
	changed := string(was) != string(now)
	if changed {
		f.keep()
	}
	f.mu.Unlock()
	if changed {
		f.wake()
	}
}

// takeFar saves a friend's playlist in the other Europa.
func (f *Friends) takeFar(l sharedList, out takenList) (takenList, error) {
	n := Playlist{Name: clip(l.Name, 200), Tracks: []string{}}
	far := f.app.far
	if l.Kind == "video" {
		var wg sync.WaitGroup
		ok, line := make([]bool, len(l.Items)), make(chan int)
		for range 6 {
			wg.Go(func() {
				for i := range line {
					ok[i] = far.call("POST", "videos/add", map[string]string{"url": "https://www.youtube.com/watch?v=" + l.Items[i].ID}, nil) == nil
				}
			})
		}
		for i, x := range l.Items {
			if videoID.MatchString(x.ID) {
				line <- i
			}
		}
		close(line)
		wg.Wait()
		for i, x := range l.Items {
			if ok[i] {
				n.Tracks = append(n.Tracks, x.ID)
			}
		}
		if out.Have, out.Missing = len(n.Tracks), len(l.Items)-len(n.Tracks); out.Have == 0 {
			return out, errors.New("None of these videos could be added.")
		}
		err := far.call("POST", "videos/list", n, &n)
		out.ID = n.ID
		return out, err
	}
	songs, err := far.songs()
	if err != nil {
		return out, err
	}
	if n.Tracks, out.Missing = matching(songs, l.Items); len(n.Tracks) == 0 {
		return out, errNoneHere
	}
	out.Have = len(n.Tracks)
	err = far.call("POST", "playlists/save", n, &n)
	out.ID = n.ID
	return out, err
}

// farAudio gives a friend in our room a song from the other Europa, sealed like our own.
func (f *Friends) farAudio(w http.ResponseWriter, r *http.Request, key []byte, id string, cover bool) {
	what := "audio?id=" + id
	if cover {
		what = "cover?s=small&id=" + id
	}
	res, err := f.app.far.fetch(r.Context(), what, r.Header.Get("Range"))
	if err != nil {
		w.WriteHeader(502)
		return
	}
	defer res.Body.Close()
	if cover && res.StatusCode == 200 {
		b, _ := io.ReadAll(io.LimitReader(res.Body, 8<<20))
		mod := markOf(string(b))
		stream(key, id+" cover", mod, 0).XORKeyStream(b, b)
		w.Header().Set("X-Europa-Mod", fmt.Sprint(mod))
		w.Write(b)
		return
	}
	size, from := res.Header.Get("Content-Length"), int64(0)
	if s, ok := strings.CutPrefix(res.Header.Get("Content-Range"), "bytes "); ok {
		w.Header().Set("Content-Range", "bytes "+s)
		_, size, _ = strings.Cut(s, "/")
		a, _, _ := strings.Cut(s, "-")
		if from, err = strconv.ParseInt(a, 10, 64); err != nil && res.StatusCode == 206 {
			w.WriteHeader(502)
			return
		}
	}
	if res.StatusCode != 200 && res.StatusCode != 206 {
		w.WriteHeader(res.StatusCode)
		return
	}
	mod := markOf(at(res) + " " + size) // another file never gets the same one
	w.Header().Set("X-Europa-Mod", fmt.Sprint(mod))
	w.Header().Set("X-Europa-Type", res.Header.Get("Content-Type"))
	w.Header().Set("Content-Type", "application/octet-stream")
	if n := res.Header.Get("Content-Length"); n != "" {
		w.Header().Set("Content-Length", n)
	}
	w.WriteHeader(res.StatusCode)
	io.Copy(cipher.StreamWriter{S: stream(key, id, mod, from), W: w}, res.Body)
}

func at(res *http.Response) string { return res.Header.Get("Last-Modified") }

func markOf(s string) int64 {
	var b [8]byte
	h := fingerprint(s)
	for i := range b {
		n, _ := strconv.ParseUint(h[2*i:2*i+2], 16, 8)
		b[i] = byte(n)
	}
	return int64(binary.BigEndian.Uint64(b[:]) >> 1)
}

func (f *Far) fetch(ctx context.Context, what, part string) (*http.Response, error) {
	c := f.now()
	if c.URL == "" {
		return nil, errFar
	}
	r, err := http.NewRequestWithContext(ctx, "GET", c.URL+"/api/"+what, nil)
	if err != nil {
		return nil, err
	}
	r.Header.Set("Authorization", "Bearer "+c.Key)
	if part != "" {
		r.Header.Set("Range", part)
	}
	return f.http.RoundTrip(r)
}
