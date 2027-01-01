package main

// Friends. There's no company in between: each person's Europa talks straight to the other's. They meet
// with a link that works once. After that everything they say is sealed with a key only those two have, also
// when the connection itself isn't encrypted.
//
// It's enough when one of the two can reach the other: that one keeps asking for news, and gets it the
// moment there is some.

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"io"
	"maps"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/image/draw"
)

type profile struct {
	Name       string `json:"name"`
	About      string `json:"about"`
	Ice        string `json:"ice"`
	Deep       string `json:"deep"`
	Avatar     string `json:"avatar"` // which picture: changes with it
	Banner     string `json:"banner"`
	HideMusic  bool   `json:"hideMusic"`
	HideVideos bool   `json:"hideVideos"`
	Address    string `json:"address"` // one more place to be reached at
}

type friend struct {
	ID    string    `json:"id"`
	Pub   []byte    `json:"pub"`
	Name  string    `json:"name"`
	URLs  []string  `json:"urls"`
	Added time.Time `json:"added"`
	Seen  time.Time `json:"seen"`
}

type friendsFile struct {
	Key     []byte               `json:"key"`
	Me      profile              `json:"me"`
	Friends []*friend            `json:"friends"`
	Invites map[string]time.Time `json:"invites"`
	Shared  map[string]bool      `json:"shared"` // playlists friends may see: "music:ID" or "video:ID"

	Home  bool     `json:"home,omitempty"`  // this is the home of someone's devices, and a computer's friends moved in
	Doors []string `json:"doors,omitempty"` // where friends knew us before: that computer passes them on

	FarLists []farList `json:"farLists,omitempty"`
	Recent   []recent  `json:"recent,omitempty"`
}

// item is a song or video as friends see it.
type item struct {
	ID    string  `json:"id,omitempty"` // of a video; songs don't have one here
	Title string  `json:"t"`
	By    string  `json:"by,omitempty"`
	Len   float64 `json:"len,omitempty"`
	At    int64   `json:"at,omitempty"`
}

type sharedList struct {
	ID    string `json:"id"`
	Kind  string `json:"kind"` // music or video
	Name  string `json:"name"`
	Items []item `json:"items"`
	To    bool   `json:"to,omitempty"` // for this friend in particular
}

type page struct { // a whole profile
	profile
	Songs  []item       `json:"songs"`
	Videos []item       `json:"videos"`
	Lists  []sharedList `json:"lists"`
}

type nowOn struct {
	Kind  string `json:"kind"`
	Title string `json:"t"`
	By    string `json:"by,omitempty"`
	until time.Time
}

type said struct {
	Kind string          `json:"kind"`
	Data json.RawMessage `json:"data,omitempty"`
	at   time.Time
}

// talk is what goes back and forth, sealed.
type talk struct {
	At    int64    `json:"at"`
	Name  string   `json:"name"`
	URLs  []string `json:"urls"`
	Rev   string   `json:"rev"` // of the profile
	Now   *nowOn   `json:"now"`
	Say   []said   `json:"say,omitempty"`
	Wait  bool     `json:"wait,omitempty"`
	Want  string   `json:"want,omitempty"` // "page", "avatar" or "banner"
	Give  []byte   `json:"give,omitempty"`
	Gave  string   `json:"gave,omitempty"`  // what Give is, when it wasn't asked for in the same breath
	Gives bool     `json:"gives,omitempty"` // this Europa also gives when it's asked in an answer
	Code  string   `json:"code,omitempty"`  // from the link, the first time
	Leave bool     `json:"leave,omitempty"`
}

type line struct { // to one friend; not kept
	key    []byte
	out    []said // waiting to be fetched
	news   chan struct{}
	heard  time.Time
	good   string // the address that worked last
	rev    string
	now    *nowOn
	open   map[string]bool // songs they may listen to with us
	cancel chan struct{}
	gives  bool
	asks   []string // what we want, from a friend who can reach us while we can't reach them
	gifts  map[string][]chan []byte
}

type Friends struct {
	app *App
	mu  sync.Mutex
	friendsFile
	priv    *ecdh.PrivateKey
	lines   map[string]*line
	on      *nowOn
	onNote  *recent // what plays from another Europa, and since when
	farMu   sync.Mutex
	copyMu  sync.Mutex
	copy    mirror // of another Europa's friends
	changed chan struct{}
	nonces  map[string]time.Time
	pages   map[string][]byte // what was fetched, by friend, thing and version
}

func openFriends(a *App) *Friends {
	f := &Friends{app: a, friendsFile: load[friendsFile](a.dir, "friends"), lines: map[string]*line{}, nonces: map[string]time.Time{}, pages: map[string][]byte{}, copy: load[mirror](a.dir, "mirror"), changed: make(chan struct{}, 1)}
	var err error
	if f.priv, err = ecdh.X25519().NewPrivateKey(f.Key); err != nil {
		f.priv, _ = ecdh.X25519().GenerateKey(rand.Reader)
		f.Key = f.priv.Bytes()
	}
	if f.Invites == nil {
		f.Invites = map[string]time.Time{}
	}
	if f.Shared == nil {
		f.Shared = map[string]bool{}
	}
	for _, x := range f.Friends {
		f.connect(x)
	}
	return f
}

func (f *Friends) keep() error {
	if err := saveKept(f.app.dir, "friends", f.friendsFile); err != nil {
		return errors.New("Your friends couldn't be saved. " + err.Error())
	}
	return nil
}

func idOf(pub []byte) string { h := sha256.Sum256(pub); return hex.EncodeToString(h[:10]) }

func (f *Friends) myID() string { return idOf(f.priv.PublicKey().Bytes()) }

func (f *Friends) keyWith(pub []byte) ([]byte, error) {
	p, err := ecdh.X25519().NewPublicKey(pub)
	if err != nil {
		return nil, err
	}
	s, err := f.priv.ECDH(p)
	if err != nil {
		return nil, err
	}
	return hkdf.Key(sha256.New, s, nil, "europa friends 1", 32)
}

// ---- sealing

type sealed struct {
	Pub   []byte `json:"pub"` // who it's from
	Nonce []byte `json:"nonce"`
	Box   []byte `json:"box"`
}

func gcm(key []byte) cipher.AEAD { b, _ := aes.NewCipher(key); g, _ := cipher.NewGCM(b); return g }

func (f *Friends) seal(key []byte, t talk) []byte {
	b, _ := json.Marshal(t)
	s := sealed{Pub: f.priv.PublicKey().Bytes(), Nonce: make([]byte, 12)}
	rand.Read(s.Nonce)
	s.Box = gcm(key).Seal(nil, s.Nonce, b, s.Pub)
	out, _ := json.Marshal(s)
	return out
}

func unseal(key []byte, s sealed) (t talk, err error) {
	if len(s.Nonce) != 12 {
		return t, errors.New("nonce")
	}
	b, err := gcm(key).Open(nil, s.Nonce, s.Box, s.Pub)
	if err == nil {
		err = json.Unmarshal(b, &t)
	}
	return
}

// fresh keeps out messages that were written down by someone and sent again.
func (f *Friends) fresh(s sealed, t talk) bool {
	if d := time.Since(time.UnixMilli(t.At)); d > 15*time.Minute || d < -15*time.Minute {
		return false
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	for k, at := range f.nonces {
		if time.Since(at) > 31*time.Minute {
			delete(f.nonces, k)
		}
	}
	k := string(s.Pub) + string(s.Nonce)
	if _, again := f.nonces[k]; again {
		return false
	}
	f.nonces[k] = time.Now()
	return true
}

// ---- what we tell

func (f *Friends) urls() []string {
	out := []string{}
	st := f.app.share.state()
	if !st.On {
		return out
	}
	f.mu.Lock()
	if a := f.Me.Address; a != "" {
		out = append(out, a)
	}
	f.mu.Unlock()
	for _, p := range st.Places {
		out = append(out, p.URL)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, u := range f.Doors {
		if !slices.Contains(out, u) {
			out = append(out, u)
		}
	}
	return out
}

func (f *Friends) name() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.Me.Name != "" {
		return f.Me.Name
	}
	if n := clip(accountName(), 40); n != "" {
		return n
	}
	return "A friend"
}

// mine is our profile as one friend sees it: playlists can be for everyone, or for one of them.
func (f *Friends) mine(to string) page {
	f.mu.Lock()
	p := page{profile: f.Me, Songs: []item{}, Videos: []item{}, Lists: []sharedList{}}
	shared := map[string]bool{}
	for k := range f.Shared {
		shared[k] = true
	}
	elsewhere, played := slices.Clone(f.FarLists), slices.Clone(f.Recent)
	f.mu.Unlock()
	p.Address = ""
	if !p.HideMusic {
		h := f.app.heard
		h.mu.Lock()
		plays := slices.DeleteFunc(slices.Clone(h.plays), func(x play) bool { return strings.HasPrefix(x.ID, phoneSong) })
		h.mu.Unlock()
		plays = plays[max(0, len(plays)-60):]
		slices.Reverse(plays)
		seen := map[string]bool{}
		for _, x := range plays {
			if t, ok := f.app.lib.get(x.ID); ok && !seen[x.ID] && len(p.Songs) < 10 {
				seen[x.ID] = true
				p.Songs = append(p.Songs, item{Title: t.Title, By: t.by(), At: x.At, Len: t.Length})
			}
		}
	}
	v := f.app.videos
	v.mu.Lock()
	all := slices.Clone(v.Videos)
	lists := slices.Clone(v.Lists)
	v.mu.Unlock()
	if !p.HideVideos {
		slices.SortStableFunc(all, func(a, b video) int { return int(b.Seen - a.Seen) })
		for _, x := range all {
			if x.Seen > 0 && len(p.Videos) < 10 {
				p.Videos = append(p.Videos, item{ID: x.ID, Title: x.Title, By: x.By, At: x.Seen})
			}
		}
	}
	for _, l := range f.app.lists.all() {
		if one := shared["music:"+l.ID+":"+to]; shared["music:"+l.ID] || one {
			s := sharedList{l.ID, "music", l.Name, []item{}, one}
			for _, id := range l.Tracks {
				if t, ok := f.app.lib.get(id); ok {
					s.Items = append(s.Items, item{Title: t.Title, By: t.by(), Len: t.Length})
				}
			}
			p.Lists = append(p.Lists, s)
		}
	}
	for _, l := range lists {
		if one := shared["video:"+l.ID+":"+to]; shared["video:"+l.ID] || one {
			s := sharedList{l.ID, "video", l.Name, []item{}, one}
			for _, id := range l.Tracks {
				if i := slices.IndexFunc(all, func(x video) bool { return x.ID == id }); i >= 0 {
					s.Items = append(s.Items, item{ID: id, Title: all[i].Title, By: all[i].By})
				}
			}
			p.Lists = append(p.Lists, s)
		}
	}
	for _, l := range elsewhere {
		k := l.Kind + ":" + l.ID
		if one := shared[k+":"+to]; shared[k] || one {
			l.To = one
			p.Lists = append(p.Lists, l.sharedList)
		}
	}
	for _, x := range played {
		if x.Kind == "video" && !p.HideVideos {
			p.Videos = append(p.Videos, x.item)
		} else if x.Kind == "music" && !p.HideMusic {
			p.Songs = append(p.Songs, x.item)
		}
	}
	p.Songs, p.Videos = newest(p.Songs), newest(p.Videos)
	return p
}

// newest puts the last ten first, each once.
func newest(l []item) []item {
	slices.SortStableFunc(l, func(a, b item) int { return int(b.At - a.At) })
	seen, out := map[string]bool{}, []item{}
	for _, x := range l {
		if k := x.ID + "\n" + x.Title + "\n" + x.By; !seen[k] && len(out) < 10 {
			seen[k] = true
			out = append(out, x)
		}
	}
	return out
}

func (t Track) by() string {
	if t.Artist != "" {
		return t.Artist
	}
	return t.AlbumArtist
}

func (f *Friends) base(to string) talk {
	b, _ := json.Marshal(f.mine(to))
	h := sha256.Sum256(b)
	t := talk{At: time.Now().UnixMilli(), Name: f.name(), Gives: true, URLs: f.urls(), Rev: hex.EncodeToString(h[:6])}
	f.mu.Lock()
	if n := f.on; n != nil && time.Now().Before(n.until) && !(n.Kind == "music" && f.Me.HideMusic) && !(n.Kind == "video" && f.Me.HideVideos) {
		t.Now = n
	}
	f.mu.Unlock()
	return t
}

// playing says what's on now, for friends to see; an empty title says nothing is.
func (f *Friends) playing(kind, title, by string, left float64, note *recent) {
	f.mu.Lock()
	if x := f.onNote; x != nil && (note == nil || note.Title != x.Title || note.By != x.By) && time.Now().Unix()-x.At >= 30 {
		f.Recent = append(f.Recent, *x) // long enough to count
		f.Recent = f.Recent[max(0, len(f.Recent)-60):]
		f.keep()
	}
	if x := f.onNote; x != nil && note != nil && note.Title == x.Title && note.By == x.By {
		note = x
	}
	f.onNote = note
	was := f.on
	f.on = nil
	if title != "" {
		f.on = &nowOn{kind, title, by, time.Now().Add(time.Duration(max(60, left)+20) * time.Second)}
	}
	same := was == nil && f.on == nil || was != nil && f.on != nil && was.Title == f.on.Title
	f.mu.Unlock()
	if !same {
		f.wake()
	}
}

// wake lets everyone who's waiting for news have it now.
func (f *Friends) wake() {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, l := range f.lines {
		select {
		case l.news <- struct{}{}:
		default:
		}
	}
}

// ---- talking

func (f *Friends) connect(x *friend) { // f.mu is held, or nobody else has f yet
	key, err := f.keyWith(x.Pub)
	if err != nil || f.lines[x.ID] != nil {
		return
	}
	l := &line{key: key, news: make(chan struct{}, 1), cancel: make(chan struct{}), open: map[string]bool{}}
	f.lines[x.ID] = l
	go f.listen(x.ID, l)
}

var toFriends = &http.Client{Timeout: 45 * time.Second, Transport: &http.Transport{MaxIdleConnsPerHost: 4, IdleConnTimeout: time.Minute, ResponseHeaderTimeout: 40 * time.Second}}

func (f *Friends) post(key []byte, base string, t talk) (talk, error) {
	r, err := toFriends.Post(strings.TrimRight(base, "/")+"/friend/talk", "application/json", bytes.NewReader(f.seal(key, t)))
	if err != nil {
		return talk{}, err
	}
	defer r.Body.Close()
	var s sealed
	if r.StatusCode != 200 {
		b, _ := io.ReadAll(io.LimitReader(r.Body, 300))
		return talk{}, fmt.Errorf("%d %s", r.StatusCode, b)
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 8<<20)).Decode(&s); err != nil {
		return talk{}, err
	}
	return unseal(key, s)
}

// reach sends to a friend at whichever address works.
func (f *Friends) reach(id string, t talk) (talk, error) {
	f.mu.Lock()
	l, i := f.lines[id], f.find(id)
	if l == nil || i < 0 {
		f.mu.Unlock()
		return talk{}, errors.New("not a friend")
	}
	places := slices.Clone(f.Friends[i].URLs)
	if k := slices.Index(places, l.good); k > 0 {
		places[0], places[k] = places[k], places[0]
	}
	f.mu.Unlock()
	err := errors.New("no address")
	for _, u := range places {
		if !knock(u) {
			err = errors.New("not there")
			continue
		}
		var got talk
		if got, err = f.post(l.key, u, t); err == nil {
			f.mu.Lock()
			l.good = u
			f.mu.Unlock()
			f.took(id, got)
			return got, nil
		}
	}
	return talk{}, err
}

// listen keeps asking a friend for news.
func (f *Friends) listen(id string, l *line) {
	pause := time.Second
	for {
		t := f.base(id)
		t.Wait = true
		if got, err := f.reach(id, t); err == nil {
			pause = 100 * time.Millisecond
			if b := f.gift(id, got.Want); got.Want != "" {
				t := f.base(id)
				t.Gave, t.Give = got.Want, b
				f.reach(id, t)
			}
		} else {
			pause = min(pause*2+time.Second, 40*time.Second)
		}
		select {
		case <-l.cancel:
			return
		case <-f.app.quit:
			return
		case <-time.After(pause):
		}
	}
}

func (f *Friends) find(id string) int {
	return slices.IndexFunc(f.Friends, func(x *friend) bool { return x.ID == id })
}

// took deals with what a friend said.
func (f *Friends) took(id string, t talk) {
	f.mu.Lock()
	i, l := f.find(id), f.lines[id]
	if i < 0 || l == nil {
		f.mu.Unlock()
		return
	}
	x := f.Friends[i]
	changed := !f.online(l) || l.rev != t.Rev || (l.now == nil) != (t.Now == nil) || l.now != nil && l.now.Title != t.Now.Title || x.Name != t.Name
	l.heard, l.rev, l.now, l.gives = time.Now(), t.Rev, t.Now, t.Gives
	if t.Gave != "" {
		for _, c := range l.gifts[t.Gave] {
			c <- t.Give
		}
		delete(l.gifts, t.Gave)
	}
	moved := t.Name != "" && x.Name != clip(t.Name, 40) || len(t.URLs) > 0 && !slices.Equal(x.URLs, t.URLs)
	if t.Name != "" {
		x.Name = clip(t.Name, 40)
	}
	if len(t.URLs) > 0 {
		x.URLs = goodURLs(t.URLs)
	}
	if moved || time.Since(x.Seen) > time.Hour {
		x.Seen = time.Now()
		f.keep()
	}
	x.Seen = time.Now()
	f.mu.Unlock()
	for _, s := range t.Say {
		f.app.tell("friend", map[string]any{"from": id, "kind": s.Kind, "data": s.Data})
	}
	if t.Leave {
		f.drop(id)
		changed = true
	}
	if changed {
		f.app.tell("friends", nil)
	}
}

func (f *Friends) online(l *line) bool { return time.Since(l.heard) < 45*time.Second }

func goodURLs(in []string) []string {
	out := []string{}
	for _, s := range in {
		if u, err := url.Parse(s); err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" && len(s) < 200 && len(out) < 8 {
			out = append(out, u.Scheme+"://"+u.Host)
		}
	}
	return out
}

func clip(s string, n int) string {
	if r := []rune(strings.TrimSpace(s)); len(r) > n {
		return string(r[:n])
	}
	return strings.TrimSpace(s)
}

// say passes something on: straight away if we can reach them, or else when they ask.
func (f *Friends) say(id, kind string, data json.RawMessage) {
	s := said{Kind: kind, Data: data, at: time.Now()}
	t := f.base(id)
	t.Say = []said{s}
	if _, err := f.reach(id, t); err == nil {
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if l := f.lines[id]; l != nil {
		if kind == "state" { // only the newest matters
			l.out = slices.DeleteFunc(l.out, func(x said) bool { return x.Kind == "state" })
		}
		if l.out = append(l.out, s); len(l.out) > 50 {
			l.out = l.out[1:]
		}
		select {
		case l.news <- struct{}{}:
		default:
		}
	}
}

func (f *Friends) drop(id string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if l := f.lines[id]; l != nil {
		close(l.cancel)
		delete(f.lines, id)
	}
	f.Friends = slices.DeleteFunc(f.Friends, func(x *friend) bool { return x.ID == id })
	f.keep()
}

// serve answers other people's Europas.
func (f *Friends) serve(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/friend/audio" {
		f.audio(w, r)
		return
	}
	var s sealed
	if r.URL.Path != "/friend/talk" || r.Method != "POST" || json.NewDecoder(io.LimitReader(r.Body, 8<<20)).Decode(&s) != nil {
		w.WriteHeader(404)
		return
	}
	key, err := f.keyWith(s.Pub)
	if err != nil {
		w.WriteHeader(400)
		return
	}
	t, err := unseal(key, s)
	if err != nil || !f.fresh(s, t) {
		w.WriteHeader(403)
		return
	}
	id := idOf(s.Pub)
	f.mu.Lock()
	known := f.find(id) >= 0
	if until, ok := f.Invites[t.Code]; !known && t.Code != "" && ok && time.Now().Before(until) && id != f.myID() && len(f.Friends) < 200 {
		delete(f.Invites, t.Code) // it works once
		x := &friend{ID: id, Pub: s.Pub, Name: clip(t.Name, 40), URLs: goodURLs(t.URLs), Added: time.Now()}
		f.Friends = append(f.Friends, x)
		f.connect(x)
		f.keep()
		known = true
		go f.app.tell("friends", map[string]string{"new": x.Name})
	}
	l := f.lines[id]
	f.mu.Unlock()
	if !known || l == nil {
		w.WriteHeader(403)
		return
	}
	f.took(id, t)
	if t.Leave {
		w.Write(f.seal(key, talk{At: time.Now().UnixMilli()}))
		return
	}
	if t.Wait {
		f.mu.Lock()
		empty := len(l.out) == 0 && len(l.asks) == 0
		f.mu.Unlock()
		if empty {
			select {
			case <-l.news:
			case <-r.Context().Done():
				return
			case <-l.cancel:
			case <-f.app.quit:
			case <-time.After(25 * time.Second):
			}
		}
	}
	a := f.base(id)
	if t.Wait {
		f.mu.Lock()
		for _, x := range l.out {
			if time.Since(x.at) < 2*time.Minute {
				a.Say = append(a.Say, x)
			}
		}
		l.out = nil
		if len(l.asks) > 0 {
			a.Want, l.asks = l.asks[0], l.asks[1:]
		}
		f.mu.Unlock()
	}
	a.Give = f.gift(id, t.Want)
	w.Header().Set("Content-Type", "application/json")
	w.Write(f.seal(key, a))
}

func (f *Friends) picture(what string) string {
	return filepath.Join(f.app.dir, "profile", what+".jpg")
}

// fetch gets a friend's page or picture, or the last one we saw.
// gift is what a friend may ask for.
func (f *Friends) gift(id, what string) (b []byte) {
	switch what {
	case "page":
		b, _ = json.Marshal(f.mine(id))
	case "avatar", "banner":
		b, _ = os.ReadFile(f.picture(what))
	}
	return
}

// askBack asks a friend whose Europa we can't reach, in our answer the next time theirs reaches us.
func (f *Friends) askBack(id, what string) []byte {
	c := make(chan []byte, 1)
	f.mu.Lock()
	l := f.lines[id]
	if l == nil || !l.gives || !f.online(l) {
		f.mu.Unlock()
		return nil
	}
	if l.gifts == nil {
		l.gifts = map[string][]chan []byte{}
	}
	if l.gifts[what] = append(l.gifts[what], c); !slices.Contains(l.asks, what) {
		l.asks = append(l.asks, what)
	}
	select {
	case l.news <- struct{}{}:
	default:
	}
	f.mu.Unlock()
	select {
	case b := <-c:
		return b
	case <-time.After(12 * time.Second):
	}
	f.mu.Lock()
	l.gifts[what] = slices.DeleteFunc(l.gifts[what], func(x chan []byte) bool { return x == c })
	f.mu.Unlock()
	return nil
}

func (f *Friends) fetch(id, what, version string) []byte {
	k := id + "/" + what
	f.mu.Lock()
	have := f.pages[k+"/"+version]
	f.mu.Unlock()
	if have != nil && what != "page" {
		return have
	}
	kept := filepath.Join(f.app.dir, "friends", id+"-"+what)
	t := f.base(id)
	t.Want = what
	got, err := f.reach(id, t)
	if err != nil {
		got.Give = f.askBack(id, what)
	}
	if len(got.Give) > 0 {
		if os.MkdirAll(filepath.Dir(kept), 0o700) == nil {
			swapIn(kept, got.Give)
		}
		if version != "" {
			f.mu.Lock()
			f.pages[k+"/"+version] = got.Give
			f.mu.Unlock()
		}
		return got.Give
	}
	b, _ := os.ReadFile(kept)
	return b
}

// ---- listening together: the one whose music it is lets the others hear the songs that are on

func (f *Friends) mark(key []byte, id, at string) string {
	m := hmac.New(sha256.New, key)
	io.WriteString(m, "audio "+id+" "+at)
	return hex.EncodeToString(m.Sum(nil))
}

// stream hides the sound from others on the way. It gives the same bytes for the same song, so that a
// player can start anywhere.
func stream(key []byte, id string, mod, from int64) cipher.Stream {
	m := hmac.New(sha256.New, key)
	fmt.Fprintf(m, "sound %s %d", id, mod)
	sum := m.Sum(nil)
	b, _ := aes.NewCipher(sum[:16])
	iv := bytes.Clone(sum[16:])
	n := binary.BigEndian.Uint64(iv[8:]) &^ (1 << 63) // room to count on
	binary.BigEndian.PutUint64(iv[8:], n+uint64(from/16))
	s := cipher.NewCTR(b, iv)
	skip := make([]byte, from%16)
	s.XORKeyStream(skip, skip)
	return s
}

func (f *Friends) audio(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	id, at := q.Get("id"), q.Get("at")
	f.mu.Lock()
	l := f.lines[q.Get("from")]
	ok := l != nil && l.open[id]
	f.mu.Unlock()
	ms, _ := strconv.ParseInt(at, 10, 64)
	if d := time.Since(time.UnixMilli(ms)); !ok || !same(q.Get("mark"), f.mark(l.key, id, at)) || d > 15*time.Minute || d < -15*time.Minute {
		w.WriteHeader(403)
		return
	}
	if f.app.far.now().URL != "" {
		f.farAudio(w, r, l.key, id, q.Get("cover") != "")
		return
	}
	t, ok := f.app.lib.get(id)
	if !ok {
		w.WriteHeader(404)
		return
	}
	if q.Get("cover") != "" {
		b, _ := f.app.lib.cover(id, true)
		stream(l.key, id+" cover", t.Mod, 0).XORKeyStream(b, bytes.Clone(b))
		w.Header().Set("X-Europa-Mod", fmt.Sprint(t.Mod))
		w.Write(b)
		return
	}
	p, err := f.app.lib.playable(t)
	if err != nil {
		w.WriteHeader(415)
		return
	}
	file, err := os.Open(p)
	if err != nil {
		w.WriteHeader(404)
		return
	}
	defer file.Close()
	i, _ := file.Stat()
	from, to := int64(0), i.Size()-1
	if s, ok := strings.CutPrefix(r.Header.Get("Range"), "bytes="); ok {
		a, b, _ := strings.Cut(s, "-")
		if n, err := strconv.ParseInt(a, 10, 64); err == nil {
			from = n
			if n, err := strconv.ParseInt(b, 10, 64); err == nil {
				to = min(to, n)
			}
		}
		if from > to {
			w.Header().Set("Content-Range", fmt.Sprintf("bytes */%d", i.Size()))
			w.WriteHeader(416)
			return
		}
		w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", from, to, i.Size()))
	}
	mod := i.ModTime().UnixNano()
	w.Header().Set("X-Europa-Mod", fmt.Sprint(mod))
	w.Header().Set("X-Europa-Type", mimes[strings.ToLower(filepath.Ext(p))])
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Length", fmt.Sprint(to-from+1))
	if r.Header.Get("Range") != "" {
		w.WriteHeader(206)
	}
	file.Seek(from, io.SeekStart)
	io.Copy(cipher.StreamWriter{S: stream(l.key, id, mod, from), W: w}, io.LimitReader(file, to-from+1))
}

// hear fetches a friend's song for our own window.
func (f *Friends) hear(w http.ResponseWriter, r *http.Request, friend, id string, cover bool) {
	f.mu.Lock()
	l, i := f.lines[friend], f.find(friend)
	var places []string
	if i >= 0 && l != nil {
		places = append([]string{l.good}, f.Friends[i].URLs...)
	}
	f.mu.Unlock()
	at := fmt.Sprint(time.Now().UnixMilli())
	for _, u := range slices.Compact(places) {
		if u == "" || !knock(u) {
			continue
		}
		q := url.Values{"from": {f.myID()}, "id": {id}, "at": {at}, "mark": {f.mark(l.key, id, at)}}
		if cover {
			q.Set("cover", "1")
		}
		req, err := http.NewRequestWithContext(r.Context(), "GET", u+"/friend/audio?"+q.Encode(), nil)
		if err != nil {
			continue
		}
		if x := r.Header.Get("Range"); x != "" && !cover {
			req.Header.Set("Range", x)
		}
		res, err := (&http.Client{Transport: toFriends.Transport}).Do(req)
		if err != nil {
			continue
		}
		defer res.Body.Close()
		if res.StatusCode >= 400 {
			w.WriteHeader(res.StatusCode)
			return
		}
		mod, _ := strconv.ParseInt(res.Header.Get("X-Europa-Mod"), 10, 64)
		if cover {
			w.Header().Set("Content-Type", "image/jpeg")
			io.Copy(w, cipher.StreamReader{S: stream(l.key, id+" cover", mod, 0), R: io.LimitReader(res.Body, 8<<20)})
			return
		}
		kind := res.Header.Get("X-Europa-Type")
		if !strings.HasPrefix(kind, "audio/") {
			kind = "audio/mpeg"
		}
		from := int64(0)
		if s, ok := strings.CutPrefix(res.Header.Get("Content-Range"), "bytes "); ok {
			fmt.Sscanf(s, "%d-", &from)
			w.Header().Set("Content-Range", "bytes "+s)
		}
		w.Header().Set("Content-Type", kind)
		w.Header().Set("Accept-Ranges", "bytes")
		w.Header().Set("Content-Length", res.Header.Get("Content-Length"))
		w.WriteHeader(res.StatusCode)
		io.Copy(w, cipher.StreamReader{S: stream(l.key, id, mod, from), R: res.Body})
		return
	}
	fail(w, 502, "Your friend's music can't be reached. They need to have sharing turned on.")
}

// ---- links

type invite struct {
	Name string   `json:"n"`
	Pub  []byte   `json:"p"`
	URLs []string `json:"u"`
	Code string   `json:"c"`
}

const linkStart = "europa-friend:"

func (f *Friends) invite() (string, error) {
	u := f.urls()
	if len(u) == 0 {
		return "", errors.New("Turn on sharing first, under Phone. Your friend's Europa needs a way to reach yours.")
	}
	v := invite{f.name(), f.priv.PublicKey().Bytes(), u, newID(15)}
	f.mu.Lock()
	for k, until := range f.Invites {
		if time.Now().After(until) {
			delete(f.Invites, k)
		}
	}
	f.Invites[v.Code] = time.Now().Add(7 * 24 * time.Hour)
	err := f.keep()
	f.mu.Unlock()
	b, _ := json.Marshal(v)
	return linkStart + base64.RawURLEncoding.EncodeToString(b), err
}

func (f *Friends) accept(s string) (string, error) {
	_, s, ok := strings.Cut(strings.Join(strings.Fields(s), ""), linkStart)
	b, err := base64.RawURLEncoding.DecodeString(s)
	var v invite
	if !ok || err != nil || json.Unmarshal(b, &v) != nil || len(v.Pub) != 32 {
		return "", errors.New("That isn't a whole friend link. It starts with “europa-friend:”. Copy all of it.")
	}
	id := idOf(v.Pub)
	if id == f.myID() {
		return "", errors.New("That's your own link. Send it to your friend.")
	}
	f.mu.Lock()
	known := f.find(id) >= 0
	f.mu.Unlock()
	if known {
		return "", errors.New("You're friends already.")
	}
	key, err := f.keyWith(v.Pub)
	if err != nil {
		return "", errors.New("That link is damaged.")
	}
	refused := false
	for _, u := range goodURLs(v.URLs) {
		if !knock(u) {
			continue
		}
		t := f.base(id)
		t.Code = v.Code
		got, err := f.post(key, u, t)
		if err != nil {
			refused = refused || strings.HasPrefix(err.Error(), "403")
			continue
		}
		x := &friend{ID: id, Pub: v.Pub, Name: clip(got.Name, 40), URLs: goodURLs(v.URLs), Added: time.Now()}
		f.mu.Lock()
		f.Friends = append(f.Friends, x)
		f.connect(x)
		f.lines[id].good = u
		err = f.keep()
		f.mu.Unlock()
		f.took(id, got)
		return x.Name, err
	}
	if refused {
		return "", errors.New("That link was used already, or it's older than a week. Ask for a new one.")
	}
	return "", errors.New("Your friend's Europa can't be reached. It has to be open, and your computer needs a way to theirs. With Tailscale it isn't enough that you both have it: your friend also has to share their computer with you, on Tailscale's page under Machines. Or try it the other way round: share your computer with them, and send them a link of yours.")
}

// ---- for our own window and phones

const notMet = "Their profile shows up here once you've both been online at the same time."

func (f *Friends) list() *friendList {
	rows := []friendRow{}
	f.mu.Lock()
	for _, x := range f.Friends {
		l := f.lines[x.ID]
		o := friendRow{ID: x.ID, Name: x.Name, Seen: x.Seen.Unix(), Note: notMet}
		if l != nil {
			o.Rev = l.rev
			if o.Online = f.online(l); o.Online {
				o.Now, o.Note = l.now, ""
				if len(x.URLs) == 0 && !l.gives {
					o.Note = "Their Europa is too old to send its profile to yours. It works once they have version 1.1.4 or newer (it's at the bottom of their Settings), or once they turn on sharing under Phone."
				}
			}
		}
		rows = append(rows, o)
	}
	shared := []string{}
	for k := range f.Shared {
		shared = append(shared, k)
	}
	f.mu.Unlock()
	slices.SortFunc(rows, func(a, b friendRow) int {
		if a.Online != b.Online {
			if a.Online {
				return -1
			}
			return 1
		}
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	m := f.mine("")
	f.mu.Lock()
	m.Address = f.Me.Address
	f.mu.Unlock()
	return &friendList{ID: f.myID(), Me: m, Account: f.name(), Friends: rows, Shared: shared, Sharing: f.app.share.state().On}
}

func (f *Friends) api(w http.ResponseWriter, r *http.Request, what string, window bool) bool {
	if !window && f.mirrorAPI(w, r, what) {
		return true
	}
	q := r.URL.Query()
	id := q.Get("id")
	switch r.Method + " " + what {
	case "GET friends":
		reply(w, 200, f.list())
	case "GET friends/page":
		b := f.fetch(id, "page", "")
		var p page
		if len(b) == 0 || json.Unmarshal(b, &p) != nil {
			fail(w, 404, "This profile can't be reached right now.")
			return true
		}
		reply(w, 200, p)
	case "GET friends/pic":
		pic := q.Get("what")
		var b []byte
		if pic != "avatar" && pic != "banner" {
		} else if id == "me" {
			b, _ = os.ReadFile(f.picture(pic))
		} else {
			f.mu.Lock()
			known := f.find(id) >= 0
			f.mu.Unlock()
			if known {
				b = f.fetch(id, pic, q.Get("v"))
			}
		}
		if !bytes.HasPrefix(b, []byte("\xFF\xD8")) {
			w.WriteHeader(404)
			return true
		}
		w.Header().Set("Content-Type", "image/jpeg")
		w.Header().Set("Cache-Control", "private, max-age=86400")
		w.Write(b)
	default:
		return window && f.windowAPI(w, r, what)
	}
	return true
}

func (f *Friends) windowAPI(w http.ResponseWriter, r *http.Request, what string) bool {
	q := r.URL.Query()
	id := q.Get("id")
	switch r.Method + " " + what {
	case "POST friends/invite":
		s, err := f.invite()
		if err != nil {
			done(w, err)
			return true
		}
		reply(w, 200, map[string]string{"link": s})
	case "POST friends/add":
		var ask struct{ Link string }
		if err := read(r, &ask); err != nil {
			done(w, err)
			return true
		}
		name, err := f.accept(ask.Link)
		if err != nil {
			done(w, err)
			return true
		}
		reply(w, 200, map[string]string{"name": name})
	case "POST friends/remove":
		t := f.base(id)
		t.Leave = true
		f.reach(id, t) // if they can't be told now, their Europa isn't let in any more
		f.drop(id)
		done(w, nil)
	case "POST friends/profile":
		var p profile
		if err := read(r, &p); err != nil {
			done(w, err)
			return true
		}
		p.Address = strings.TrimRight(strings.TrimSpace(p.Address), "/")
		if p.Address != "" {
			if !strings.Contains(p.Address, "://") {
				p.Address = "http://" + p.Address
			}
			if g := goodURLs([]string{p.Address}); len(g) == 0 {
				fail(w, 400, "That address can't be used. It looks like http://my.name.com:47960.")
				return true
			}
		}
		f.mu.Lock()
		p.Name, p.About, p.Avatar, p.Banner = clip(p.Name, 40), clip(p.About, 500), f.Me.Avatar, f.Me.Banner
		f.Me = p
		err := f.keep()
		f.mu.Unlock()
		f.wake()
		done(w, err)
	case "POST friends/pic":
		done(w, f.setPicture(q.Get("what"), r.Body))
	case "POST friends/share":
		k := q.Get("kind") + ":" + q.Get("list")
		if id != "" {
			k += ":" + id
		}
		f.mu.Lock()
		if q.Get("on") == "1" {
			f.Shared[k] = true
		} else {
			delete(f.Shared, k)
		}
		err := f.keep()
		f.mu.Unlock()
		f.wake()
		go f.lookAgain()
		done(w, err)
	case "POST friends/sharing": // friends need a way in
		done(w, f.app.share.set(true, 0))
	case "POST friends/take":
		out, err := f.takeList(id, q.Get("list"))
		if err != nil {
			done(w, err)
			return true
		}
		reply(w, 200, out)
	case "POST friends/say":
		var ask struct {
			To   []string
			Kind string
			Data json.RawMessage
		}
		if err := read(r, &ask); err != nil {
			done(w, err)
			return true
		}
		for _, x := range ask.To {
			go f.say(x, clip(ask.Kind, 20), ask.Data)
		}
		done(w, nil)
	case "POST friends/open": // which songs they may hear with us; none ends it
		var ask struct{ To, Songs []string }
		if err := read(r, &ask); err != nil {
			done(w, err)
			return true
		}
		f.mu.Lock()
		for k, l := range f.lines {
			clear(l.open)
			if slices.Contains(ask.To, k) {
				for _, s := range ask.Songs {
					l.open[s] = true
				}
			}
		}
		f.mu.Unlock()
		done(w, nil)
	case "GET friends/audio":
		f.hear(w, r, q.Get("f"), id, false)
	case "GET friends/cover":
		f.hear(w, r, q.Get("f"), id, true)
	case "POST friends/now":
		var n struct {
			Kind, Title, By, ID string
			Left                float64
			Note                bool // it comes from another Europa, and is worth remembering
		}
		if err := read(r, &n); err != nil {
			done(w, err)
			return true
		}
		var x *recent
		if n.Note && f.app.far.now().URL != "" && n.Title != "" && (n.Kind == "music" || n.Kind == "video" && videoID.MatchString(n.ID)) {
			x = &recent{n.Kind, item{Title: clip(n.Title, 200), By: clip(n.By, 200), At: time.Now().Unix()}}
			if n.Kind == "video" {
				x.ID = n.ID
			}
		}
		f.playing(n.Kind, clip(n.Title, 200), clip(n.By, 200), n.Left, x)
		done(w, nil)
	default:
		return false
	}
	return true
}

func (f *Friends) setPicture(what string, from io.Reader) error {
	w, h := 360, 360
	if what == "banner" {
		w, h = 1200, 400
	} else if what != "avatar" {
		return errors.New("There's no such picture.")
	}
	b, err := io.ReadAll(io.LimitReader(from, 30<<20))
	if err != nil {
		return err
	}
	version := ""
	if len(b) == 0 {
		os.Remove(f.picture(what))
	} else {
		bad := errors.New("That picture can't be read. Use a JPEG, PNG, GIF or WebP.")
		if c, _, err := image.DecodeConfig(bytes.NewReader(b)); err != nil || c.Width*c.Height > 80e6 {
			return bad
		}
		m, _, err := image.Decode(bytes.NewReader(b))
		if err != nil {
			return bad
		}
		r := m.Bounds() // the middle of it, in the right shape
		cw, ch := r.Dx(), r.Dx()*h/w
		if ch > r.Dy() {
			cw, ch = r.Dy()*w/h, r.Dy()
		}
		o := image.Pt(r.Min.X+(r.Dx()-cw)/2, r.Min.Y+(r.Dy()-ch)/2)
		d := image.NewRGBA(image.Rect(0, 0, w, h))
		draw.Draw(d, d.Bounds(), image.Black, image.Point{}, draw.Src)
		draw.CatmullRom.Scale(d, d.Bounds(), m, image.Rect(o.X, o.Y, o.X+cw, o.Y+ch), draw.Over, nil)
		var out bytes.Buffer
		if err := jpeg.Encode(&out, d, &jpeg.Options{Quality: 87}); err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(f.picture(what)), 0o700); err != nil {
			return err
		}
		if err := swapIn(f.picture(what), out.Bytes()); err != nil {
			return errors.New("The picture couldn't be saved. " + err.Error())
		}
		s := sha256.Sum256(out.Bytes())
		version = hex.EncodeToString(s[:5])
	}
	f.mu.Lock()
	if what == "avatar" {
		f.Me.Avatar = version
	} else {
		f.Me.Banner = version
	}
	err = f.keep()
	f.mu.Unlock()
	f.wake()
	f.app.tell("friends", nil)
	return err
}

type takenList struct {
	Kind    string `json:"kind"`
	ID      string `json:"id"`
	Name    string `json:"name"`
	Have    int    `json:"have"`
	Missing int    `json:"missing"`
}

func plainWords(s string) string {
	return strings.Join(strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r > 127)
	}), " ")
}

// takeList copies a friend's playlist. Videos come along, since they're on YouTube; of songs, the ones
// that are in our own library.
func (f *Friends) takeList(id, list string) (out takenList, err error) {
	var p page
	json.Unmarshal(f.fetch(id, "page", ""), &p)
	i := slices.IndexFunc(p.Lists, func(l sharedList) bool { return l.ID == list })
	if i < 0 {
		return out, errors.New("That playlist isn't shared any more.")
	}
	l := p.Lists[i]
	out = takenList{Kind: l.Kind, Name: l.Name}
	if l.Kind == "video" {
		v := f.app.videos
		v.mu.Lock()
		defer v.mu.Unlock()
		n := Playlist{ID: newID(8), Name: clip(l.Name, 200), Tracks: []string{}}
		for _, x := range l.Items {
			if !videoID.MatchString(x.ID) {
				continue
			}
			if v.at(x.ID) < 0 {
				v.Videos = append(v.Videos, video{ID: x.ID, Title: clip(x.Title, 300), By: clip(x.By, 200), Added: time.Now().Unix()})
			}
			n.Tracks = append(n.Tracks, x.ID)
		}
		v.Lists = append(v.Lists, n)
		out.ID, out.Have = n.ID, len(n.Tracks)
		return out, v.keep()
	}
	if f.app.far.now().URL != "" {
		return f.takeFar(l, out)
	}
	lib := f.app.lib
	lib.mu.Lock()
	songs := slices.Collect(maps.Values(lib.tracks))
	lib.mu.Unlock()
	n := Playlist{Name: l.Name}
	if n.Tracks, out.Missing = matching(songs, l.Items); len(n.Tracks) == 0 {
		return out, errNoneHere
	}
	out.Have = len(n.Tracks)
	n, err = f.app.lists.save(n)
	out.ID = n.ID
	f.app.tell("playlists", nil)
	return out, err
}

var errNoneHere = errors.New("None of these songs are in your library. You can still hear them by listening together.")

// matching finds a friend's songs among ours.
func matching(songs []*Track, want []item) (ids []string, missing int) {
	have := map[string][]*Track{}
	for _, t := range songs {
		k := plainWords(t.Title)
		have[k] = append(have[k], t)
	}
	for _, x := range want {
		best := ""
		for _, t := range have[plainWords(x.Title)] {
			d := t.Length - x.Len
			if plainWords(t.by()) == plainWords(x.By) && (x.Len == 0 || t.Length == 0 || d < 12 && d > -12) {
				best = t.ID
				break
			}
		}
		if best == "" {
			missing++
		} else {
			ids = append(ids, best)
		}
	}
	return
}
