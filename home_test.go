package main

import (
	"bytes"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func until(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for range 100 {
		if ok() {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("never happened:", what)
}

// A computer with friends and podcasts makes the server the home of it all, and a phone joins.
func TestOneHome(t *testing.T) {
	pc, cpc, _ := start(t)
	friend, cf, _ := start(t)
	home, _, _ := start(t)
	phone, cph, _ := start(t)
	var srv []*httptest.Server
	for i, x := range []*App{pc, friend, home} {
		s := httptest.NewServer(http.HandlerFunc(x.share.serve))
		t.Cleanup(func() { s.CloseClientConnections(); s.Close() })
		srv = append(srv, s)
		x.share.mu.Lock()
		x.share.On = true
		x.share.mu.Unlock()
		x.friends.mu.Lock()
		x.friends.Me.Address, x.friends.Me.Name = s.URL, []string{"Wren", "Theo", ""}[i]
		x.friends.mu.Unlock()
	}
	var pic bytes.Buffer
	png.Encode(&pic, image.NewGray(image.Rect(0, 0, 300, 300)))
	cpc.do("POST", "friends/pic?what=avatar", pic.Bytes(), nil)
	var link struct{ Link string }
	cpc.do("POST", "friends/invite", nil, &link)
	if s := cf.do("POST", "friends/add", map[string]string{"link": link.Link}, nil); s != 200 {
		t.Fatal(s)
	}
	wren := pc.friends.myID()
	cpc.do("POST", "friends/invite", nil, &link) // still open when everything moves
	id := shortID("feed")
	ep := episode{ID: "p_" + shortID("one"), Title: "One", URL: "http://127.0.0.1:1/x.mp3", Len: 100}
	pc.pods.shows = []*show{{ID: id, Title: "Moons", URL: "http://127.0.0.1:1/feed", Checked: time.Now(), Episodes: []episode{ep}}}
	pc.pods.at(ep.ID, 40, 100)
	pc.videos.Videos = []video{{ID: "aaaaaaaaaaa", Title: "Ice"}}
	pc.radio.stations = []station{{ID: "r_1", Name: "Sky", URL: "http://127.0.0.1:1/s"}}
	home.videos.Videos = []video{{ID: "bbbbbbbbbbb", Title: "Was there"}}

	// an ordinary code opens none of this
	if s := cpc.do("POST", "far/connect", map[string]string{"url": srv[2].URL, "code": home.share.newCode(false)}, nil); s != 200 {
		t.Fatal(s)
	}
	guest := client{t, srv[2].URL, &http.Client{}, pc.far.now().Key}
	for _, x := range []string{"me", "me/copy"} {
		if s := guest.do("GET", x, nil, nil); s != 404 {
			t.Error("a guest could see", x, s)
		}
	}
	for _, x := range []string{"me/take", "me/progress", "friends/invite", "friends/profile", "friends/say"} {
		if s := guest.do("POST", x, map[string]any{}, nil); s != 404 {
			t.Error("a guest could", x, s)
		}
	}
	if s := cpc.do("POST", "far/everything", nil, nil); s != 400 {
		t.Error("moved in as a guest", s)
	}
	if s := cpc.do("POST", "far/connect", map[string]string{"url": srv[2].URL, "code": home.share.newCode(true)}, nil); s != 200 {
		t.Fatal(s)
	}
	if s := cpc.do("POST", "far/everything", nil, nil); s != 200 {
		t.Fatal(s)
	}
	if home.friends.myID() != wren || pc.friends.myID() == wren || len(pc.friends.Friends) != 0 || len(home.friends.Friends) != 1 {
		t.Fatal("the friends didn't move", len(home.friends.Friends), len(pc.friends.Friends))
	}
	if l, _ := filepath.Glob(filepath.Join(pc.dir, "friends before *.json")); len(l) != 1 {
		t.Error("no copy of the old list was kept", l)
	}
	if len(home.videos.Videos) != 2 || len(home.radio.stations) != 1 || len(home.pods.shows) != 1 || home.pods.heard[ep.ID].Pos != 40 {
		t.Error("something stayed behind", home.videos.Videos, home.radio.stations, home.pods.shows)
	}
	until(t, "the computer has the home's videos", func() bool {
		pc.videos.mu.Lock()
		defer pc.videos.mu.Unlock()
		return len(pc.videos.Videos) == 2
	})
	// the friend goes on without noticing, also through the old address
	until(t, "the friend is there", func() bool {
		var l friendList
		cpc.do("GET", "friends", nil, &l)
		return l.Me.Name == "Wren" && l.Me.Avatar != "" && len(l.Friends) == 1 && l.Friends[0].Online && !l.Copy
	})
	friend.friends.mu.Lock()
	friend.friends.Friends[0].URLs, friend.friends.lines[wren].good = []string{srv[0].URL}, ""
	friend.friends.mu.Unlock()
	if _, err := friend.friends.reach(wren, friend.friends.base(wren)); err != nil {
		t.Error("the old address doesn't pass friends on:", err)
	}
	if s := (client{t, srv[1].URL, &http.Client{}, ""}).do("GET", "me", nil, nil); s != 401 {
		t.Error("anyone could ask", s)
	}

	// the phone: the app has the key and hands it to its engine
	phoneDir = phone.dir
	defer func() { phoneDir = "" }()
	phone.friends.Me.Name = "Phone"
	key, _, err := home.share.pair(home.share.newCode(true), "phone", false)
	if err != nil {
		t.Fatal(err)
	}
	phone.pods.shows = []*show{{ID: shortID("feed2"), Title: "Only on the phone", Checked: time.Now()}}
	if s := cph.do("POST", "far/adopt", map[string]string{"url": srv[2].URL, "key": key, "name": "home"}, nil); s != 200 {
		t.Fatal(s)
	}
	until(t, "the phone has everything", func() bool {
		phone.pods.mu.Lock()
		defer phone.pods.mu.Unlock()
		return len(phone.pods.shows) == 2 && phone.pods.heard[ep.ID].Pos == 40
	})
	var l friendList
	if cph.do("GET", "friends", nil, &l); l.Me.Name != "Wren" || l.ID != wren || len(l.Friends) != 1 {
		t.Errorf("the phone is someone else: %+v", l)
	}
	if s := cph.do("POST", "friends/profile", map[string]string{"name": "Wren of Ice"}, nil); s != 200 {
		t.Error(s)
	}
	if cpc.do("GET", "friends", nil, &l); l.Me.Name != "Wren of Ice" || l.Me.Avatar == "" {
		t.Error("the new name isn't on the computer", l.Me)
	}
	if s := cph.do("POST", "friends/invite", nil, &link); s != 200 || link.Link == "" {
		t.Error("the phone can't invite", s)
	}
	cph.do("POST", "videos/remove?id=bbbbbbbbbbb", nil, nil)
	phone.videos.mu.Lock()
	n := len(phone.videos.Videos)
	phone.videos.mu.Unlock()
	if n != 1 || len(home.videos.Videos) != 1 {
		t.Error("a change on the phone", n, len(home.videos.Videos))
	}
	cph.do("POST", "progress", map[string]any{"id": ep.ID, "pos": 60, "len": 100}, nil)
	until(t, "progress arrives at home", func() bool { home.pods.mu.Lock(); defer home.pods.mu.Unlock(); return home.pods.heard[ep.ID].Pos == 60 })

	// a second computer doesn't push the first one's friends out
	pc2, c2, _ := start(t)
	pc2.friends.Me.Name = "Second"
	c2.do("POST", "far/connect", map[string]string{"url": srv[2].URL, "code": home.share.newCode(true)}, nil)
	if s := c2.do("POST", "far/everything", nil, nil); s != 200 || home.friends.myID() != wren || len(home.friends.Friends) != 1 {
		t.Error("the second computer took over", s)
	}

	// the home goes away
	phone.far.pull(true)
	srv[2].CloseClientConnections()
	srv[2].Close()
	var pods struct{ Shows []map[string]any }
	if s := cph.do("GET", "podcasts", nil, &pods); s != 200 || len(pods.Shows) != 2 {
		t.Error("no podcasts without the home", s, pods)
	}
	l = friendList{}
	if s := cph.do("GET", "friends", nil, &l); s != 200 || l.Me.Name != "Wren of Ice" || len(l.Friends) != 1 || !l.Copy || !l.Away {
		t.Errorf("no friends list without the home %d %+v", s, l)
	}
	if s := cph.do("GET", "friends/pic?id=me&what=avatar&v="+l.Me.Avatar, nil, nil); s != 200 {
		t.Error("no picture", s)
	}
	if s := cph.do("POST", "friends/invite", nil, nil); s != 503 {
		t.Error(s)
	}
	cph.do("POST", "progress", map[string]any{"id": ep.ID, "pos": 80, "len": 100}, nil)
	var got map[string]progress
	if cph.do("GET", "progress", nil, &got); got[ep.ID].Pos != 80 || !phone.far.isPending(ep.ID) {
		t.Error("progress is lost while the home is away", got)
	}
	if again := openFar(phone); !again.isPending(ep.ID) || again.home().URL == "" {
		t.Error("forgotten after a restart")
	}
	// and comes back somewhere else
	back := httptest.NewServer(http.HandlerFunc(home.share.serve))
	t.Cleanup(func() { back.CloseClientConnections(); back.Close() })
	phone.far.mu.Lock()
	phone.far.URL = back.URL
	phone.far.mu.Unlock()
	phone.far.pull(true)
	if home.pods.mu.Lock(); home.pods.heard[ep.ID].Pos != 80 {
		t.Error("what was heard meanwhile didn't arrive")
	}
	home.pods.mu.Unlock()
	if phone.far.isPending(ep.ID) {
		t.Error("still waiting")
	}
	if s := cph.do("POST", "far/forget", nil, nil); s != 200 || len(phone.pods.shows) != 2 {
		t.Error("leaving took the podcasts away", s)
	}
	if _, err := os.Stat(filepath.Join(home.dir, "friends.json")); err != nil {
		t.Error(err)
	}
}

// Someone else's computer can't be taken over, and one that has a name and friends keeps them.
func TestSomeoneElsesHome(t *testing.T) {
	me, cme, _ := start(t)
	other, _, _ := start(t)
	me.friends.Me.Name, other.friends.Me.Name = "Wren", "Theo"
	srv := httptest.NewServer(http.HandlerFunc(other.share.serve))
	t.Cleanup(func() { srv.CloseClientConnections(); srv.Close() })
	was := other.friends.myID()
	connect := func(code string) {
		t.Helper()
		if s := cme.do("POST", "far/connect", map[string]string{"url": srv.URL, "code": code}, nil); s != 200 {
			t.Fatal(s)
		}
	}
	connect(other.share.codeFor(true, false)) // as computers were connected before 1.3.1
	var c struct{ Code string }
	cme.do("POST", "share/code?full=1", nil, &c)
	for i := range 2 {
		if s := cme.do("POST", "far/everything", nil, nil); s != 400 || me.friends.Me.Name != "Wren" || me.far.home().URL != "" {
			t.Fatal("took a computer that didn't agree", s)
		}
		if i == 0 {
			connect(c.Code) // a code it made there by itself doesn't help
		}
	}
	connect(other.share.newCode(true))
	if s := cme.do("POST", "far/everything", nil, nil); s != 200 || other.friends.myID() != was || other.friends.Me.Name != "Theo" {
		t.Error("the name that was there is gone", s, other.friends.Me.Name)
	}
}
