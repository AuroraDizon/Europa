package main

// Another Europa's music in this window: this program keeps its own window, small player, looks and updates,
// and friends list (farfriends.go), and passes everything else on to the Europa it's connected to. That one knows this computer by a key, like
// a phone's (share.go).

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type connection struct {
	URL  string `json:"url"`
	Key  string `json:"key"`
	Full bool   `json:"full"` // it may also change things there
	Name string `json:"name"`
	Off  bool   `json:"off,omitempty"` // this computer's own music is shown, and the key kept for later
	All  bool   `json:"all,omitempty"` // it's the home of friends, podcasts, radio and videos too (home.go)
}

type Far struct {
	app *App
	mu  sync.Mutex
	connection
	cut  context.CancelFunc // ends the line to the other Europa
	http *http.Transport

	pullMu  sync.Mutex
	mark    string    // which copy we have of what's at home
	pulled  time.Time // when we last asked
	gone    time.Time // it didn't answer; until then it isn't asked again
	pending map[string]progress
}

func openFar(a *App) *Far {
	return &Far{app: a, connection: load[connection](a.dir, "connection"), pending: load[map[string]progress](a.dir, "progress-later"), http: &http.Transport{
		DialContext: (&net.Dialer{Timeout: 6 * time.Second}).DialContext, ResponseHeaderTimeout: 2 * time.Minute, IdleConnTimeout: time.Minute, MaxIdleConnsPerHost: 8}}
}

// now is the Europa whose music is shown; empty when that's this one.
func (f *Far) now() connection {
	if c := f.known(); !c.Off {
		return c
	}
	return connection{}
}

func (f *Far) known() connection { f.mu.Lock(); defer f.mu.Unlock(); return f.connection }

func (f *Far) become(c connection) error {
	if err := save(f.app.dir, "connection", c); err != nil {
		return errors.New("Europa couldn't save the connection. " + err.Error())
	}
	f.mu.Lock()
	f.connection, f.mark, f.pulled, f.gone = c, "", time.Time{}, time.Time{}
	f.mu.Unlock()
	f.begin()
	return nil
}

// begin listens for what changes there.
func (f *Far) begin() {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.cut != nil {
		f.cut()
		f.cut = nil
	}
	if f.URL != "" && f.Full && (!f.Off || f.All) {
		ctx, cut := context.WithCancel(context.Background())
		f.cut = cut
		go f.listen(ctx, f.connection)
		if f.app.friends != nil && f.All {
			f.app.friends.retire()
			go f.pull(true)
		} else if f.app.friends != nil {
			go f.app.friends.leaveCopy(ctx)
		}
	}
}

const farOwn = "l_" // starts the names of this computer's own songs while another Europa's are shown

// What stays with this program while it's connected.
var ownThings = map[string]bool{"GET settings": true, "POST settings": true, "GET live": true, "GET opened": true, "POST popout": true, "POST autostart": true, "POST quit": true, "POST report": true,
	"POST lastfm/page": true, "POST listenbrainz/page": true, "GET skins": true, "GET skin": true, "POST skins/add": true, "POST skins/delete": true, "GET update": true, "POST update/look": true, "POST update/now": true}

// What the window is told by this program itself; the rest is about this computer's music, which isn't shown.
var ownEvents = map[string]bool{"update": true, "bye": true, "quit": true, "do": true, "opened": true, "far": true, "friends": true, "friend": true, "videos": true, "podcasts": true, "radio": true}

// What the other Europa's window would be told, and ours too.
var farEvents = map[string]bool{"scan": true, "playlists": true, "share": true, "lastfm": true, "listenbrainz": true, "played": true}

// What someone's own devices are told by their home.
var homeEvents = map[string]bool{"videos": true, "podcasts": true, "radio": true, "friends": true, "friend": true}

// What belongs to one library, and is kept apart for each. The other settings are the same for both.
var farSettings = []string{"queue", "base", "i", "at", "ctx"}

func (f *Far) api(w http.ResponseWriter, r *http.Request, what string) bool {
	switch r.Method + " " + what {
	case "POST far/connect":
		var ask struct{ URL, Code string }
		err := read(r, &ask)
		if err == nil {
			err = f.free()
		}
		if err == nil {
			err = f.connect(ask.URL, ask.Code)
		}
		done(w, err)
		return true
	case "POST far/leave", "POST far/back":
		c := f.known()
		err := f.free()
		if c.URL == "" {
			err = errors.New("Connect to the other Europa first, in Settings.")
		}
		if err == nil {
			c.Off = what == "far/leave"
			err = f.become(c)
		}
		done(w, err)
		return true
	case "GET far/home": // before everything moves there: what will happen
		h, err := f.facts(f.known())
		if err != nil {
			done(w, err)
			return true
		}
		l := f.app.friends
		l.mu.Lock()
		own := len(l.Friends)
		l.mu.Unlock()
		reply(w, 200, map[string]any{"home": h.Home, "friends": h.Friends, "owner": h.Owner, "own": own})
		return true
	case "POST far/everything":
		done(w, f.everything(f.known(), true))
		return true
	case "POST far/adopt": // the Android app has a key already, and gives it to the engine
		var c connection
		err := read(r, &c)
		if err == nil && !inPhone() {
			err = errors.New("Only for the Android app.")
		}
		if err == nil {
			c.Full, c.Off = true, true
			err = f.everything(c, false)
		}
		done(w, err)
		return true
	case "POST far/forget":
		if c := f.known(); c.Full && !c.All && !c.Off { // our friends list doesn't stay behind
			f.call("POST", "friends/mirror", mirror{}, nil)
		}
		f.mu.Lock()
		f.connection, f.pending = connection{}, nil
		f.mu.Unlock()
		os.Remove(filepath.Join(f.app.dir, "progress-later.json"))
		os.Remove(filepath.Join(f.app.dir, "settings-far.json"))
		err := os.Remove(filepath.Join(f.app.dir, "connection.json"))
		if errors.Is(err, os.ErrNotExist) {
			err = nil
		}
		f.begin()
		done(w, err)
		return true
	}
	c := f.now()
	if h := f.home(); h.URL != "" {
		if f.atHome(w, r, h, what) {
			return true
		}
		if what == "progress" {
			f.progress(w, r, c)
			return true
		}
	}
	if c.URL == "" || ownThings[r.Method+" "+what] || stays(what, r.URL.Query().Get("id")) {
		return false
	}
	if q := r.URL.Query(); r.Method == "GET" && (what == "audio" || what == "cover") && strings.HasPrefix(q.Get("id"), farOwn) {
		q.Set("id", strings.TrimPrefix(q.Get("id"), farOwn))
		r.URL.RawQuery = q.Encode()
		return false
	}
	if what == "progress" { // where we are in a podcast is kept here, and in an audiobook over there
		f.progress(w, r, c)
		return true
	}
	if strings.HasPrefix(what, "disc/") || what == "show" {
		fail(w, 409, "This works with this computer's own music. Go back to it first, in Settings.")
		return true
	}
	if what == "audio" {
		f.app.updates.used()
	}
	f.pass(w, r, c, what)
	return true
}

func (f *Far) free() error {
	if f.app.disc.working() {
		return errors.New("A CD is being copied or burned. Wait for it first.")
	}
	return nil
}

// stays says what belongs to whoever sits here, whichever music is shown: friends, videos, podcasts and radio.
func stays(what, id string) bool {
	first, _, _ := strings.Cut(what, "/")
	switch first {
	case "friends", "videos", "thumb", "podcasts", "radio":
		return true
	case "audio", "cover":
		return strings.HasPrefix(id, "p_") || strings.HasPrefix(id, "r_")
	}
	return false
}

func (f *Far) progress(w http.ResponseWriter, r *http.Request, c connection) {
	if r.Method == "GET" {
		h, there, all := f.home(), map[string]json.RawMessage{}, map[string]json.RawMessage{}
		if c.URL != "" && !(h.URL != "" && f.away()) {
			if err := f.callTo(c, "GET", "progress", nil, &there); err != nil && h.URL == "" {
				fail(w, 503, err.Error())
				return
			}
		}
		for k, v := range there { // that of podcasts is in our own copy
			if h.URL == "" || !strings.HasPrefix(k, "p_") {
				all[k] = v
			}
		}
		p := f.app.pods
		p.mu.Lock()
		b, _ := json.Marshal(p.heard)
		p.mu.Unlock()
		own := map[string]json.RawMessage{}
		json.Unmarshal(b, &own)
		for k, v := range own {
			if c.URL == "" || strings.HasPrefix(k, "p_") {
				all[k] = v
			}
		}
		reply(w, 200, all)
		return
	}
	b, err := io.ReadAll(io.LimitReader(r.Body, 8<<20))
	var ask struct {
		ID    string
		Clear []string
	}
	if err != nil || json.Unmarshal(b, &ask) != nil {
		fail(w, 400, "Europa didn't understand that.")
		return
	}
	r.Body, r.ContentLength = io.NopCloser(bytes.NewReader(b)), int64(len(b))
	if strings.HasPrefix(ask.ID, "p_") || len(ask.Clear) > 0 && strings.HasPrefix(ask.Clear[0], "p_") {
		f.app.pods.api(w, r, "progress")
		if h := f.home(); h.URL != "" && ask.ID != "" {
			f.app.pods.mu.Lock()
			p := f.app.pods.heard[ask.ID]
			f.app.pods.mu.Unlock()
			f.heardTo(ask.ID, p)
		} else if h.URL != "" {
			go f.callTo(h, "POST", "progress", map[string]any{"clear": ask.Clear}, nil)
		}
		return
	}
	if c.URL == "" {
		f.app.pods.api(w, r, "progress")
		return
	}
	f.pass(w, r, c, "progress")
}

func farAddress(s string) (string, error) {
	s = strings.TrimSpace(s)
	if !strings.Contains(s, "://") {
		s = "http://" + s
	}
	u, err := url.Parse(s)
	if err != nil || u.Scheme != "http" && u.Scheme != "https" || u.Hostname() == "" || u.User != nil {
		return "", errors.New("That address can't be used. It looks like http://192.168.1.20:47960.")
	}
	if u.Port() == "" && u.Scheme == "http" {
		u.Host += ":47960"
	}
	return u.Scheme + "://" + u.Host, nil
}

var errFar = errors.New("The other Europa can't be reached. Is its computer on, and are both on the same network or Tailscale?")

func (f *Far) ask(ctx context.Context, c connection, method, what string, body any) (*http.Response, error) {
	b, _ := json.Marshal(body)
	r, err := http.NewRequestWithContext(ctx, method, c.URL+"/api/"+what, bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	r.Header.Set("Authorization", "Bearer "+c.Key)
	return f.http.RoundTrip(r)
}

func (f *Far) connect(address, code string) error {
	at, err := farAddress(address)
	if err != nil {
		return err
	}
	name, _ := os.Hostname()
	if name == "" {
		name = "Another computer"
	}
	ctx, stop := context.WithTimeout(context.Background(), 20*time.Second)
	defer stop()
	res, err := f.ask(ctx, connection{URL: at}, "POST", "pair", map[string]string{"code": code, "name": name})
	if err != nil {
		return errFar
	}
	defer res.Body.Close()
	var v struct {
		Key, Name, Error string
		Full             bool
	}
	if json.NewDecoder(io.LimitReader(res.Body, 1<<16)).Decode(&v) != nil || v.Key == "" && v.Error == "" {
		return errors.New("There's something at that address, but it isn't Europa.")
	}
	if v.Key == "" {
		return errors.New(v.Error)
	}
	c := connection{URL: at, Key: v.Key, Full: v.Full, Name: clip(v.Name, 60)}
	if was := f.known(); was.URL == at && was.All && c.Full { // the same home, with a new key
		c.All = true
	}
	if c.URL != f.known().URL {
		os.Remove(filepath.Join(f.app.dir, "settings-far.json"))
	}
	return f.become(c)
}

// Only these come through from the other Europa; everything else in an answer is this program's own.
var farHeaders = []string{"Content-Type", "Content-Length", "Content-Range", "Accept-Ranges", "Etag", "Last-Modified", "Cache-Control", "Content-Disposition"}

func (f *Far) pass(w http.ResponseWriter, r *http.Request, c connection, what string) {
	f.passOr(w, r, c, what, nil, nil)
}

// passOr also does something when it went well, before the answer goes out, or answers itself when it can't be passed on.
func (f *Far) passOr(w http.ResponseWriter, r *http.Request, c connection, what string, after func(), instead http.HandlerFunc) {
	in := r
	to, err := url.Parse(c.URL)
	if err != nil {
		done(w, errFar)
		return
	}
	bad := func(code int, msg string) {
		w.Header().Set("Cache-Control", "no-store")
		fail(w, code, msg)
	}
	p := httputil.ReverseProxy{Transport: f.http, FlushInterval: -1, Rewrite: func(p *httputil.ProxyRequest) {
		h := http.Header{"Authorization": {"Bearer " + c.Key}}
		for _, k := range []string{"Range", "If-Range", "If-None-Match", "If-Modified-Since", "Content-Type"} {
			if v := p.In.Header.Get(k); v != "" {
				h.Set(k, v)
			}
		}
		p.Out.Header = h
		p.Out.URL = &url.URL{Scheme: to.Scheme, Host: to.Host, Path: "/api/" + what, RawQuery: p.In.URL.RawQuery}
		p.Out.Host = to.Host
	}, ModifyResponse: func(res *http.Response) error {
		if res.StatusCode == 401 {
			return errUnknown
		}
		if res.StatusCode >= 300 && res.StatusCode < 400 && res.StatusCode != 304 {
			return errFar
		}
		h := http.Header{}
		for _, k := range farHeaders {
			if v := res.Header.Get(k); v != "" {
				h.Set(k, v)
			}
		}
		if h.Get("Cache-Control") == "" {
			h.Set("Cache-Control", "no-store")
		}
		res.Header = h
		if what == "lastfm/connect" && res.StatusCode == 200 { // the page to say yes on opens here, not there
			b, err := io.ReadAll(io.LimitReader(res.Body, 1<<16))
			res.Body.Close()
			var v struct{ Page string }
			if err == nil && json.Unmarshal(b, &v) == nil && strings.HasPrefix(v.Page, lastfmYes) {
				openWeb(v.Page)
			}
			res.Body = io.NopCloser(bytes.NewReader(b))
		}
		w.Header().Del("Cache-Control")
		if after != nil && res.StatusCode == 200 {
			after()
		}
		return nil
	}, ErrorHandler: func(_ http.ResponseWriter, r *http.Request, err error) {
		if errors.Is(err, errUnknown) {
			bad(410, "The other Europa doesn't know this computer any more. Connect again, with a new code.")
		} else if r.Context().Err() == nil && instead != nil {
			f.missed(true)
			instead(w, in)
		} else if r.Context().Err() == nil {
			bad(503, errFar.Error())
		}
	}}
	p.ServeHTTP(w, r)
}

var errUnknown = errors.New("gone")

// get fetches something small, such as a cover for the small player.
func (f *Far) get(what string) []byte {
	ctx, stop := context.WithTimeout(context.Background(), 8*time.Second)
	defer stop()
	res, err := f.ask(ctx, f.now(), "GET", what, nil)
	if err != nil {
		return nil
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil
	}
	b, _ := io.ReadAll(io.LimitReader(res.Body, 8<<20))
	return b
}

// listen keeps a line open to the other Europa, as long as there's a window to tell.
func (f *Far) listen(ctx context.Context, c connection) {
	pause, lost := time.Second, false
	for ctx.Err() == nil {
		if !f.app.hasWindow() {
			select {
			case <-ctx.Done():
			case <-time.After(500 * time.Millisecond):
			}
			continue
		}
		one, stop := context.WithCancel(ctx)
		res, err := f.ask(one, c, "GET", "live", nil)
		if err == nil && res.StatusCode == 200 {
			if lost {
				f.say(c, "ok", true)
			}
			pause, lost = time.Second, false
			if c.All {
				go f.pull(true)
				f.app.send(event{"friends", nil})
			} else {
				go f.app.friends.lookAgain()
			}
			f.hear(res.Body, c, stop)
		}
		if err == nil {
			res.Body.Close()
		}
		stop()
		if ctx.Err() != nil {
			return
		}
		if err == nil && res.StatusCode == 401 {
			f.say(c, "gone", true)
			return
		}
		if !lost && pause > time.Second { // a short break isn't worth a word
			lost = true
			f.say(c, "ok", false)
		}
		select {
		case <-ctx.Done():
		case <-time.After(pause):
		}
		pause = min(pause*2, 20*time.Second)
	}
}

// say tells the window about the line, when it's that library it shows.
func (f *Far) say(c connection, what string, yes bool) {
	if !c.Off {
		f.app.tell("far", map[string]bool{what: yes})
	}
}

func (f *Far) hear(from io.Reader, c connection, stop func()) {
	quiet := time.AfterFunc(50*time.Second, stop) // it says something every 20 seconds
	defer quiet.Stop()
	in := bufio.NewScanner(from)
	in.Buffer(nil, 4<<20)
	name := ""
	for in.Scan() {
		quiet.Reset(50 * time.Second)
		if !f.app.hasWindow() {
			return
		}
		if s, ok := strings.CutPrefix(in.Text(), "event: "); ok {
			name = s
		} else if s, ok := strings.CutPrefix(in.Text(), "data: "); ok && c.All && homeEvents[name] && json.Valid([]byte(s)) {
			if strings.HasPrefix(name, "friend") {
				f.app.send(event{name, json.RawMessage(s)})
			} else {
				go f.pull(true)
			}
			name = ""
		} else if ok && farEvents[name] && !c.Off && json.Valid([]byte(s)) {
			f.app.send(event{name, json.RawMessage(s)})
			if name == "playlists" && !c.All {
				go f.app.friends.lookAgain()
			}
			name = ""
		}
	}
}

// settings mixes what's kept for the other library into the settings, and split takes it out again.
func (f *Far) settings(all json.RawMessage) json.RawMessage {
	if f.now().URL == "" {
		return all
	}
	v, own := map[string]json.RawMessage{}, load[map[string]json.RawMessage](f.app.dir, "settings-far")
	json.Unmarshal(all, &v)
	for _, k := range farSettings {
		delete(v, k)
		if x, ok := own[k]; ok {
			v[k] = x
		}
	}
	b, _ := json.Marshal(v)
	return b
}

func (f *Far) split(now, before json.RawMessage) (json.RawMessage, error) {
	if f.now().URL == "" {
		return now, nil
	}
	v, old, own := map[string]json.RawMessage{}, map[string]json.RawMessage{}, map[string]json.RawMessage{}
	json.Unmarshal(now, &v)
	json.Unmarshal(before, &old)
	for _, k := range farSettings {
		if x, ok := v[k]; ok {
			own[k] = x
		}
		delete(v, k)
		if x, ok := old[k]; ok {
			v[k] = x
		}
	}
	b, _ := json.Marshal(v)
	return b, save(f.app.dir, "settings-far", own)
}
