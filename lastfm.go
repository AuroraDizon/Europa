package main

// What was played, on this computer or any phone: kept here for "Recently played", and passed on to
// Last.fm and ListenBrainz (listenbrainz.go) for whoever connects their account. Plays wait here until Last.fm
// has taken them.

import (
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

var lastfmURL = "https://ws.audioscrobbler.com/2.0/"

type play struct {
	ID string `json:"id"`
	At int64  `json:"at"` // when it started, in seconds
}

type waiting struct {
	Artist, Track, Album, AlbumArtist string
	Length                            int
	At                                int64
}

type lastfmFile struct {
	Key     string    `json:"key"` // of the app, from last.fm/api
	Secret  string    `json:"secret"`
	Session string    `json:"session"`
	User    string    `json:"user"`
	Waiting []waiting `json:"waiting"`
}

type Heard struct {
	app *App
	dir string
	mu  sync.Mutex
	lastfmFile
	plays   []play
	token   string // while the account is being connected
	problem string
	poke    chan struct{}
	brainz  *Brainz
}

func openHeard(a *App) *Heard {
	h := &Heard{app: a, dir: a.dir, lastfmFile: load[lastfmFile](a.dir, "lastfm"), plays: load[[]play](a.dir, "played"), poke: make(chan struct{}, 1), brainz: openBrainz(a)}
	go h.send()
	return h
}

func (h *Heard) state() map[string]any {
	h.mu.Lock()
	defer h.mu.Unlock()
	return map[string]any{"ready": h.Key != "" && h.Secret != "", "user": h.User, "waiting": len(h.Waiting), "problem": h.problem, "connecting": h.token != ""}
}

// heard takes a report from a player. now means that the song has just started; otherwise it has been
// played for long enough to count. own is what one of the owner's phones says about a song that's only on that phone.
func (h *Heard) heard(id string, at int64, now bool, own *Track) {
	t, ok := h.app.lib.get(id)
	if onPhone := strings.HasPrefix(id, phoneSong); onPhone && own != nil && own.Title != "" && len(id) < 40 {
		t = Track{ID: id, Title: clip(own.Title, 500), Artist: clip(own.Artist, 500), Album: clip(own.Album, 500), AlbumArtist: clip(own.AlbumArtist, 500), Length: min(max(own.Length, 0), 1e6)}
	} else if onPhone || !ok || t.Book {
		return
	}
	artist := t.Artist
	if artist == "" {
		artist = t.AlbumArtist
	}
	w := waiting{artist, t.Title, t.Album, t.AlbumArtist, int(t.Length + .5), at}
	h.mu.Lock()
	linked := h.Session != "" && artist != ""
	if now {
		h.mu.Unlock()
		if ok {
			h.app.friends.playing("music", t.Title, t.by(), t.Length, nil)
		}
		go h.brainz.now(w)
		if linked {
			go h.call("track.updateNowPlaying", h.about(w, ""), true)
		}
		return
	}
	defer h.mu.Unlock()
	if t := time.Now().Unix(); at <= 0 || at > t+60 {
		at, w.At = t, t
	}
	if slices.Contains(h.plays, play{id, at}) {
		return // a phone that didn't hear our answer sends it again
	}
	h.plays = append(h.plays, play{id, at})
	slices.SortStableFunc(h.plays, func(a, b play) int { return int(a.At - b.At) })
	if n := len(h.plays); n > 5000 {
		h.plays = h.plays[n-5000:]
	}
	save(h.dir, "played", h.plays)
	h.brainz.played(w)
	if linked && (w.Length == 0 || w.Length > 30) { // Last.fm's rule
		h.Waiting = append(h.Waiting, w)
		save(h.dir, "lastfm", h.lastfmFile)
		select {
		case h.poke <- struct{}{}:
		default:
		}
	}
	go h.app.tell("played", nil)
}

func (h *Heard) about(w waiting, n string) url.Values {
	v := url.Values{"artist" + n: {w.Artist}, "track" + n: {w.Track}}
	if w.Album != "" {
		v.Set("album"+n, w.Album)
	}
	if w.AlbumArtist != "" && w.AlbumArtist != w.Artist {
		v.Set("albumArtist"+n, w.AlbumArtist)
	}
	if w.Length > 0 {
		v.Set("duration"+n, strconv.Itoa(w.Length))
	}
	return v
}

type lastfmError struct {
	Code    int    `json:"error"`
	Message string `json:"message"`
}

func (e *lastfmError) Error() string {
	switch e.Code {
	case 4, 9:
		return "Last.fm wants you to connect again."
	case 10, 13, 26:
		return "Last.fm doesn't accept that key and secret. Copy them again."
	case 14:
		return "Europa isn't allowed yet. Press “Yes, allow access” on Last.fm's page first."
	case 11, 16, 29:
		return "Last.fm is busy. Try again in a moment."
	}
	return "Last.fm: " + e.Message
}

func (h *Heard) call(method string, v url.Values, signedIn bool) ([]byte, error) {
	h.mu.Lock()
	key, secret, session := h.Key, h.Secret, h.Session
	h.mu.Unlock()
	v.Set("method", method)
	v.Set("api_key", key)
	if signedIn {
		v.Set("sk", session)
	}
	names := make([]string, 0, len(v))
	for k := range v {
		names = append(names, k)
	}
	slices.Sort(names)
	s := ""
	for _, k := range names {
		s += k + v.Get(k)
	}
	sum := md5.Sum([]byte(s + secret))
	v.Set("api_sig", hex.EncodeToString(sum[:]))
	v.Set("format", "json")
	req, err := http.NewRequest("POST", lastfmURL, strings.NewReader(v.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("User-Agent", "Europa/"+appVersion)
	r, err := online.Do(req)
	if err != nil {
		return nil, errors.New("Last.fm couldn't be reached.")
	}
	defer r.Body.Close()
	b, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		return nil, errors.New("Last.fm couldn't be reached.")
	}
	var e lastfmError
	if json.Unmarshal(b, &e) != nil || r.StatusCode >= 500 {
		return nil, &lastfmError{16, "busy"}
	}
	if e.Code != 0 {
		return nil, &e
	}
	return b, nil
}

// send passes waiting plays on, a few at a time and in order, whenever Last.fm can be reached.
func (h *Heard) send() {
	pause := time.Second
	for {
		select {
		case <-h.poke:
		case <-time.After(pause):
		}
		pause = 5 * time.Minute
		h.mu.Lock()
		n := min(50, len(h.Waiting))
		some := slices.Clone(h.Waiting[:n])
		linked := h.Session != ""
		h.mu.Unlock()
		if n == 0 || !linked {
			continue
		}
		v := url.Values{}
		for i, w := range some {
			k := "[" + strconv.Itoa(i) + "]"
			for name, x := range h.about(w, k) {
				v[name] = x
			}
			v.Set("timestamp"+k, strconv.FormatInt(w.At, 10))
		}
		_, err := h.call("track.scrobble", v, true)
		var e *lastfmError
		later := err != nil
		if errors.As(err, &e) && !slices.Contains([]int{4, 8, 9, 10, 11, 13, 16, 26, 29}, e.Code) {
			later = false // it won't take these, now or later
		}
		h.mu.Lock()
		h.problem = ""
		if err != nil {
			h.problem = err.Error()
		}
		if !later && len(h.Waiting) >= n {
			h.Waiting = slices.Delete(h.Waiting, 0, n)
			save(h.dir, "lastfm", h.lastfmFile)
			if len(h.Waiting) > 0 {
				pause = time.Second
			}
		}
		h.mu.Unlock()
		h.app.tell("lastfm", nil)
	}
}

// phoneSong starts the IDs of songs that are only on a phone. The library doesn't know them.
const phoneSong = "m_"

// api: phones and other computers report what they play; only the window can connect an account.
const lastfmYes = "https://www.last.fm/api/auth/?"

func (h *Heard) api(w http.ResponseWriter, r *http.Request, what string, window bool) bool {
	switch r.Method + " " + what {
	case "POST heard":
		var all []struct {
			ID   string `json:"id"`
			At   int64  `json:"at"`
			Now  bool   `json:"now"`
			Song *Track `json:"song"` // of a song that's only on a phone
		}
		if err := read(r, &all); err != nil {
			done(w, err)
			return true
		}
		own := window || r.Context().Value(ownKey{}) != nil // a guest can't put just any name on the owner's profile
		for _, x := range all {
			if !own {
				x.Song = nil
			}
			h.heard(x.ID, x.At, x.Now, x.Song)
		}
		done(w, nil)
		return true
	case "GET heard":
		h.mu.Lock()
		p := slices.DeleteFunc(slices.Clone(h.plays), func(x play) bool { return strings.HasPrefix(x.ID, phoneSong) }) // a phone lists its own
		h.mu.Unlock()
		p = append([]play{}, p[max(0, len(p)-300):]...)
		slices.Reverse(p)
		reply(w, 200, p)
		return true
	}
	if !window {
		return false
	}
	if h.brainz.api(w, r, what) {
		return true
	}
	switch r.Method + " " + what {
	case "GET lastfm":
		reply(w, 200, h.state())
	case "POST lastfm/connect": // gives the page on Last.fm where the account's owner says yes
		var ask struct{ Key, Secret string }
		if err := read(r, &ask); err != nil {
			done(w, err)
			return true
		}
		h.mu.Lock()
		if ask.Key != "" {
			h.Key, h.Secret = strings.TrimSpace(ask.Key), strings.TrimSpace(ask.Secret)
		}
		key := h.Key
		h.mu.Unlock()
		b, err := h.call("auth.getToken", url.Values{}, false)
		var v struct{ Token string }
		if err == nil {
			err = json.Unmarshal(b, &v)
		}
		if err != nil {
			h.mu.Lock()
			if ask.Key != "" {
				h.Key, h.Secret = "", ""
			}
			h.mu.Unlock()
			done(w, err)
			return true
		}
		h.mu.Lock()
		h.token = v.Token
		save(h.dir, "lastfm", h.lastfmFile)
		h.mu.Unlock()
		page := lastfmYes + "api_key=" + url.QueryEscape(key) + "&token=" + url.QueryEscape(v.Token)
		if fromFar(r) { // it opens on the computer that asked
			reply(w, 200, map[string]string{"page": page})
			return true
		}
		openWeb(page)
		reply(w, 200, h.state())
	case "POST lastfm/finish":
		h.mu.Lock()
		token := h.token
		h.mu.Unlock()
		b, err := h.call("auth.getSession", url.Values{"token": {token}}, false)
		var v struct{ Session struct{ Name, Key string } }
		if err == nil {
			err = json.Unmarshal(b, &v)
		}
		if err == nil && v.Session.Key == "" {
			err = errors.New("Last.fm didn't finish connecting. Try again.")
		}
		if err != nil {
			done(w, err)
			return true
		}
		h.mu.Lock()
		h.Session, h.User, h.token, h.problem = v.Session.Key, v.Session.Name, "", ""
		err = save(h.dir, "lastfm", h.lastfmFile)
		h.mu.Unlock()
		if err != nil {
			done(w, err)
			return true
		}
		reply(w, 200, h.state())
	case "POST lastfm/leave":
		h.mu.Lock()
		h.Session, h.User, h.token, h.problem, h.Waiting = "", "", "", "", nil
		save(h.dir, "lastfm", h.lastfmFile)
		h.mu.Unlock()
		reply(w, 200, h.state())
	case "POST lastfm/page":
		openWeb("https://www.last.fm/api/account/create")
		done(w, nil)
	default:
		return false
	}
	return true
}
