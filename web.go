package main

// The window's side of things: a small web server only this computer can reach, only with the key handed
// to Europa's own window. share.go has the one for phones and other computers.

import (
	"bytes"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/base32"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

//go:embed web
var webFS embed.FS

type App struct {
	dir, profile string
	port         int
	token        string
	pretend      string
	alwaysOn     bool
	lib          *Library
	lists        *Playlists
	share        *Share
	disc         *Disc
	heard        *Heard
	videos       *Videos
	friends      *Friends
	pods         *Podcasts
	radio        *Radio
	updates      *Updates
	far          *Far
	quit         chan struct{}

	mu      sync.Mutex
	tickets map[string]time.Time
	windows map[chan event]bool
	lines   map[chan event]bool // windows of other computers that are connected to this one
	seen    time.Time           // when the last window left (or, at first, how long to wait for one)
	busy    int                 // file choosers open
	opened  []string            // songs opened from a folder, for the next window
	prefs   json.RawMessage
}

type event struct {
	name string
	data any
}

func newApp(dir, profile string) *App {
	a := &App{dir: dir, profile: profile, token: newID(24), quit: make(chan struct{}), tickets: map[string]time.Time{},
		windows: map[chan event]bool{}, lines: map[chan event]bool{}, seen: time.Now().Add(time.Minute), prefs: load[json.RawMessage](dir, "settings")}
	a.far = openFar(a)
	a.lib = openLibrary(dir, a.tell)
	a.lists = openPlaylists(dir)
	a.share = openShare(a)
	a.disc = &Disc{app: a}
	a.heard = openHeard(a)
	a.videos = openVideos(a)
	a.updates = openUpdates(a)
	a.radio = openRadio(a)
	a.pods = openPodcasts(a)
	a.friends = openFriends(a)
	return a
}

func newID(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return strings.ToLower(base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(b))
}

// idle says that nobody needs Europa any more: no window, no sharing and no disc being made.
func (a *App) idle() bool {
	if a.alwaysOn || a.share.state().On || a.disc.working() {
		return false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return len(a.windows) == 0 && a.busy == 0 && time.Since(a.seen) > 5*time.Second
}

func (a *App) tell(name string, data any) {
	if name == "friends" && a.friends != nil {
		select {
		case a.friends.changed <- struct{}{}:
		default:
		}
	}
	e := event{name, data}
	if ownEvents[name] || a.far.now().URL == "" {
		a.send(e)
	}
	if farEvents[name] || homeEvents[name] && (name == "friend" || name == "friends" || data == nil) {
		a.mu.Lock()
		defer a.mu.Unlock()
		tellAll(a.lines, e)
	}
}

func (a *App) send(e event) {
	a.mu.Lock()
	defer a.mu.Unlock()
	tellAll(a.windows, e)
}

func tellAll(all map[chan event]bool, e event) {
	for c := range all {
		select {
		case c <- e:
		default: // it's behind; the next one brings it up to date
		}
	}
}

func (a *App) origin() string { return fmt.Sprintf("http://127.0.0.1:%d", a.port) }
func (a *App) cookie() string { return fmt.Sprintf("europa_%d", a.port) }

// ticket makes an address that lets one window in, once.
func (a *App) ticket() string {
	t := newID(20)
	a.mu.Lock()
	a.tickets[t] = time.Now()
	a.mu.Unlock()
	return a.origin() + "/enter?t=" + t
}

func same(x, y string) bool { return subtle.ConstantTimeCompare([]byte(x), []byte(y)) == 1 }

func headers(w http.ResponseWriter) {
	h := w.Header()
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Cache-Control", "no-store")
	h.Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; media-src 'self' blob:; frame-src https://www.youtube-nocookie.com; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
}

func (a *App) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	headers(w)
	// a web page somewhere else can't reach in under another name
	if r.Host != fmt.Sprintf("127.0.0.1:%d", a.port) {
		http.Error(w, "This address is for Europa's own window.", 403)
		return
	}
	switch p := r.URL.Path; {
	case p == "/handover":
		if !same(r.Header.Get("X-Europa"), a.token) {
			http.Error(w, "no", 403)
			return
		}
		a.handedOver(w, r)
	case p == "/enter":
		t := r.URL.Query().Get("t")
		a.mu.Lock()
		at, ok := a.tickets[t]
		delete(a.tickets, t)
		a.mu.Unlock()
		if ok && time.Since(at) < 2*time.Minute {
			http.SetCookie(w, &http.Cookie{Name: a.cookie(), Value: a.token, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode})
		}
		http.Redirect(w, r, "/", http.StatusFound)
	case strings.HasPrefix(p, "/api/"):
		c, err := r.Cookie(a.cookie())
		if err != nil || !same(c.Value, a.token) {
			fail(w, 401, "Open Europa from its icon to get in.")
			return
		}
		if !fromOwnPage(r, a.origin()) {
			fail(w, 403, "Not from Europa's window.")
			return
		}
		what := strings.TrimPrefix(p, "/api/")
		if !a.far.api(w, r, what) && !a.windowAPI(w, r, what) && !a.commonAPI(w, r, what) {
			fail(w, 404, "That isn't possible.")
		}
	default:
		static(w, r)
	}
}

// fromOwnPage keeps other pages out, which could otherwise use the cookie: also those of other programs on
// this computer, which have the same address and another port. Older browsers only name the origin.
func fromOwnPage(r *http.Request, origin string) bool {
	if o := r.Header.Get("Origin"); o != "" {
		return o == origin
	}
	s := r.Header.Get("Sec-Fetch-Site")
	return s == "same-origin" || s == "" && r.Method == "GET"
}

func static(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
	if name == "" {
		name = "index.html"
	}
	b, err := fs.ReadFile(webFS, "web/"+name)
	ct := map[string]string{".js": "text/javascript; charset=utf-8", ".css": "text/css; charset=utf-8", ".html": "text/html; charset=utf-8", ".wsz": "application/zip",
		".woff2": "font/woff2", ".webp": "image/webp", ".jpg": "image/jpeg", ".png": "image/png", ".txt": "text/plain; charset=utf-8", ".webmanifest": "application/manifest+json"}[path.Ext(name)]
	if err != nil || ct == "" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", ct)
	w.Write(b)
}

func reply(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}
func fail(w http.ResponseWriter, code int, msg string) {
	reply(w, code, map[string]string{"error": msg})
}
func done(w http.ResponseWriter, err error) {
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	reply(w, 200, map[string]any{})
}

func read(r *http.Request, v any) error {
	if json.NewDecoder(io.LimitReader(r.Body, 8<<20)).Decode(v) != nil {
		return errors.New("Europa didn't understand that.")
	}
	return nil
}

// commonAPI is what the window, phones and other computers can all do.
func (a *App) commonAPI(w http.ResponseWriter, r *http.Request, what string) bool {
	q := r.URL.Query()
	switch r.Method + " " + what {
	case "GET library":
		b, tag := a.lib.page()
		w.Header().Set("ETag", tag)
		w.Header().Set("Cache-Control", "no-cache")
		if r.Header.Get("If-None-Match") == tag {
			w.WriteHeader(304)
			return true
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write(b)
	case "GET audio":
		a.updates.used()
		if strings.HasPrefix(q.Get("id"), "r_") {
			a.radio.audio(w, r, q.Get("id"))
			return true
		}
		if strings.HasPrefix(q.Get("id"), "p_") {
			a.pods.audio(w, r, q.Get("id"))
			return true
		}
		t, ok := a.lib.get(q.Get("id"))
		if !ok {
			fail(w, 404, "That song isn't in the library any more.")
			return true
		}
		p, err := a.lib.playable(t)
		if err != nil {
			fail(w, 415, err.Error())
			return true
		}
		f, err := os.Open(p)
		if err != nil {
			fail(w, 404, "The file isn't there. Is its drive connected?")
			return true
		}
		defer f.Close()
		i, err := f.Stat()
		if err != nil {
			fail(w, 500, "The file couldn't be read.")
			return true
		}
		w.Header().Set("Content-Type", mimes[strings.ToLower(filepath.Ext(p))])
		w.Header().Set("Cache-Control", "private, max-age=3600")
		if part := r.Header.Get("Range"); part == "" || strings.HasPrefix(part, "bytes=0-") {
			a.lib.warm(f)
		}
		http.ServeContent(w, r, "", i.ModTime(), f)
	case "GET cover":
		b, kind := a.lib.cover(q.Get("id"), q.Get("s") == "small")
		if strings.HasPrefix(q.Get("id"), "p_") {
			b, kind = a.pods.cover(q.Get("id")), "image/jpeg"
		} else if strings.HasPrefix(q.Get("id"), "r_") {
			b, kind = a.radio.cover(q.Get("id")), "image/jpeg"
		}
		if b == nil {
			w.WriteHeader(404)
			return true
		}
		w.Header().Set("Content-Type", kind)
		w.Header().Set("Cache-Control", "private, max-age=86400")
		w.Write(b)
	case "GET playlists":
		reply(w, 200, a.lists.all())
	case "POST playlists/save":
		var p Playlist
		if err := read(r, &p); err != nil {
			done(w, err)
			return true
		}
		p, err := a.lists.save(p)
		if err != nil {
			done(w, err)
			return true
		}
		a.tell("playlists", nil)
		reply(w, 200, p)
	case "POST playlists/order":
		var ids []string
		err := read(r, &ids)
		if err == nil {
			err = a.lists.order(ids)
		}
		a.tell("playlists", nil)
		done(w, err)
	case "POST playlists/delete":
		a.lists.delete(q.Get("id"))
		a.tell("playlists", nil)
		done(w, nil)
	case "GET playlists/export":
		p, ok := a.lists.get(q.Get("id"))
		if !ok {
			fail(w, 404, "That playlist is gone.")
			return true
		}
		w.Header().Set("Content-Type", "audio/x-mpegurl; charset=utf-8")
		w.Header().Set("Content-Disposition", "attachment; filename*=UTF-8''"+urlName(fileName(p.Name)+".m3u8"))
		io.WriteString(w, a.lib.m3u(p))
	case "POST scan":
		go a.lib.scan()
		done(w, nil)
	case "GET skins":
		reply(w, 200, skins(a.dir))
	case "GET skin":
		b, err := os.ReadFile(filepath.Join(a.dir, "skins", fileName(q.Get("name"))+".wsz"))
		if err != nil {
			fail(w, 404, "That skin is gone.")
			return true
		}
		w.Header().Set("Content-Type", "application/zip")
		w.Write(b)
	default:
		return a.heard.api(w, r, what, false) || a.videos.api(w, r, what, false) || a.friends.api(w, r, what, false) || a.pods.api(w, r, what) || a.radio.api(w, r, what) || a.updates.api(w, r, what, false)
	}
	return true
}

// windowAPI is what only the window on this computer can do.
func (a *App) windowAPI(w http.ResponseWriter, r *http.Request, what string) bool {
	q := r.URL.Query()
	switch r.Method + " " + what {
	case "GET live":
		a.live(w, r, a.windows)
	case "GET settings":
		a.mu.Lock()
		p := a.prefs
		a.mu.Unlock()
		if len(p) == 0 {
			p = json.RawMessage("{}")
		}
		var far any
		if c := a.far.known(); c.URL != "" {
			far = map[string]any{"url": c.URL, "name": c.Name, "full": c.Full, "off": c.Off, "all": c.All}
		}
		reply(w, 200, map[string]any{"settings": a.far.settings(p), "far": far, "version": appVersion, "windows": onWindows, "autostart": autostart(), "canAutostart": onWindows, "browsers": append([]browser{}, browsers()...)})
	case "POST settings":
		b, err := io.ReadAll(io.LimitReader(r.Body, 4<<20))
		if err != nil || !json.Valid(b) || !bytes.HasPrefix(b, []byte("{")) {
			fail(w, 400, "Europa didn't understand that.")
			return true
		}
		a.mu.Lock()
		var farErr error
		a.prefs, farErr = a.far.split(b, a.prefs)
		err = errors.Join(save(a.dir, "settings", a.prefs), farErr)
		a.mu.Unlock()
		done(w, err)
	case "GET opened":
		a.mu.Lock()
		ids := a.opened
		a.opened = nil
		a.mu.Unlock()
		if a.far.now().URL == "" {
			reply(w, 200, ids)
			return true
		}
		own := []Track{} // the window doesn't know this computer's songs now
		for _, id := range ids {
			if t, ok := a.lib.get(id); ok {
				t.ID = farOwn + t.ID
				own = append(own, t)
			}
		}
		reply(w, 200, own)
	case "GET folders":
		reply(w, 200, a.lib.foldersNow())
	case "POST folders/add":
		dir := q.Get("path")
		if dir == "" && fromFar(r) {
			reply(w, 200, map[string]any{"type": true})
			return true
		}
		if dir == "" {
			a.choosing(1)
			d, err := pickFolder("Choose a folder with music", a.lib.lastFolder())
			a.choosing(-1)
			if err != nil {
				reply(w, 200, map[string]any{"type": true}) // no chooser here: the place is typed
				return true
			}
			if d == "" {
				reply(w, 200, map[string]any{})
				return true
			}
			dir = d
		}
		if _, err := os.ReadDir(dir); err != nil {
			fail(w, 400, whyNot(err))
			return true
		}
		a.lib.addFolders([]string{dir})
		go a.lib.scan()
		reply(w, 200, map[string]any{"added": dir})
	case "POST folders/remove":
		a.lib.removeFolder(q.Get("path"))
		go a.lib.scan()
		done(w, nil)
	case "POST playlists/import":
		b, err := io.ReadAll(io.LimitReader(r.Body, 8<<20))
		if err != nil {
			done(w, err)
			return true
		}
		ids, missing := a.lib.fromM3U(string(b))
		if len(ids) == 0 {
			fail(w, 400, "None of that playlist's songs are in your library. Add their folder first.")
			return true
		}
		p, err := a.lists.save(Playlist{Name: q.Get("name"), Tracks: ids})
		if err != nil {
			done(w, err)
			return true
		}
		a.tell("playlists", nil)
		reply(w, 200, map[string]any{"id": p.ID, "missing": missing})
	case "POST skins/add":
		done(w, addSkin(a.dir, q.Get("name"), r.Body))
	case "POST skins/delete":
		done(w, os.Remove(filepath.Join(a.dir, "skins", fileName(q.Get("name"))+".wsz")))
	case "POST show":
		t, ok := a.lib.get(q.Get("id"))
		if ok {
			showInFolder(t.Path)
		}
		done(w, nil)
	case "POST report": // opens the form on GitHub, filled in; nothing is sent until it's sent there
		var ask struct{ Title, Body string }
		if err := read(r, &ask); err != nil {
			done(w, err)
			return true
		}
		openWeb("https://github.com/" + project + "/issues/new?title=" + url.QueryEscape(clip(ask.Title, 80)) + "&body=" + url.QueryEscape(clip(ask.Body, 1200)))
		done(w, nil)
	case "POST autostart":
		done(w, setAutostart(q.Get("on") == "1"))
	case "POST quit":
		if a.disc.working() {
			fail(w, 409, "A CD is being copied or burned. Wait for it, or cancel it first.")
			return true
		}
		done(w, nil)
		select {
		case <-a.quit:
		default:
			close(a.quit)
		}
	case "GET share":
		reply(w, 200, a.share.state())
	case "POST share":
		if fromFar(r) && q.Get("on") != "1" {
			fail(w, 409, "Turn sharing off in Europa on that computer. From here you'd cut yourself off.")
			return true
		}
		if err := a.share.set(q.Get("on") == "1", 0); err != nil {
			done(w, err)
			return true
		}
		reply(w, 200, a.share.state())
	case "POST share/code":
		reply(w, 200, map[string]string{"code": a.share.codeFor(q.Get("full") == "1", !fromFar(r) || r.Context().Value(farKey{}) == true)})
	case "GET share/qr":
		a.share.picture(w, q.Get("url"))
	case "POST share/remove":
		a.share.remove(q.Get("id"))
		reply(w, 200, a.share.state())
	default:
		return a.disc.api(w, r, what) || a.editAPI(w, r, what) || strings.HasPrefix(what, "update") && a.updates.api(w, r, what, true) || a.popAPI(w, r, what) || strings.HasPrefix(what, "friends") && a.friends.api(w, r, what, true) || what == "videos/open" && a.videos.api(w, r, what, true) || a.heard.api(w, r, what, true)
	}
	return true
}

func (a *App) choosing(n int) {
	a.mu.Lock()
	a.busy += n
	a.mu.Unlock()
}

// live is a line to the window: it hears what changes, and we hear when it closes.
func (a *App) live(w http.ResponseWriter, r *http.Request, all map[chan event]bool) {
	fl, ok := w.(http.Flusher)
	if !ok {
		return
	}
	c := make(chan event, 32)
	a.mu.Lock()
	all[c] = true
	a.mu.Unlock()
	defer func() {
		a.mu.Lock()
		delete(all, c)
		if !fromFar(r) {
			a.seen = time.Now()
		}
		a.mu.Unlock()
	}()
	w.Header().Set("Content-Type", "text/event-stream")
	fmt.Fprint(w, ": hello\n\n")
	fl.Flush()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-a.quit:
			fmt.Fprint(w, "event: quit\ndata: {}\n\n")
			fl.Flush()
			return
		case e := <-c:
			if e.name == "bye" { // an update is taking over
				fmt.Fprint(w, "event: bye\ndata: {}\n\n")
				fl.Flush()
				return
			}
			b, _ := json.Marshal(e.data)
			fmt.Fprintf(w, "event: %s\ndata: %s\n\n", e.name, b)
			fl.Flush()
		case <-time.After(20 * time.Second):
			fmt.Fprint(w, ": still here\n\n")
			fl.Flush()
		}
	}
}

// ---- a second start of Europa asks the first one

type asked struct {
	Files, Music []string
	Pair, Window bool
	Full         bool // the code is for a computer that may also change things
}
type answer struct {
	URL, Code, Error, Browser string
	Raise                     bool
	Places                    []place
}

func handOver(sesFile string, ask asked) (ans answer, ok bool) {
	b, err := os.ReadFile(sesFile)
	if err != nil {
		return
	}
	var s session
	if json.Unmarshal(b, &s) != nil || s.Port == 0 {
		return
	}
	body, _ := json.Marshal(ask)
	req, _ := http.NewRequest("POST", fmt.Sprintf("http://127.0.0.1:%d/handover", s.Port), bytes.NewReader(body))
	req.Header.Set("X-Europa", s.Token)
	r, err := (&http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{}}).Do(req)
	if err != nil {
		return
	}
	defer r.Body.Close()
	if r.StatusCode != 200 || json.NewDecoder(r.Body).Decode(&ans) != nil {
		return
	}
	return ans, true
}

func (a *App) handedOver(w http.ResponseWriter, r *http.Request) {
	var ask asked
	if err := read(r, &ask); err != nil {
		done(w, err)
		return
	}
	var ans answer
	if ask.Pair {
		if st := a.share.state(); !st.On {
			ans.Error = "Sharing is off. Turn it on in Europa's window, under Phone."
		} else {
			ans.Code, ans.Places = a.share.newCode(ask.Full), st.Places
		}
	}
	if len(ask.Music) > 0 {
		a.lib.addFolders(ask.Music)
		go a.lib.scan()
	}
	a.open(ask.Files)
	if ask.Window {
		a.mu.Lock()
		ans.Raise = len(a.windows) > 0
		if !ans.Raise {
			a.seen = time.Now().Add(20 * time.Second)
		}
		a.mu.Unlock()
		if !ans.Raise {
			ans.URL, ans.Browser = a.ticket(), a.windowBrowser()
		}
	}
	reply(w, 200, ans)
}

// open plays files opened from a folder, whether or not they're in the library.
func (a *App) open(files []string) {
	var ids []string
	for _, f := range files {
		if id, ok := a.lib.loose(f); ok {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return
	}
	a.mu.Lock()
	a.opened = append(a.opened, ids...)
	a.mu.Unlock()
	a.tell("opened", nil)
}
