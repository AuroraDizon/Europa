package main

// ListenBrainz: a free and open place to keep what was played, next to Last.fm or instead of it. It has a list
// of waiting plays, a file and a sender of its own, so that trouble with one never holds up the other.
// The token is like a password: it's only ever sent to ListenBrainz, and never shown or written in a message.

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

var brainzURL = "https://api.listenbrainz.org/1/"

const brainzSettings = "https://listenbrainz.org/settings/"

const brainzFew = 100 // plays in one go; ListenBrainz takes up to 1000

type brainzFile struct {
	Token   string    `json:"token"`
	User    string    `json:"user"`
	Waiting []waiting `json:"waiting"`
}

type Brainz struct {
	app *App
	dir string
	mu  sync.Mutex
	brainzFile
	turn    int // goes up with each connecting and disconnecting
	alone   int // how many plays are sent one by one, because there's one among them that isn't taken
	problem string
	rest    time.Time // ListenBrainz asked for quiet until then
	poke    chan struct{}
}

func openBrainz(a *App) *Brainz {
	b := &Brainz{app: a, dir: a.dir, brainzFile: load[brainzFile](a.dir, "listenbrainz"), poke: make(chan struct{}, 1)}
	go b.send()
	return b
}

func (b *Brainz) state() map[string]any {
	b.mu.Lock()
	defer b.mu.Unlock()
	return map[string]any{"user": b.User, "waiting": len(b.Waiting), "problem": b.problem}
}

// played puts a play on the waiting list, if an account is connected.
func (b *Brainz) played(w waiting) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.Token == "" || w.Artist == "" || w.Track == "" {
		return
	}
	b.Waiting = append(b.Waiting, w)
	save(b.dir, "listenbrainz", b.brainzFile)
	select {
	case b.poke <- struct{}{}:
	default:
	}
}

// now says what has just started. It isn't kept: a moment later it's no longer true.
func (b *Brainz) now(w waiting) {
	b.mu.Lock()
	token, quiet := b.Token, time.Now().Before(b.rest)
	b.mu.Unlock()
	if token == "" || quiet || w.Artist == "" || w.Track == "" {
		return
	}
	w.At = 0 // "playing now" mustn't have a time
	b.submit(token, "playing_now", []waiting{w})
}

type listen struct {
	At    int64 `json:"listened_at,omitempty"`
	Track struct {
		Artist string         `json:"artist_name"`
		Track  string         `json:"track_name"`
		Album  string         `json:"release_name,omitempty"`
		More   map[string]any `json:"additional_info"`
	} `json:"track_metadata"`
}

func listenOf(w waiting) (l listen) {
	l.At = w.At
	l.Track.Artist, l.Track.Track, l.Track.Album = clip(w.Artist, 500), clip(w.Track, 500), clip(w.Album, 500)
	l.Track.More = map[string]any{"media_player": "Europa", "submission_client": "Europa", "submission_client_version": appVersion}
	if w.Length > 0 {
		l.Track.More["duration_ms"] = w.Length * 1000
	}
	return
}

type brainzError struct {
	refused bool // these plays won't be taken, now or later
	msg     string
}

func (e brainzError) Error() string { return e.msg }

var (
	errBrainzAway  = brainzError{msg: "ListenBrainz couldn't be reached."}
	errBrainzBusy  = brainzError{msg: "ListenBrainz is busy. Europa tries again by itself."}
	errBrainzToken = brainzError{msg: "ListenBrainz doesn't accept your token any more. Copy the one from its settings page and connect again."}
)

func (b *Brainz) submit(token, kind string, all []waiting) error {
	ask := struct {
		Kind string   `json:"listen_type"`
		All  []listen `json:"payload"`
	}{Kind: kind}
	for _, w := range all {
		ask.All = append(ask.All, listenOf(w))
	}
	body, err := json.Marshal(ask)
	if err != nil {
		return err
	}
	var v struct{ Status string }
	if err := b.call(token, "POST", "submit-listens", body, &v); err != nil {
		return err
	}
	if v.Status != "ok" {
		return errBrainzAway // something in between answered, such as the sign-in page of a hotel
	}
	return nil
}

func (b *Brainz) call(token, method, what string, body []byte, v any) error {
	req, err := http.NewRequest(method, brainzURL+what, bytes.NewReader(body))
	if err != nil {
		return errBrainzAway
	}
	req.Header.Set("Authorization", "Token "+token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "Europa/"+appVersion+" ( https://github.com/"+project+" )") // they ask for a way to reach the makers
	r, err := online.Do(req)
	if err != nil {
		return errBrainzAway
	}
	defer r.Body.Close()
	got, err := io.ReadAll(io.LimitReader(r.Body, 1<<16))
	if r.StatusCode == 429 || r.Header.Get("X-RateLimit-Remaining") == "0" {
		n, e := strconv.Atoi(r.Header.Get("X-RateLimit-Reset-In"))
		if e != nil {
			n = 10
		}
		b.mu.Lock()
		b.rest = time.Now().Add(time.Duration(min(max(n, 1), 3600)) * time.Second)
		b.mu.Unlock()
	}
	switch {
	case err != nil:
		return errBrainzAway
	case r.StatusCode == 401:
		return errBrainzToken
	case r.StatusCode == 429 || r.StatusCode >= 500:
		return errBrainzBusy
	case r.StatusCode == 413 || r.StatusCode == 400 && json.Valid(got):
		return brainzError{refused: true, msg: "ListenBrainz didn't take a song"}
	case r.StatusCode != 200 || json.Unmarshal(got, v) != nil:
		return errBrainzAway
	}
	return nil
}

// send passes waiting plays on, in order, whenever ListenBrainz can be reached.
func (b *Brainz) send() {
	pause := time.Second
	for {
		select {
		case <-b.poke:
		case <-time.After(pause):
		}
		pause = b.pass()
	}
}

// pass sends the first few plays, and says how long to wait before the next.
func (b *Brainz) pass() time.Duration {
	const later = 5 * time.Minute
	b.mu.Lock()
	n, token, turn, quiet := min(brainzFew, len(b.Waiting)), b.Token, b.turn, time.Until(b.rest)
	if b.alone > 0 {
		n = min(1, n)
	}
	some := slices.Clone(b.Waiting[:n])
	b.mu.Unlock()
	if n == 0 || token == "" {
		return later
	}
	if quiet > 0 {
		return quiet
	}
	kind := "import"
	if n == 1 {
		kind = "single"
	}
	err := b.submit(token, kind, some)
	var e brainzError
	refused := errors.As(err, &e) && e.refused
	b.mu.Lock()
	defer func() {
		b.mu.Unlock()
		b.app.tell("listenbrainz", nil)
	}()
	if b.turn != turn { // another account, or none, while this was on its way
		return time.Second
	}
	if refused && n > 1 { // one of them is the trouble, and the others shouldn't be lost with it
		b.alone = n
		return time.Second
	}
	if err != nil && !refused {
		b.problem = err.Error()
		if quiet = time.Until(b.rest); quiet > 0 {
			return quiet
		}
		return later
	}
	if refused {
		b.problem = e.msg + ", so it was left out: “" + clip(some[0].Track, 80) + "”."
	} else if b.alone == 0 {
		b.problem = ""
	}
	b.alone = max(0, b.alone-1)
	b.Waiting = slices.Delete(b.Waiting, 0, n)
	save(b.dir, "listenbrainz", b.brainzFile)
	if len(b.Waiting) > 0 {
		return max(time.Second, time.Until(b.rest))
	}
	return later
}

// connect checks a token, and keeps it when it's right. What was connected before stays when it isn't.
func (b *Brainz) connect(token string) error {
	token = strings.TrimSpace(token)
	if token == "" {
		return errors.New("Paste your token from ListenBrainz first.")
	}
	if len(token) > 200 || strings.ContainsFunc(token, func(r rune) bool { return r <= ' ' || r > '~' }) {
		return errors.New("That doesn't look like a token from ListenBrainz. Copy it again.")
	}
	var v struct {
		Valid bool
		User  string `json:"user_name"`
	}
	err := b.call(token, "GET", "validate-token", nil, &v)
	if e, ok := err.(brainzError); err == nil && !v.Valid || ok && (e == errBrainzToken || e.refused) {
		return errors.New("ListenBrainz doesn't know that token. Copy it again from its settings page.")
	}
	if err == errBrainzBusy {
		return errors.New("ListenBrainz is busy. Try again in a moment.")
	}
	if err != nil {
		return err
	}
	if v.User == "" {
		return errBrainzAway
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	n := brainzFile{Token: token, User: v.User}
	if v.User == b.User {
		n.Waiting = b.Waiting
	}
	if err := save(b.dir, "listenbrainz", n); err != nil {
		return errors.New("Europa couldn't save this. " + err.Error())
	}
	b.brainzFile, b.problem, b.alone = n, "", 0
	b.turn++
	select {
	case b.poke <- struct{}{}:
	default:
	}
	return nil
}

// leave forgets the account. The Android app looks whether the file is there, to know if plays are wanted.
func (b *Brainz) leave() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if err := os.Remove(filepath.Join(b.dir, "listenbrainz.json")); err != nil && !errors.Is(err, os.ErrNotExist) {
		return errors.New("Europa couldn't remove your token. " + err.Error())
	}
	b.brainzFile, b.problem, b.alone = brainzFile{}, "", 0
	b.turn++
	return nil
}

func (b *Brainz) api(w http.ResponseWriter, r *http.Request, what string) bool {
	var err error
	switch r.Method + " " + what {
	case "GET listenbrainz":
	case "POST listenbrainz/connect":
		var ask struct{ Token string }
		if err = read(r, &ask); err == nil {
			err = b.connect(ask.Token)
		}
	case "POST listenbrainz/leave":
		err = b.leave()
	case "POST listenbrainz/page":
		openWeb(brainzSettings)
	default:
		return false
	}
	if err != nil {
		done(w, err)
		return true
	}
	reply(w, 200, b.state())
	return true
}
