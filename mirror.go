package main

// A phone that's connected to a server should still show the friends of whoever owns both. Their list lives
// with the Europa they sit at (farfriends.go), so that one leaves a copy with the server, to look at only.

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

type mirror struct {
	At    time.Time                  `json:"at"`
	List  *friendList                `json:"list"`
	Pages map[string]json.RawMessage `json:"pages"`
}

type friendRow struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Online bool   `json:"online"`
	Rev    string `json:"rev"`
	Now    *nowOn `json:"now"`
	Seen   int64  `json:"seen"`
	Note   string `json:"note,omitempty"` // why the profile can't be shown
}

type friendList struct {
	ID      string      `json:"id"`
	Me      page        `json:"me"`
	Account string      `json:"account"`
	Friends []friendRow `json:"friends"`
	Shared  []string    `json:"shared"`
	Sharing bool        `json:"sharing"`
	Copy    bool        `json:"copy,omitempty"` // only to look at
	Away    bool        `json:"away,omitempty"` // because the home of these friends can't be reached now
}

var mirrorPic = regexp.MustCompile(`^(me|[a-f0-9]{8,64})-(avatar|banner)-[a-f0-9]{4,64}$`)

func (f *Friends) mirrorDir() string { return filepath.Join(f.app.dir, "mirror") }

// copied is the list another Europa left here; friends of this one's own go first.
func (f *Friends) copied() *mirror {
	f.mu.Lock()
	own := len(f.Friends) > 0 || f.Home
	f.mu.Unlock()
	f.copyMu.Lock()
	defer f.copyMu.Unlock()
	if own || f.copy.List == nil {
		return nil
	}
	m := f.copy
	if time.Since(m.At) > 90*time.Second { // that Europa is closed: nobody knows who's there now
		l := *m.List
		l.Friends = slices.Clone(l.Friends)
		for i := range l.Friends {
			l.Friends[i].Online, l.Friends[i].Now, l.Friends[i].Note = false, nil, notMet
		}
		m.List = &l
	}
	return &m
}

// mirrorAPI answers a phone from the copy, if there is one, and takes a new copy.
func (f *Friends) mirrorAPI(w http.ResponseWriter, r *http.Request, what string) bool {
	q := r.URL.Query()
	switch r.Method + " " + what {
	case "POST friends/mirror":
		var m mirror
		if !fromFar(r) {
			return false
		}
		if err := read(r, &m); err != nil {
			done(w, err)
			return true
		}
		m.At = time.Now()
		want, keep := []string{}, map[string]bool{}
		if m.List != nil {
			for _, k := range picsOf(&m) {
				if keep[k+".jpg"] = true; mirrorPic.MatchString(k) {
					if _, err := os.Stat(filepath.Join(f.mirrorDir(), k+".jpg")); err != nil {
						want = append(want, k)
					}
				}
			}
		}
		old, _ := os.ReadDir(f.mirrorDir())
		for _, x := range old {
			if !keep[x.Name()] {
				os.Remove(filepath.Join(f.mirrorDir(), x.Name()))
			}
		}
		f.copyMu.Lock()
		f.copy = m
		err := save(f.app.dir, "mirror", m)
		f.copyMu.Unlock()
		if err != nil {
			done(w, err)
			return true
		}
		reply(w, 200, map[string]any{"want": want})
		return true
	case "POST friends/mirror/pic":
		if !fromFar(r) {
			return false
		}
		b, err := io.ReadAll(io.LimitReader(r.Body, 2<<20))
		if k := q.Get("k"); err != nil || !mirrorPic.MatchString(k) || !strings.HasPrefix(string(b), "\xFF\xD8") {
			fail(w, 400, "That isn't a picture.")
		} else if err = os.MkdirAll(f.mirrorDir(), 0o700); err != nil {
			done(w, err)
		} else {
			done(w, swapIn(filepath.Join(f.mirrorDir(), k+".jpg"), b))
		}
		return true
	case "GET friends", "GET friends/page", "GET friends/pic":
	default:
		return false
	}
	m := f.copied()
	if m == nil {
		return false
	}
	switch what {
	case "friends":
		l := *m.List
		l.Copy, l.Away = true, f.app.far.home().URL != ""
		reply(w, 200, l)
	case "friends/page":
		p, ok := m.Pages[q.Get("id")]
		if !ok {
			fail(w, 404, "This profile can't be reached right now.")
			return true
		}
		reply(w, 200, p)
	case "friends/pic":
		k := q.Get("id") + "-" + q.Get("what") + "-" + q.Get("v")
		b, err := []byte(nil), os.ErrNotExist
		if mirrorPic.MatchString(k) {
			b, err = os.ReadFile(filepath.Join(f.mirrorDir(), k+".jpg"))
		}
		if err != nil {
			w.WriteHeader(404)
			return true
		}
		w.Header().Set("Content-Type", "image/jpeg")
		w.Header().Set("Cache-Control", "private, max-age=86400")
		w.Write(b)
	}
	return true
}

func picsOf(m *mirror) (out []string) {
	add := func(id, avatar, banner string) {
		if avatar != "" {
			out = append(out, id+"-avatar-"+avatar)
		}
		if banner != "" {
			out = append(out, id+"-banner-"+banner)
		}
	}
	add("me", m.List.Me.Avatar, m.List.Me.Banner)
	for id, b := range m.Pages {
		var p profile
		json.Unmarshal(b, &p)
		add(id, p.Avatar, p.Banner)
	}
	return
}

// leaveCopy brings the server's copy up to date: when something changes, and now and then to say we're here.
func (f *Friends) leaveCopy(ctx context.Context) {
	for {
		pause := 30 * time.Second
		m := mirror{List: f.list(), Pages: map[string]json.RawMessage{}}
		m.List.Me.Address = ""
		for _, x := range m.List.Friends {
			if b, err := os.ReadFile(filepath.Join(f.app.dir, "friends", x.ID+"-page")); err == nil && json.Valid(b) {
				m.Pages[x.ID] = b
			}
		}
		var got struct{ Want []string }
		if err := f.app.far.call("POST", "friends/mirror", m, &got); err != nil {
			pause = 2 * time.Minute // it's away, or it's an older version
		}
		for _, k := range got.Want {
			p := strings.Split(k, "-")
			if !mirrorPic.MatchString(k) || ctx.Err() != nil {
				continue
			}
			file := filepath.Join(f.app.dir, "friends", p[0]+"-"+p[1])
			if p[0] == "me" {
				file = f.picture(p[1])
			}
			if b, err := os.ReadFile(file); err == nil {
				f.app.far.send(ctx, "friends/mirror/pic?k="+k, b)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-f.changed:
			select { // several changes at once are one
			case <-ctx.Done():
				return
			case <-time.After(2 * time.Second):
			}
		case <-time.After(pause):
		}
	}
}
