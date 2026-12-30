package main

// One Europa for all of someone's own devices. A server (or any computer that shares) is their home: it has
// their name, friends, podcasts, radio stations and videos, and every device of theirs uses those. A device
// becomes one of theirs with the code for own devices (share.go). It keeps a copy, so that podcasts, stations
// and videos also work while the home can't be reached.

import (
	"bytes"
	"cmp"
	"context"
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

type wholeShow struct {
	show
	All []episode `json:"episodes"`
}

// belongings is what's the same on all of someone's devices.
type belongings struct {
	Videos   videoFile           `json:"videos"`
	Stations []station           `json:"stations"`
	Shows    []wholeShow         `json:"shows"`
	Progress map[string]progress `json:"progress"` // in podcasts
	Friends  *mirror             `json:"friends,omitempty"`
	Me       *sealed             `json:"me,omitempty"` // who they are to their friends: only when that moves
	Mark     string              `json:"mark,omitempty"`
}

// identity is who someone is to their friends. Whoever has it is them, so it's sealed on its way.
type identity struct {
	File  friendsFile       `json:"file"`
	Pics  map[string][]byte `json:"pics"`
	Doors []string          `json:"doors"`
}

type homeFacts struct {
	Version string `json:"version"`
	Name    string `json:"name"`
	Home    bool   `json:"home"` // a computer's friends moved in already
	Friends int    `json:"friends"`
	Pub     []byte `json:"pub"`
	Owner   string `json:"owner"` // the name its friends know
}

func (a *App) belongings() belongings {
	b := belongings{Shows: []wholeShow{}, Progress: map[string]progress{}}
	a.videos.mu.Lock()
	b.Videos = videoFile{slices.Clone(a.videos.Videos), slices.Clone(a.videos.Lists)}
	a.videos.mu.Unlock()
	a.radio.mu.Lock()
	b.Stations = slices.Clone(a.radio.stations)
	a.radio.mu.Unlock()
	a.pods.mu.Lock()
	defer a.pods.mu.Unlock()
	for _, s := range a.pods.shows {
		b.Shows = append(b.Shows, wholeShow{*s, s.Episodes})
	}
	for k, v := range a.pods.heard {
		if strings.HasPrefix(k, "p_") {
			b.Progress[k] = v
		}
	}
	return b
}

// take adds what a device brings along to what's here. Nothing that's here is lost.
func (a *App) take(b belongings) error {
	v := a.videos
	v.mu.Lock()
	for _, x := range b.Videos.Videos {
		if i := v.at(x.ID); !videoID.MatchString(x.ID) {
		} else if i < 0 {
			v.Videos = append(v.Videos, x)
		} else if x.Seen > v.Videos[i].Seen {
			v.Videos[i].Seen, v.Videos[i].Pos, v.Videos[i].Len = x.Seen, x.Pos, x.Len
		}
	}
	for _, l := range b.Videos.Lists {
		if !slices.ContainsFunc(v.Lists, func(y Playlist) bool { return y.ID == l.ID }) {
			v.Lists = append(v.Lists, l)
		}
	}
	err := v.keep()
	v.mu.Unlock()
	r := a.radio
	r.mu.Lock()
	for _, x := range b.Stations {
		if !slices.ContainsFunc(r.stations, func(y station) bool { return y.ID == x.ID || y.URL == x.URL }) {
			r.stations = append(r.stations, x)
		}
	}
	err = errors.Join(err, save(a.dir, "radio", r.stations))
	r.mu.Unlock()
	p := a.pods
	p.mu.Lock()
	for _, x := range b.Shows {
		if !podcastID.MatchString(x.ID) || slices.ContainsFunc(p.shows, func(y *show) bool { return y.ID == x.ID }) {
			continue
		}
		s := x.show
		s.Episodes = x.All
		p.shows = append(slices.Clone(p.shows), &s)
		err = errors.Join(err, save(p.dir(), s.ID, s.Episodes))
	}
	for k, x := range b.Progress { // the clocks of two devices are never quite the same
		if was, ok := p.heard[k]; strings.HasPrefix(k, "p_") && len(k) < 40 && (!ok || x.At > was.At-120) {
			p.heard[k] = x
		}
	}
	err = errors.Join(err, saveKept(a.dir, "podcasts", p.shows), save(a.dir, "progress", p.heard))
	p.mu.Unlock()
	return err
}

// ---- the home's side

func (a *App) homeAPI(w http.ResponseWriter, r *http.Request, what string) bool {
	switch r.Method + " " + what {
	case "GET me":
		f := a.friends
		name, _ := os.Hostname()
		f.mu.Lock()
		o := homeFacts{appVersion, name, f.Home, len(f.Friends), f.priv.PublicKey().Bytes(), f.Me.Name}
		f.mu.Unlock()
		reply(w, 200, o)
	case "GET me/copy":
		b := a.belongings()
		b.Friends = a.friends.portrait()
		j, _ := json.Marshal(b)
		h := sha256.Sum256(j)
		b.Mark = hex.EncodeToString(h[:8])
		if r.URL.Query().Get("have") == b.Mark {
			b = belongings{Mark: b.Mark}
		}
		reply(w, 200, b)
	case "POST me/take":
		var b belongings
		if json.NewDecoder(io.LimitReader(r.Body, 200<<20)).Decode(&b) != nil {
			fail(w, 400, "Europa didn't understand that.")
			return true
		}
		moved := false
		err := a.take(b)
		if err == nil && b.Me != nil {
			moved, err = a.friends.moveIn(*b.Me)
		}
		if err != nil {
			fail(w, 500, "Your things couldn't be saved there. "+err.Error())
			return true
		}
		for _, n := range []string{"videos", "podcasts", "radio", "friends"} {
			if n != "friends" || b.Me != nil {
				a.tell(n, nil)
			}
		}
		reply(w, 200, map[string]bool{"moved": moved})
	case "POST me/progress": // how far podcasts were heard on a device
		var heard map[string]progress
		if err := read(r, &heard); err != nil {
			done(w, err)
			return true
		}
		p := a.pods
		p.mu.Lock()
		for k, x := range heard {
			if was, ok := p.heard[k]; strings.HasPrefix(k, "p_") && len(k) < 40 && (!ok || x.At > was.At-120) {
				p.heard[k] = x
			}
		}
		err := save(a.dir, "progress", p.heard)
		p.mu.Unlock()
		done(w, err)
	default:
		return false
	}
	return true
}

// ownFriends lets someone's own device do what this computer's window can with their friends.
func (f *Friends) ownFriends(w http.ResponseWriter, r *http.Request, what string) bool {
	if f.copied() != nil { // they still live with another computer
		if !f.mirrorAPI(w, r, what) {
			fail(w, 409, "Your friends list still belongs to another computer. In Europa there, open Settings and choose “Use it for everything”.")
		}
		return true
	}
	return f.api(w, r, what, true)
}

// portrait is the friends list as a device keeps it for when this Europa can't be reached.
func (f *Friends) portrait() *mirror {
	m := &mirror{List: f.list(), Pages: map[string]json.RawMessage{}}
	if c := f.copied(); c != nil {
		m = c
		l := *c.List
		m.List = &l
	} else {
		for _, x := range m.List.Friends {
			if b, err := os.ReadFile(filepath.Join(f.app.dir, "friends", x.ID+"-page")); err == nil && json.Valid(b) {
				m.Pages[x.ID] = b
			}
		}
	}
	m.At, m.List.Friends = time.Time{}, slices.Clone(m.List.Friends)
	for i := range m.List.Friends { // who's there right now isn't worth a new copy each time
		m.List.Friends[i].Online, m.List.Friends[i].Now = false, nil
		m.List.Friends[i].Seen -= m.List.Friends[i].Seen % 3600
	}
	slices.SortFunc(m.List.Friends, func(a, b friendRow) int { return cmp.Compare(a.ID, b.ID) })
	slices.Sort(m.List.Shared)
	return m
}

func boxKey(priv *ecdh.PrivateKey, pub []byte) ([]byte, error) {
	p, err := ecdh.X25519().NewPublicKey(pub)
	if err != nil {
		return nil, err
	}
	s, err := priv.ECDH(p)
	if err != nil {
		return nil, err
	}
	return hkdf.Key(sha256.New, s, nil, "europa moving 1", 32)
}

func box(id identity, to []byte) (*sealed, error) {
	once, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	key, err := boxKey(once, to)
	if err != nil {
		return nil, err
	}
	b, err := json.Marshal(id)
	s := &sealed{Pub: once.PublicKey().Bytes(), Nonce: make([]byte, 12)}
	rand.Read(s.Nonce)
	s.Box = gcm(key).Seal(nil, s.Nonce, b, s.Pub)
	return s, err
}

// moveIn makes this Europa the one a computer's friends know, but only when nobody lives here yet: a name or
// friends that are here are never replaced.
func (f *Friends) moveIn(s sealed) (bool, error) {
	key, err := boxKey(f.priv, s.Pub)
	if err != nil || len(s.Nonce) != 12 {
		return false, errors.New("It arrived damaged.")
	}
	b, err := gcm(key).Open(nil, s.Nonce, s.Box, s.Pub)
	var id identity
	if err != nil || json.Unmarshal(b, &id) != nil {
		return false, errors.New("It arrived damaged.")
	}
	priv, err := ecdh.X25519().NewPrivateKey(id.File.Key)
	if err != nil {
		return false, errors.New("It arrived damaged.")
	}
	f.mu.Lock()
	home, same := f.Home || len(f.Friends) > 0 || f.Me.Name != "", bytes.Equal(f.Key, id.File.Key)
	f.mu.Unlock()
	if home || same {
		return same, nil
	}
	n := id.File
	lists := f.app.lists.all()
	n.FarLists = slices.DeleteFunc(n.FarLists, func(l farList) bool { // these were this Europa's own
		return slices.ContainsFunc(lists, func(p Playlist) bool { return p.ID == l.ID })
	})
	n.Home, n.Doors = true, goodURLs(id.Doors)
	for _, what := range []string{"avatar", "banner"} {
		if b := id.Pics[what]; bytes.HasPrefix(b, []byte("\xFF\xD8")) {
			if err := os.MkdirAll(filepath.Dir(f.picture(what)), 0o700); err != nil {
				return false, err
			}
			if err := swapIn(f.picture(what), b); err != nil {
				return false, err
			}
		}
	}
	if err := f.replace(n, priv); err != nil {
		return false, err
	}
	f.copyMu.Lock()
	f.copy = mirror{}
	save(f.app.dir, "mirror", f.copy)
	f.copyMu.Unlock()
	return true, nil
}

// replace puts another list and key in place of this one's, after keeping these in a file.
func (f *Friends) replace(n friendsFile, priv *ecdh.PrivateKey) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.Friends) > 0 || f.Me.Name != "" {
		if err := save(f.app.dir, "friends before "+time.Now().Format("2006-01-02 150405"), f.friendsFile); err != nil {
			return err
		}
	}
	was, wasPriv := f.friendsFile, f.priv
	n.Key, n.Me.Address = priv.Bytes(), f.Me.Address
	if n.Invites == nil {
		n.Invites = map[string]time.Time{}
	}
	if n.Shared == nil {
		n.Shared = map[string]bool{}
	}
	f.friendsFile, f.priv = n, priv
	if err := f.keep(); err != nil {
		f.friendsFile, f.priv = was, wasPriv
		return err
	}
	for _, l := range f.lines {
		close(l.cancel)
	}
	f.lines, f.pages = map[string]*line{}, map[string][]byte{}
	for _, x := range f.Friends {
		f.connect(x)
	}
	return nil
}

// ---- the device's side

// home is the Europa that has this person's name, friends, podcasts, stations and videos; empty when that's this one.
func (f *Far) home() connection {
	if c := f.known(); c.URL != "" && c.Full && c.All {
		return c
	}
	return connection{}
}

type farTrouble struct {
	code int
	msg  string
}

func (e farTrouble) Error() string { return e.msg }

var errOldHome = errors.New("That Europa is too old for this. Update it to version 1.3.0 or newer first.")

func (f *Far) facts(c connection) (h homeFacts, err error) {
	err = f.callTo(c, "GET", "me", nil, &h)
	var t farTrouble
	if errors.As(err, &t) && t.code == 404 {
		err = errOldHome
	}
	if err == nil && bytes.Equal(h.Pub, f.app.friends.pub()) {
		err = errors.New("That's this same Europa.")
	}
	return
}

func (f *Friends) pub() []byte { f.mu.Lock(); defer f.mu.Unlock(); return f.priv.PublicKey().Bytes() }

// everything makes the Europa this one is connected to the home of all that's personal, and brings along what's here.
func (f *Far) everything(c connection, friends bool) error {
	if c.URL == "" || !c.Full {
		return errors.New("Connect with a code for your own devices first.")
	}
	h, err := f.facts(c)
	if err != nil {
		return err
	}
	b := f.app.belongings()
	if friends && !h.Home && h.Friends == 0 && h.Owner == "" { // whoever lives there already stays
		if b.Me, err = box(f.app.friends.pack(), h.Pub); err != nil {
			return err
		}
	}
	if err := f.callTo(c, "POST", "me/take", b, nil); err != nil {
		return err
	}
	c.All = true
	return f.become(c)
}

// pack is all that makes this Europa the one its friends know.
func (f *Friends) pack() identity {
	id := identity{Pics: map[string][]byte{}, Doors: f.urls()}
	lists := f.app.lists.all()
	f.mu.Lock()
	id.File = f.friendsFile
	id.File.Friends = slices.Clone(f.Friends)
	id.File.Invites, id.File.Shared, id.File.FarLists = maps.Clone(f.Invites), maps.Clone(f.Shared), slices.Clone(f.FarLists)
	id.Doors = append(id.Doors, f.Doors...)
	f.mu.Unlock()
	for _, p := range lists { // shared playlists of this computer's own music go along as they are now
		if !slices.ContainsFunc(slices.Collect(maps.Keys(id.File.Shared)), func(k string) bool { return k == "music:"+p.ID || strings.HasPrefix(k, "music:"+p.ID+":") }) {
			continue
		}
		l := farList{sharedList{ID: p.ID, Kind: "music", Name: p.Name, Items: []item{}}, "moved"}
		for _, x := range p.Tracks {
			if t, ok := f.app.lib.get(x); ok {
				l.Items = append(l.Items, item{Title: t.Title, By: t.by(), Len: t.Length})
			}
		}
		id.File.FarLists = append(id.File.FarLists, l)
	}
	for _, what := range []string{"avatar", "banner"} {
		if b, err := os.ReadFile(f.picture(what)); err == nil {
			id.Pics[what] = b
		}
	}
	return id
}

// retire is for a device whose friends are at home now: two that both say they're the same person would get in each other's way.
func (f *Friends) retire() {
	f.mu.Lock()
	empty := len(f.Friends) == 0 && f.Me.Name == "" && len(f.Shared) == 0
	f.mu.Unlock()
	if empty {
		return
	}
	if priv, err := ecdh.X25519().GenerateKey(rand.Reader); err == nil {
		f.replace(friendsFile{}, priv)
	}
}

// away says that the home didn't answer a moment ago, so that nobody waits for it each time.
func (f *Far) away() bool { f.mu.Lock(); defer f.mu.Unlock(); return time.Now().Before(f.gone) }

func (f *Far) missed(yes bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.gone = (time.Time{}); yes {
		f.gone = time.Now().Add(15 * time.Second)
	}
}

func (f *Far) pullLater() { go f.pull(false) }

// pull brings this device's copy up to date.
func (f *Far) pull(now bool) {
	c := f.home()
	if c.URL == "" || f.away() && !now {
		return
	}
	f.pullMu.Lock()
	defer f.pullMu.Unlock()
	f.flush(c)
	var b belongings
	err := f.callTo(c, "GET", "me/copy?have="+f.mark, nil, &b)
	f.missed(errors.Is(err, errFar))
	if err != nil || f.home() != c {
		return
	}
	f.pulled = time.Now()
	if b.Mark == f.mark {
		return
	}
	f.mark = b.Mark
	f.app.become(b)
	if b.Friends != nil && b.Friends.List != nil {
		f.app.friends.keepCopy(f, c, *b.Friends)
	}
}

// become makes this device's own lists the same as at home.
func (a *App) become(b belongings) {
	differ := func(x, y any) bool { p, _ := json.Marshal(x); q, _ := json.Marshal(y); return !bytes.Equal(p, q) }
	v := a.videos
	v.mu.Lock()
	films := differ(v.videoFile, b.Videos)
	if films {
		v.videoFile = b.Videos
		saveKept(a.dir, "videos", v.videoFile)
	}
	v.mu.Unlock()
	r := a.radio
	r.mu.Lock()
	radio := differ(r.stations, b.Stations)
	if radio {
		r.stations = b.Stations
		save(a.dir, "radio", r.stations)
	}
	r.mu.Unlock()
	p := a.pods
	p.mu.Lock()
	shows, pods := []*show{}, len(p.shows) != len(b.Shows)
	for _, x := range b.Shows {
		if !podcastID.MatchString(x.ID) {
			continue
		}
		s := x.show
		s.Episodes = x.All
		i := slices.IndexFunc(p.shows, func(y *show) bool { return y.ID == s.ID })
		if i < 0 || differ(p.shows[i].Episodes, s.Episodes) {
			save(p.dir(), s.ID, s.Episodes)
			pods = true
		} else if differ(p.shows[i], s) {
			pods = true
		}
		shows = append(shows, &s)
	}
	p.shows = shows
	for k := range p.heard {
		if _, ok := b.Progress[k]; !ok && strings.HasPrefix(k, "p_") && !a.far.isPending(k) {
			delete(p.heard, k)
		}
	}
	for k, x := range b.Progress {
		if !a.far.isPending(k) {
			p.heard[k] = x
		}
	}
	if pods {
		saveKept(a.dir, "podcasts", p.shows)
	}
	save(a.dir, "progress", p.heard)
	p.mu.Unlock()
	for n, yes := range map[string]bool{"videos": films, "radio": radio, "podcasts": pods} {
		if yes {
			a.send(event{n, nil})
		}
	}
}

// keepCopy keeps the friends list, with its pictures, for when the home is away.
func (f *Friends) keepCopy(far *Far, c connection, m mirror) {
	f.copyMu.Lock()
	f.copy = m
	save(f.app.dir, "mirror", m)
	f.copyMu.Unlock()
	if os.MkdirAll(f.mirrorDir(), 0o700) != nil {
		return
	}
	for _, k := range picsOf(&m) {
		file, p := filepath.Join(f.mirrorDir(), k+".jpg"), strings.Split(k, "-")
		if _, err := os.Stat(file); err == nil || !mirrorPic.MatchString(k) {
			continue
		}
		ctx, stop := context.WithTimeout(context.Background(), 15*time.Second)
		if res, err := far.ask(ctx, c, "GET", "friends/pic?id="+p[0]+"&what="+p[1]+"&v="+p[2], nil); err == nil {
			if b, err := io.ReadAll(io.LimitReader(res.Body, 4<<20)); err == nil && res.StatusCode == 200 && bytes.HasPrefix(b, []byte("\xFF\xD8")) {
				swapIn(file, b)
			}
			res.Body.Close()
		}
		stop()
	}
}

func (f *Far) isPending(id string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	_, ok := f.pending[id]
	return ok
}

// heard passes on how far an episode was heard here, now or when the home is back.
func (f *Far) heardTo(id string, p progress) {
	f.mu.Lock()
	if f.pending == nil {
		f.pending = map[string]progress{}
	}
	f.pending[id] = p
	save(f.app.dir, "progress-later", f.pending)
	f.mu.Unlock()
	go func() {
		if f.away() {
			return
		}
		f.pullMu.Lock()
		defer f.pullMu.Unlock()
		f.flush(f.home())
	}()
}

func (f *Far) flush(c connection) { // f.pullMu is held
	f.mu.Lock()
	out := maps.Clone(f.pending)
	f.mu.Unlock()
	if len(out) == 0 || c.URL == "" {
		return
	}
	err := f.callTo(c, "POST", "me/progress", out, nil)
	f.missed(errors.Is(err, errFar))
	if err != nil {
		return
	}
	f.mu.Lock()
	for k, p := range out {
		if f.pending[k] == p {
			delete(f.pending, k)
		}
	}
	save(f.app.dir, "progress-later", f.pending)
	f.mu.Unlock()
}

// atHome answers what's personal while this device has a home. What's only looked at comes from the copy, which
// is there at once and also without a connection; every change is made at home.
func (f *Far) atHome(w http.ResponseWriter, r *http.Request, h connection, what string) bool {
	first, _, _ := strings.Cut(what, "/")
	if r.Method == "GET" {
		switch what {
		case "friends", "friends/page", "friends/pic":
			copied := func(w http.ResponseWriter, r *http.Request) {
				if !f.app.friends.mirrorAPI(w, r, what) {
					fail(w, 503, "Your home Europa can't be reached now.")
				}
			}
			if f.away() {
				copied(w, r)
			} else {
				f.passOr(w, r, h, what, nil, copied)
			}
			return true
		case "friends/audio", "friends/cover":
			f.pass(w, r, h, what)
			return true
		}
		if first == "podcasts" || first == "videos" || first == "radio" {
			f.mu.Lock()
			old := time.Since(f.pulled) > time.Minute
			f.mu.Unlock()
			if old {
				f.pullLater()
			}
		}
		return false
	}
	if what == "videos/open" || first != "friends" && first != "podcasts" && first != "videos" && first != "radio" {
		return false
	}
	after := func() { f.pull(true) }
	if what == "videos/seen" {
		after = f.pullLater
	} else if first == "friends" {
		after = nil
		if what != "friends/say" && what != "friends/now" && what != "friends/open" {
			after = f.pullLater
		}
	}
	f.passOr(w, r, h, what, after, func(w http.ResponseWriter, _ *http.Request) {
		fail(w, 503, "Your home Europa can't be reached, so nothing was changed. Is its computer on?")
	})
	return true
}

// passFriend hands on what friends say to this computer: they knew it before its owner's friends moved home.
func (f *Far) passFriend(w http.ResponseWriter, r *http.Request, h connection) {
	to, err := url.Parse(h.URL)
	if err != nil || r.Header.Get("X-Europa-Passed") != "" {
		w.WriteHeader(404)
		return
	}
	(&httputil.ReverseProxy{Transport: f.http, FlushInterval: -1, Rewrite: func(p *httputil.ProxyRequest) {
		p.Out.URL.Scheme, p.Out.URL.Host, p.Out.Host = to.Scheme, to.Host, to.Host
		p.Out.Header.Del("Authorization")
		p.Out.Header.Del("Cookie")
		p.Out.Header.Set("X-Europa-Passed", "1")
	}, ErrorHandler: func(w http.ResponseWriter, _ *http.Request, _ error) { w.WriteHeader(502) }}).ServeHTTP(w, r)
}
