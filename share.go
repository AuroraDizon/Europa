package main

// Sharing with phones and other computers. They connect with a code that works once and for ten minutes;
// after that each has a key of its own, which can be taken away again. The connection itself isn't
// encrypted: between home and away, use something like Tailscale, which is.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	qrcode "github.com/skip2/go-qrcode"
)

const sharePort = 47960

type device struct {
	ID   string    `json:"id"`
	Name string    `json:"name"`
	Key  string    `json:"key"` // its fingerprint, not the key itself
	Seen time.Time `json:"seen"`
	Full bool      `json:"full,omitempty"` // another computer's Europa, which may also change things
	Own  bool      `json:"own,omitempty"`  // of the same person: that was said on this computer itself, or by a device that's theirs
}

type place struct {
	URL   string `json:"url"`
	About string `json:"about"`
}

type shareState struct {
	On      bool     `json:"on"`
	Port    int      `json:"port"`
	Places  []place  `json:"places"`
	Devices []device `json:"devices"`
	Error   string   `json:"error,omitempty"`
}

type Share struct {
	app *App
	mu  sync.Mutex
	kept
	srv     *http.Server
	problem string
	code    string
	full    bool // what the code is for
	own     bool
	until   time.Time
	tries   int
}

type kept struct {
	On      bool     `json:"on"`
	Port    int      `json:"port"`
	Devices []device `json:"devices"`
}

func openShare(a *App) *Share {
	s := &Share{app: a, kept: load[kept](a.dir, "sharing")}
	if s.Port == 0 {
		s.Port = sharePort
	}
	return s
}

// begin starts sharing if it was on last time.
func (s *Share) begin() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.On {
		if err := s.listen(); err != nil {
			s.problem = err.Error()
		}
	}
}

func (s *Share) set(on bool, port int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.srv != nil && (!on || port != 0 && port != s.Port) {
		s.srv.Close()
		s.srv = nil
	}
	if port != 0 {
		s.Port = port
	}
	if on && s.srv == nil {
		if err := s.listen(); err != nil {
			return err
		}
	}
	s.On, s.problem = on, ""
	return save(s.app.dir, "sharing", s.kept)
}

// stop frees the port for the next version; sharing itself stays on.
func (s *Share) stop() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.srv != nil {
		s.srv.Close()
		s.srv = nil
	}
}

func (s *Share) listen() error {
	ln, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", fmt.Sprintf(":%d", s.Port))
	if err != nil {
		return fmt.Errorf("Europa couldn't share your music, because another program is using port %d.", s.Port)
	}
	s.srv = &http.Server{Handler: http.HandlerFunc(s.serve), ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 2 * time.Minute}
	go s.srv.Serve(ln)
	return nil
}

func (s *Share) state() shareState {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := shareState{On: s.On, Port: s.Port, Error: s.problem, Places: []place{}, Devices: []device{}}
	for _, d := range s.Devices {
		d.Key = ""
		st.Devices = append(st.Devices, d)
	}
	if s.On {
		st.Places = places(s.Port)
	}
	return st
}

var tailnet = net.IPNet{IP: net.IPv4(100, 64, 0, 0).To4(), Mask: net.CIDRMask(10, 32)}

// places lists this computer's addresses, the one that works from anywhere first.
func places(port int) []place {
	out := []place{}
	add := func(ip net.IP) {
		if ip.To4() == nil || ip.IsLinkLocalUnicast() {
			return
		}
		u := fmt.Sprintf("http://%s:%d", ip, port)
		if tailnet.Contains(ip) {
			out = slices.Insert(out, 0, place{u, "anywhere, with Tailscale"})
		} else if ip.IsPrivate() {
			out = append(out, place{u, "at home, on the same network"})
		}
	}
	if inPhone() {
		for _, s := range phoneNow().Addresses {
			add(net.ParseIP(s))
		}
		return out
	}
	ifs, _ := net.Interfaces()
	for _, i := range ifs {
		if i.Flags&net.FlagUp == 0 || i.Flags&net.FlagLoopback != 0 {
			continue
		}
		n := strings.ToLower(i.Name)
		if strings.Contains(n, "vethernet") || strings.HasPrefix(n, "docker") || strings.HasPrefix(n, "br-") || strings.HasPrefix(n, "veth") || strings.HasPrefix(n, "virbr") {
			continue
		}
		as, _ := i.Addrs()
		for _, a := range as {
			if ip, ok := a.(*net.IPNet); ok {
				add(ip.IP)
			}
		}
	}
	return out
}

const codeLetters = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789" // without the ones that look alike

// newCode makes a code; a full one is for another computer's Europa, which may then also change things.
func (s *Share) newCode(full bool) string { return s.codeFor(full, full) }

func (s *Share) codeFor(full, own bool) string {
	var b strings.Builder
	for i, c := range []byte(newID(5)) { // 8 letters of base32: a-z and 2-7
		if i == 4 {
			b.WriteByte('-')
		}
		n := strings.IndexByte("abcdefghijklmnopqrstuvwxyz234567", c)
		b.WriteByte(codeLetters[n])
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.code, s.until, s.tries, s.full = b.String(), time.Now().Add(10*time.Minute), 0, full
	s.own = own
	return s.code
}

func plain(code string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' {
			r -= 32
		}
		if r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, code)
}

// What Europa on another computer may do besides what phones can, when its code was made for that.
var fullThings = map[string]bool{"GET live": true, "GET folders": true, "POST folders/add": true, "POST folders/remove": true, "POST playlists/import": true, "GET edit": true, "POST edit": true,
	"GET share": true, "POST share": true, "POST share/code": true, "GET share/qr": true, "POST share/remove": true,
	"GET lastfm": true, "POST lastfm/connect": true, "POST lastfm/finish": true, "POST lastfm/leave": true,
	"GET listenbrainz": true, "POST listenbrainz/connect": true, "POST listenbrainz/leave": true,
	"POST friends/mirror": true, "POST friends/mirror/pic": true}

type farKey struct{}

type ownKey struct{} // on what a device of the same person asks

func fromFar(r *http.Request) bool { return r.Context().Value(farKey{}) != nil }

func fingerprint(key string) string { h := sha256.Sum256([]byte(key)); return hex.EncodeToString(h[:]) }

// pair hands a key to whoever knows the code. After ten wrong tries the code stops working.
func (s *Share) pair(code, name string, browser bool) (string, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.code == "" || time.Now().After(s.until) || s.tries >= 10 {
		s.code = ""
		return "", false, errors.New("Ask for a new code: in Europa on your computer, under Phone.")
	}
	if !same(plain(code), plain(s.code)) {
		s.tries++
		return "", false, errors.New("That code isn't right.")
	}
	if s.full && browser {
		return "", false, errors.New("That code is only for the Europa app on your own devices. For a browser, make the other kind.")
	}
	s.code = ""
	if name = strings.TrimSpace(name); name == "" {
		name = "A device"
	}
	if r := []rune(name); len(r) > 60 {
		name = string(r[:60])
	}
	key := newID(32)
	s.Devices = append(s.Devices, device{newID(6), name, fingerprint(key), time.Now(), s.full, s.full && s.own})
	if err := save(s.app.dir, "sharing", s.kept); err != nil {
		return "", false, errors.New("Europa couldn't save this device. " + err.Error())
	}
	go s.app.tell("share", nil)
	return key, s.full, nil
}

func (s *Share) remove(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Devices = slices.DeleteFunc(s.Devices, func(d device) bool { return d.ID == id })
	save(s.app.dir, "sharing", s.kept)
}

func (s *Share) knows(key string) (known, full, own bool) {
	if key == "" {
		return
	}
	p := fingerprint(key)
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.Devices {
		if d := &s.Devices[i]; same(d.Key, p) {
			if time.Since(d.Seen) > time.Hour {
				d.Seen = time.Now()
				save(s.app.dir, "sharing", s.kept)
			}
			return true, d.Full, d.Full && d.Own
		}
	}
	return
}

func (s *Share) serve(w http.ResponseWriter, r *http.Request) {
	headers(w)
	if strings.HasPrefix(r.URL.Path, "/friend/") {
		if h := s.app.far.home(); h.URL != "" {
			s.app.far.passFriend(w, r, h)
			return
		}
		s.app.friends.serve(w, r)
		return
	}
	what, isAPI := strings.CutPrefix(r.URL.Path, "/api/")
	if !isAPI {
		static(w, r)
		return
	}
	// The app sends its key; a browser has it in a cookie, and then only Europa's own page may use it. The
	// key belongs to the name it was given for, so another name for this address doesn't have it either.
	key, isApp := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer")
	key = strings.TrimSpace(key)
	if !isApp && !fromOwnPage(r, "http://"+r.Host) && !fromOwnPage(r, "https://"+r.Host) {
		fail(w, 403, "Not from Europa's page.")
		return
	}
	if what == "pair" && r.Method == "POST" {
		var ask struct {
			Code, Name string
			Cookie     bool
		}
		if err := read(r, &ask); err != nil {
			done(w, err)
			return
		}
		key, full, err := s.pair(ask.Code, ask.Name, ask.Cookie)
		if err != nil {
			fail(w, 403, err.Error())
			return
		}
		if ask.Cookie {
			http.SetCookie(w, &http.Cookie{Name: "europa_key", Value: key, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: 400 * 24 * 3600})
			reply(w, 200, map[string]any{})
			return
		}
		name, _ := os.Hostname()
		reply(w, 200, map[string]any{"key": key, "full": full, "name": name})
		return
	}
	if !isApp {
		if c, err := r.Cookie("europa_key"); err == nil {
			key = c.Value
		}
	}
	known, full, own := s.knows(key)
	if !known {
		fail(w, 401, "This device isn't connected to Europa.")
		return
	}
	if r.Method+" "+what == "GET settings" { // a browser keeps its own
		reply(w, 200, map[string]any{"remote": true, "version": appVersion})
		return
	}
	if full && !own && isApp && (what == "me" || strings.HasPrefix(what, "me/")) {
		fail(w, 403, "That Europa hasn't said that this device belongs to the same person. If it's yours, make a new code for your own devices on that computer itself, and connect again.")
		return
	}
	if own && isApp && (what == "me" || strings.HasPrefix(what, "me/")) && s.app.homeAPI(w, r, what) {
		return
	}
	if first, _, _ := strings.Cut(what, "/"); own && isApp && first == "friends" && !strings.HasPrefix(what, "friends/mirror") && s.app.friends.ownFriends(w, r, what) {
		return
	}
	if own && isApp {
		r = r.WithContext(context.WithValue(r.Context(), ownKey{}, true))
	}
	if full && isApp && fullThings[r.Method+" "+what] {
		r = r.WithContext(context.WithValue(r.Context(), farKey{}, own))
		if what == "live" {
			s.app.live(w, r, s.app.lines)
			return
		}
		if strings.HasPrefix(what, "friends/mirror") && s.app.friends.mirrorAPI(w, r, what) || s.app.windowAPI(w, r, what) {
			return
		}
	}
	if !s.app.commonAPI(w, r, what) {
		fail(w, 404, "Only the computer with the music can do that.")
	}
}

func (s *Share) picture(w http.ResponseWriter, u string) {
	if !strings.HasPrefix(u, "http://") || len(u) > 300 {
		fail(w, 400, "That isn't an address.")
		return
	}
	b, err := qrcode.Encode(u, qrcode.Medium, 480)
	if err != nil {
		done(w, err)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Write(b)
}

// knock finds out quickly whether something answers at an address, so that ones that don't work here (such
// as another home's) don't hold the rest up.
func knock(u string) bool {
	x, err := url.Parse(u)
	if err != nil {
		return false
	}
	port := x.Port()
	if port == "" {
		port = map[string]string{"http": "80", "https": "443"}[x.Scheme]
	}
	c, err := net.DialTimeout("tcp", net.JoinHostPort(x.Hostname(), port), 2500*time.Millisecond)
	if err != nil {
		return false
	}
	c.Close()
	return true
}
