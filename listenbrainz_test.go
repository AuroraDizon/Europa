package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

const goodToken = "11111111-aaaa-bbbb-cccc-222222222222"

type listens struct {
	Kind    string `json:"listen_type"`
	Payload []struct {
		At    *int64 `json:"listened_at"`
		Track struct {
			Artist string         `json:"artist_name"`
			Track  string         `json:"track_name"`
			Album  string         `json:"release_name"`
			More   map[string]any `json:"additional_info"`
		} `json:"track_metadata"`
	} `json:"payload"`
}

// pretendBrainz stands in for ListenBrainz.
type pretendBrainz struct {
	mu      sync.Mutex
	got     []listens // only what it took
	asked   int       // submissions, also those it didn't take
	trouble string    // what's wrong: a status, or words for a kind of trouble
	bad     string    // a song it doesn't take
	odd     []string  // what shouldn't have happened
}

func (p *pretendBrainz) set(trouble, bad string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.trouble, p.bad = trouble, bad
}

// kept lists the songs it took for good, in order.
func (p *pretendBrainz) kept() (all []string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, l := range p.got {
		for _, x := range l.Payload {
			if l.Kind != "playing_now" {
				all = append(all, x.Track.Track)
			}
		}
	}
	return
}

func (p *pretendBrainz) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !strings.HasPrefix(r.Header.Get("User-Agent"), "Europa/") || !strings.Contains(r.Header.Get("User-Agent"), "https://") || strings.Contains(r.URL.String(), goodToken) {
		p.odd = append(p.odd, r.URL.String()+" "+r.Header.Get("User-Agent"))
	}
	ok := r.Header.Get("Authorization") == "Token "+goodToken
	say := func(code int, s string) { w.WriteHeader(code); io.WriteString(w, s) }
	if r.Method+r.URL.Path == "GET/1/validate-token" {
		if !ok {
			say(200, `{"code":200,"message":"Token invalid.","valid":false}`)
			return
		}
		say(200, `{"code":200,"message":"Token valid.","valid":true,"user_name":"wren"}`)
		return
	}
	if r.Method+r.URL.Path != "POST/1/submit-listens" {
		p.odd = append(p.odd, r.Method+r.URL.Path)
		return
	}
	p.asked++
	switch p.trouble {
	case "busy":
		say(503, "<html>")
		return
	case "hotel":
		say(200, "<html>Welcome to the hotel")
		return
	case "too fast":
		w.Header().Set("X-RateLimit-Reset-In", "1")
		say(429, `{"code":429,"error":"Too fast"}`)
		p.trouble = ""
		return
	case "token":
		ok = false
	}
	if !ok {
		say(401, `{"code":401,"error":"Invalid authorization token."}`)
		return
	}
	var l listens
	b, _ := io.ReadAll(r.Body)
	if json.Unmarshal(b, &l) != nil || len(l.Payload) == 0 || l.Kind != "import" && len(l.Payload) != 1 {
		p.odd = append(p.odd, string(b))
	}
	for _, x := range l.Payload {
		if (x.At == nil) != (l.Kind == "playing_now") || x.Track.Artist == "" || x.Track.Track == "" {
			p.odd = append(p.odd, string(b))
		}
		if p.bad != "" && x.Track.Track == p.bad {
			say(400, `{"code":400,"error":"JSON document is invalid"}`)
			return
		}
	}
	p.got = append(p.got, l)
	say(200, `{"status":"ok"}`)
}

func beBrainz(t *testing.T) *pretendBrainz {
	p := &pretendBrainz{}
	srv := httptest.NewServer(p)
	old := brainzURL
	brainzURL = srv.URL + "/1/"
	t.Cleanup(func() {
		srv.Close()
		brainzURL = old
		if p.odd != nil {
			t.Error("ListenBrainz wouldn't like this:", p.odd)
		}
	})
	return p
}

func nudge(b *Brainz) {
	select {
	case b.poke <- struct{}{}:
	default:
	}
}

func TestListenBrainz(t *testing.T) {
	p := beBrainz(t)
	a, c, _ := start(t)
	b := a.heard.brainz
	var l libraryPage
	c.do("GET", "library", nil, &l)
	at := time.Now().Unix() - 5000
	play := func(n int, at int64) map[string]any { return map[string]any{"id": l.Tracks[n].ID, "at": at} }
	hear := func(x ...map[string]any) { t.Helper(); c.do("POST", "heard", x, nil) }

	// off until it's connected
	hear(play(0, at-100), map[string]any{"id": l.Tracks[0].ID, "now": true})
	if b.state()["waiting"] != 0 || b.state()["user"] != "" {
		t.Fatal(b.state())
	}
	var no map[string]string
	for _, x := range []string{"", "wrong", "two words", "a\nb"} {
		if s := c.do("POST", "listenbrainz/connect", map[string]string{"token": x}, &no); s != 400 || no["error"] == "" || b.state()["user"] != "" {
			t.Error("connected with", x, s, no)
		}
	}
	var raw []byte
	if s := c.do("POST", "listenbrainz/connect", map[string]string{"token": " " + goodToken + "\n"}, &raw); s != 200 || !bytes.Contains(raw, []byte(`"user":"wren"`)) {
		t.Fatal(s, string(raw))
	}
	c.do("GET", "listenbrainz", nil, &raw)
	if bytes.Contains(raw, []byte(goodToken[:8])) {
		t.Error("the token is shown", string(raw))
	}

	// what's on now, and what was played
	hear(map[string]any{"id": l.Tracks[0].ID, "now": true})
	until(t, "playing now", func() bool { p.mu.Lock(); defer p.mu.Unlock(); return len(p.got) == 1 })
	if x := p.got[0]; x.Kind != "playing_now" || x.Payload[0].Track.Track != "Conamara" {
		t.Error(x)
	}
	hear(play(0, at))
	hear(play(0, at)) // sent twice, counted once
	until(t, "a play arrives", func() bool { return len(p.kept()) == 1 && b.state()["waiting"] == 0 })
	x := p.got[1].Payload[0]
	if p.got[1].Kind != "single" || *x.At != at || x.Track.Artist != "Wren" || x.Track.Album != "Ice" || x.Track.More["duration_ms"] != 5000. || x.Track.More["submission_client"] != "Europa" {
		t.Errorf("%+v", p.got[1])
	}

	// while it can't be reached, plays wait, also when Europa is started again, and go in order later
	for i, trouble := range []string{"busy", "hotel", "token"} {
		p.set(trouble, "")
		was := p.asked
		hear(play(i, at+int64(i+1)*100))
		until(t, trouble, func() bool { p.mu.Lock(); defer p.mu.Unlock(); return p.asked > was })
		until(t, "it says so", func() bool { return b.state()["problem"] != "" })
		if b.state()["waiting"] != i+1 || strings.Contains(fmt.Sprint(b.state()), goodToken) {
			t.Fatal(trouble, b.state())
		}
	}
	if !strings.Contains(b.state()["problem"].(string), "connect again") {
		t.Error(b.state())
	}
	if again := load[brainzFile](a.dir, "listenbrainz"); len(again.Waiting) != 3 || again.User != "wren" {
		t.Error("not kept", again.User, len(again.Waiting))
	}
	if s := c.do("POST", "listenbrainz/connect", map[string]string{"token": "wrong"}, nil); s != 400 || b.state()["waiting"] != 3 || b.state()["user"] != "wren" {
		t.Error("a wrong token took the old one's place", b.state())
	}
	p.set("too fast", "")
	c.do("POST", "listenbrainz/connect", map[string]string{"token": goodToken}, nil) // the same person again: nothing is lost
	until(t, "all arrive", func() bool { return b.state()["waiting"] == 0 })
	if k := p.kept(); !slices.Equal(k, []string{"Conamara", "Conamara", "Pwyll", "Thera"}) || b.state()["problem"] != "" {
		t.Error(k, b.state())
	}

	// one that isn't taken doesn't take the others along
	p.set("busy", "")
	hear(play(0, at+1000), play(1, at+1100), play(2, at+1200))
	until(t, "busy", func() bool { return b.state()["problem"] != "" })
	p.set("", "Pwyll")
	nudge(b)
	until(t, "the others arrive", func() bool { return b.state()["waiting"] == 0 })
	if k := p.kept(); !slices.Equal(k[4:], []string{"Conamara", "Thera"}) || !strings.Contains(b.state()["problem"].(string), "Pwyll") {
		t.Error(k, b.state())
	}

	p.set("busy", "")
	hear(play(0, at+2000))
	c.do("POST", "listenbrainz/leave", nil, nil)
	if s := b.state(); s["user"] != "" || s["waiting"] != 0 || s["problem"] != "" {
		t.Error(s)
	}
	until(t, "nothing is on its way", func() bool { b.mu.Lock(); defer b.mu.Unlock(); return b.Token == "" })
	files, _ := os.ReadDir(a.dir)
	for _, f := range files {
		if got, _ := os.ReadFile(filepath.Join(a.dir, f.Name())); bytes.Contains(got, []byte(goodToken)) {
			t.Error("the token stayed in", f.Name())
		}
	}
}

// Trouble with one doesn't hold up the other.
func TestBothServices(t *testing.T) {
	p := beBrainz(t)
	a, c, _ := start(t)
	var mu sync.Mutex
	fm, scrobbles := `{"scrobbles":{}}`, 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		mu.Lock()
		defer mu.Unlock()
		if r.Form.Get("method") == "track.scrobble" && !strings.Contains(fm, "error") {
			scrobbles++
		}
		io.WriteString(w, fm)
	}))
	defer srv.Close()
	old := lastfmURL
	lastfmURL = srv.URL
	defer func() { lastfmURL = old }()
	h := a.heard
	h.mu.Lock()
	h.Key, h.Secret, h.Session, h.User = "k", "s", "sess", "wren"
	h.mu.Unlock()
	c.do("POST", "listenbrainz/connect", map[string]string{"token": goodToken}, nil)
	var l libraryPage
	c.do("GET", "library", nil, &l)
	a.lib.mu.Lock()
	a.lib.tracks[l.Tracks[0].ID].Length = 200
	a.lib.mu.Unlock()
	at := time.Now().Unix() - 900
	play := func(at int64) { c.do("POST", "heard", []map[string]any{{"id": l.Tracks[0].ID, "at": at}}, nil) }
	sent := func() int { mu.Lock(); defer mu.Unlock(); return scrobbles }

	p.set("busy", "")
	play(at)
	until(t, "Last.fm has it", func() bool { return sent() == 1 && h.state()["waiting"] == 0 })
	if h.brainz.state()["waiting"] != 1 || h.state()["problem"] != "" {
		t.Error(h.brainz.state(), h.state())
	}
	p.set("", "")
	mu.Lock()
	fm = `{"error":9,"message":"Invalid session"}`
	mu.Unlock()
	play(at + 300)
	until(t, "ListenBrainz has both", func() bool { return len(p.kept()) == 2 && h.brainz.state()["waiting"] == 0 })
	until(t, "Last.fm says so", func() bool { return h.state()["problem"] != "" })
	if h.state()["waiting"] != 1 || h.brainz.state()["problem"] != "" {
		t.Error(h.state(), h.brainz.state())
	}
	c.do("POST", "lastfm/leave", nil, nil)
	if h.brainz.state()["user"] != "wren" {
		t.Error("leaving one left the other")
	}
}

// Who may set it up, and whose plays count: a guest's phone, an own phone, and Europa on another computer.
func TestListenBrainzFromElsewhere(t *testing.T) {
	p := beBrainz(t)
	a, _, _ := start(t)
	pc, cpc, _ := start(t)
	srv := httptest.NewServer(http.HandlerFunc(a.share.serve))
	t.Cleanup(func() { srv.CloseClientConnections(); srv.Close() })
	enter := func(code string) client {
		var k struct{ Key string }
		ph := client{t, srv.URL, &http.Client{}, " "}
		ph.do("POST", "pair", map[string]any{"code": code, "name": "Juniper's phone"}, &k)
		ph.key = k.Key
		return ph
	}
	guest, full, own := enter(a.share.newCode(false)), enter(a.share.codeFor(true, false)), enter(a.share.codeFor(true, true))
	for _, x := range []string{"GET listenbrainz", "POST listenbrainz/connect", "POST listenbrainz/leave", "POST listenbrainz/page"} {
		m, w, _ := strings.Cut(x, " ")
		if s := guest.do(m, w, map[string]string{"token": goodToken}, nil); s != 404 {
			t.Error("a guest could", x, s)
		}
	}
	if s := own.do("POST", "listenbrainz/page", nil, nil); s != 404 {
		t.Error("a page opened on someone else's screen", s)
	}
	// from the window of another computer
	if s := cpc.do("POST", "far/connect", map[string]string{"url": srv.URL, "code": a.share.newCode(true)}, nil); s != 200 {
		t.Fatal(s)
	}
	var st map[string]any
	if s := cpc.do("POST", "listenbrainz/connect", map[string]string{"token": goodToken}, &st); s != 200 || st["user"] != "wren" {
		t.Fatal(s, st)
	}
	if a.heard.brainz.state()["user"] != "wren" || pc.heard.brainz.state()["user"] != "" {
		t.Error("connected in the wrong place")
	}
	var l libraryPage
	cpc.do("GET", "library", nil, &l)
	at := time.Now().Unix() - 900
	cpc.do("POST", "heard", []map[string]any{{"id": l.Tracks[0].ID, "at": at}}, nil)
	guest.do("POST", "heard", []map[string]any{{"id": l.Tracks[1].ID, "at": at + 1, "song": map[string]any{"t": "Made up", "a": "Theo"}}}, nil)
	until(t, "both arrive", func() bool { return len(p.kept()) == 2 })

	// a song that's only on the phone: its name comes along, and only the owner's own phone is believed
	mine := func(id string, at int64) []map[string]any {
		return []map[string]any{{"id": id, "at": at, "song": map[string]any{"t": "Salt", "a": "Mara", "al": "Sea", "len": 200.5}}}
	}
	guest.do("POST", "heard", mine("m_0000000000000001", at+2), nil)
	full.do("POST", "heard", mine("m_0000000000000002", at+3), nil)
	own.do("POST", "heard", mine("x_0000000000000003", at+4), nil)
	own.do("POST", "heard", mine("m_0000000000000004", at+5), nil)
	own.do("POST", "heard", mine("m_0000000000000004", at+5), nil)
	own.do("POST", "heard", []map[string]any{{"id": "m_0000000000000005", "at": at + 6}}, nil)
	until(t, "the phone's song arrives", func() bool { return len(p.kept()) == 3 })
	time.Sleep(1200 * time.Millisecond)
	if k := p.kept(); !slices.Equal(k, []string{l.Tracks[0].Title, l.Tracks[1].Title, "Salt"}) {
		t.Error(k)
	}
	var seen []play_
	own.do("GET", "heard", nil, &seen)
	if len(seen) != 2 {
		t.Error("the computer lists a song it doesn't have", seen)
	}
	if s := full.do("POST", "listenbrainz/leave", nil, nil); s != 200 || a.heard.brainz.state()["user"] != "" {
		t.Error(s)
	}
}
