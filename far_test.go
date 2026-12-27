package main

import (
	"bufio"
	"bytes"
	"fmt"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestAnotherEuropa(t *testing.T) {
	b, bc, music := start(t) // the one with the music
	a, ac, _ := start(t)     // the window we sit at
	here := func() string { return fmt.Sprint(len(a.lib.dirs), len(a.lists.all())) }
	was := here()
	srv := httptest.NewServer(http.HandlerFunc(b.share.serve))
	defer srv.Close()
	type cfg struct {
		Settings map[string]any
		Far      *struct {
			URL  string
			Full bool
			Off  bool
		}
	}
	ac.do("POST", "settings", map[string]any{"volume": .5, "queue": []string{"own"}, "i": 0}, nil)

	if s := ac.do("POST", "far/connect", map[string]string{"url": srv.URL, "code": "AAAA-AAAA"}, nil); s != 400 {
		t.Fatal("wrong code", s)
	}
	// an ordinary code: what a phone can do, and no more
	if s := ac.do("POST", "far/connect", map[string]string{"url": srv.URL + "/", "code": b.share.newCode(false)}, nil); s != 200 {
		t.Fatal(s)
	}
	var v cfg
	ac.do("GET", "settings", nil, &v)
	if v.Far == nil || v.Far.Full || v.Settings["queue"] != nil || v.Settings["volume"] != .5 {
		t.Fatalf("%+v", v)
	}
	for _, x := range []string{"GET folders", "GET live", "GET share", "POST edit", "GET lastfm"} {
		m, w, _ := strings.Cut(x, " ")
		if w == "live" { // this one is the window's own
			continue
		}
		if s := ac.do(m, w, nil, nil); s != 404 {
			t.Error("with an ordinary code", x, s)
		}
	}
	// a code for another computer
	full := b.share.newCode(true)
	br := client{t, srv.URL, &http.Client{}, " "}
	if s := br.do("POST", "pair", map[string]any{"code": full, "cookie": true}, nil); s != 403 {
		t.Error("a browser got a computer's rights", s)
	}
	if s := ac.do("POST", "far/connect", map[string]string{"url": srv.URL, "code": full}, nil); s != 200 {
		t.Fatal(s)
	}
	key := a.far.now().Key
	br.key = ""
	req, _ := http.NewRequest("GET", srv.URL+"/api/folders", nil)
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	req.AddCookie(&http.Cookie{Name: "europa_key", Value: key})
	if r, _ := http.DefaultClient.Do(req); r.StatusCode != 404 {
		t.Error("full rights through a cookie", r.StatusCode)
	}

	// changes there arrive here
	req, _ = http.NewRequest("GET", ac.base+"/api/live", nil)
	line, err := ac.c.Do(req)
	if err != nil || line.StatusCode != 200 {
		t.Fatal(err)
	}
	defer line.Body.Close()
	heard := make(chan string, 50)
	go func() {
		for in := bufio.NewScanner(line.Body); in.Scan(); {
			if n, ok := strings.CutPrefix(in.Text(), "event: "); ok {
				heard <- n
			}
		}
	}()
	expect := func(want string) {
		t.Helper()
		for late := time.After(5 * time.Second); ; {
			select {
			case n := <-heard:
				if n == want {
					return
				}
			case <-late:
				t.Fatal("didn't hear", want)
			}
		}
	}
	for i := 0; ; i++ {
		b.mu.Lock()
		n, w := len(b.lines), len(b.windows)
		b.mu.Unlock()
		if w != 0 {
			t.Fatal("counted as a window there")
		}
		if n == 1 {
			break
		}
		if i > 50 {
			t.Fatal("no line")
		}
		time.Sleep(100 * time.Millisecond)
	}
	var l libraryPage
	ac.do("GET", "library", nil, &l)
	if len(l.Tracks) != 3 || b.lib.tracks[l.Tracks[0].ID] == nil {
		t.Fatal("not the other library", l)
	}
	id := l.Tracks[1].ID
	req, _ = http.NewRequest("GET", ac.base+"/api/audio?id="+id, nil)
	req.Header.Set("Range", "bytes=4-13")
	req.Header.Set("Origin", ac.base)
	r, _ := ac.c.Do(req)
	if r.StatusCode != 206 || r.ContentLength != 10 || len(r.Header["Cache-Control"]) != 1 || r.Header.Get("Content-Security-Policy") == "" || len(r.Header["X-Frame-Options"]) != 1 {
		t.Error("audio", r.StatusCode, r.Header)
	}
	r.Body.Close()
	bc.do("POST", "playlists/save", Playlist{Name: "There", Tracks: []string{id}}, nil)
	expect("playlists")
	ac.do("POST", "playlists/save", Playlist{Name: "From here", Tracks: []string{id}}, nil)
	if len(b.lists.all()) != 2 || here() != was {
		t.Error("the playlist went to the wrong place", len(b.lists.all()), here(), was)
	}
	a.tell("playlists", nil) // our own library's news stays quiet
	a.tell("update", nil)
	if n := <-heard; n != "playlists" {
		t.Error(n)
	}
	if n := <-heard; n != "update" {
		t.Error("our own library spoke:", n)
	}

	// folders are typed, songs can be edited, sharing can't be turned off from here
	var add struct {
		Type  bool
		Added string
	}
	ac.do("POST", "folders/add", nil, &add)
	if !add.Type {
		t.Error("a folder chooser there")
	}
	more := t.TempDir()
	ac.do("POST", "folders/add?path="+filepath.ToSlash(more), nil, &add)
	if add.Added == "" || len(b.lib.foldersNow()) != 2 || here() != was {
		t.Error("folder", add, here())
	}
	expect("scan")
	if s := ac.do("POST", "edit", map[string]any{"songs": map[string]any{id: map[string]string{"t": "Pwyll at dawn"}}}, nil); s != 200 {
		t.Error("edit", s)
	}
	if x, _ := b.lib.get(id); x.Title != "Pwyll at dawn" {
		t.Error(x.Title, music)
	}
	var pic bytes.Buffer
	png.Encode(&pic, image.NewGray(image.Rect(0, 0, 300, 300)))
	os.WriteFile(filepath.Join(music, "cover.png"), pic.Bytes(), 0o600)
	b.lib.mu.Lock()
	b.lib.tracks[id].Cover = true
	b.lib.mu.Unlock()
	if n := len(a.far.get("cover?s=small&id=" + id)); n == 0 {
		t.Error("no cover comes through")
	}
	if r, _, _, _ := a.popPicture(popState{Song: id}).At(9, 9).RGBA(); r > 0x300 {
		t.Error("the small player shows another cover", r)
	}
	if s := ac.do("POST", "share?on=0", nil, nil); s != 409 {
		t.Error("cut itself off", s)
	}
	for _, x := range []string{"POST disc/eject", "GET disc/drives", "POST show?id=" + id} {
		m, w, _ := strings.Cut(x, " ")
		if s := ac.do(m, w, nil, nil); s != 409 {
			t.Error(x, s)
		}
	}
	for _, x := range []string{"POST quit", "POST update/now", "POST skins/add?name=x", "POST autostart?on=1", "POST far/leave", "POST friends/invite", "POST friends/say", "GET opened", "GET settings-x"} {
		m, w, _ := strings.Cut(x, " ")
		if s := (client{t, srv.URL, &http.Client{}, key}).do(m, w, nil, nil); s != 404 {
			t.Error("another computer could", x, s)
		}
	}

	// a song opened here from a folder still plays from here
	var own string
	for _, x := range a.lib.tracks {
		own = x.Path
	}
	a.open([]string{own})
	var o []Track
	ac.do("GET", "opened", nil, &o)
	if len(o) != 1 || !strings.HasPrefix(o[0].ID, farOwn) {
		t.Fatal(o)
	}
	if s := ac.do("GET", "audio?id="+o[0].ID, nil, nil); s != 200 {
		t.Error("own song", s)
	}

	// each library has its own queue; the volume is the same
	ac.do("POST", "settings", map[string]any{"volume": .7, "queue": []string{"far"}, "i": 0}, nil)
	v = cfg{}
	ac.do("GET", "settings", nil, &v)
	if fmt.Sprint(v.Settings["queue"]) != "[far]" || !v.Far.Full {
		t.Errorf("%+v", v)
	}
	if again := openFar(a); again.now().Key != key {
		t.Error("not kept")
	}

	b.share.remove(b.share.state().Devices[1].ID)
	if s := ac.do("GET", "library", nil, nil); s != 410 {
		t.Error("still in", s)
	}
	srv.CloseClientConnections()
	srv.Close()
	if s := ac.do("GET", "library", nil, nil); s != 503 {
		t.Error("gone", s)
	}
	if s := ac.do("POST", "far/leave", nil, nil); s != 200 {
		t.Error(s)
	}
	v = cfg{}
	ac.do("GET", "settings", nil, &v)
	if !v.Far.Off || fmt.Sprint(v.Settings["queue"]) != "[own]" || v.Settings["volume"] != .7 {
		t.Errorf("%+v", v)
	}
	// back, without a new code, and to the same place
	ac.do("POST", "far/back", nil, nil)
	v = cfg{}
	ac.do("GET", "settings", nil, &v)
	if v.Far.Off || fmt.Sprint(v.Settings["queue"]) != "[far]" {
		t.Errorf("%+v", v)
	}
	ac.do("POST", "far/leave", nil, nil)
	ac.do("POST", "far/forget", nil, nil)
	if s := ac.do("POST", "far/back", nil, nil); s != 400 {
		t.Error("back to nowhere", s)
	}
	if _, err := os.Stat(filepath.Join(a.dir, "connection.json")); err == nil {
		t.Error("the key stayed")
	}
	ac.do("GET", "library", nil, &l)
	if a.lib.tracks[l.Tracks[0].ID] == nil {
		t.Error("not our own library again")
	}
}

func TestFarAddress(t *testing.T) {
	for in, want := range map[string]string{"10.0.0.2": "http://10.0.0.2:47960", " http://box:5000/#AB ": "http://box:5000", "https://music.example.com/x": "https://music.example.com", "": "", "file:///etc": "", "http://a:b@c": ""} {
		if got, _ := farAddress(in); got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
}

// A first scan shows and saves its songs along the way.
func TestScanShowsParts(t *testing.T) {
	tick, part := scanTick, partEvery
	scanTick, partEvery = time.Millisecond, 0
	defer func() { scanTick, partEvery = tick, part }()
	dir, music := t.TempDir(), t.TempDir()
	const all = 3000
	for i := range all {
		os.WriteFile(filepath.Join(music, fmt.Sprintf("%04d Song.mp3", i)), []byte("nothing"), 0o600)
	}
	most, parts := 0, 0
	var l *Library
	l = openLibrary(dir, func(name string, data any) {
		if m, _ := data.(map[string]any); m["more"] == true {
			parts++
			if n := len(load[libraryFile](dir, "library").Tracks); n > 0 && n < all {
				most = n
			}
		}
	})
	l.addFolders([]string{music})
	l.scan()
	if parts == 0 || most == 0 || len(l.tracks) != all {
		t.Error(parts, most, len(l.tracks))
	}
	parts = 0
	l.scan()
	if parts != 0 {
		t.Error("nothing was new")
	}
}

func TestFolderNotesAndLinks(t *testing.T) {
	l := openLibrary(t.TempDir(), func(string, any) {})
	music, away, empty := t.TempDir(), t.TempDir(), t.TempDir()
	for _, p := range []string{filepath.Join(music, "a.mp3"), filepath.Join(away, "b.mp3"), filepath.Join(empty, "c.zip")} {
		os.WriteFile(p, []byte("nothing"), 0o600)
	}
	os.Mkdir(filepath.Join(music, "in"), 0o700)
	want := "1 song."
	if os.Symlink(away, filepath.Join(music, "in", "link")) == nil && os.Symlink(music, filepath.Join(music, "in", "round")) == nil && os.Symlink(away, filepath.Join(music, "again")) == nil {
		want = "2 songs."
	} else {
		t.Log("no links here")
	}
	gone := filepath.Join(music+"-gone", "x")
	l.addFolders([]string{music, empty, gone})
	l.scan()
	f := l.foldersNow()
	if f[0].Note != want || f[1].Note != "No songs found. Other files: 1 .zip." || !strings.Contains(f[2].Note, "isn't there") {
		t.Errorf("%+v", f)
	}
}

// Friends stay ours while another Europa's music is shown, and can hear and see what's shared of it.
func TestFriendsWithAnotherEuropa(t *testing.T) {
	a, ca, _ := start(t)
	b, cb, _ := start(t)
	s, cs, _ := start(t) // the server with the music
	for i, x := range []*App{a, b, s} {
		srv := httptest.NewServer(http.HandlerFunc(x.share.serve))
		t.Cleanup(srv.Close)
		x.share.mu.Lock()
		x.share.On = true
		x.share.mu.Unlock()
		x.friends.mu.Lock()
		x.friends.Me.Address, x.friends.Me.Name = srv.URL, []string{"Wren", "Theo", "Server"}[i]
		x.friends.mu.Unlock()
	}
	var link struct{ Link string }
	ca.do("POST", "friends/invite", nil, &link)
	if n := cb.do("POST", "friends/add", map[string]string{"link": link.Link}, nil); n != 200 {
		t.Fatal(n)
	}
	var ls libraryPage
	cs.do("GET", "library", nil, &ls)
	id := ls.Tracks[1].ID
	var list Playlist
	cs.do("POST", "playlists/save", Playlist{Name: "Of the server", Tracks: []string{id}}, &list)
	a.videos.Videos = []video{{ID: "aaaaaaaaaaa", Title: "Ice", By: "Mara"}}
	a.videos.Lists = []Playlist{{ID: "films", Name: "Films", Tracks: []string{"aaaaaaaaaaa"}}}

	if n := ca.do("POST", "far/connect", map[string]string{"url": s.friends.Me.Address, "code": s.share.newCode(true)}, nil); n != 200 {
		t.Fatal(n)
	}
	var mine struct {
		ID      string
		Friends []struct{ ID, Name string }
	}
	ca.do("GET", "friends", nil, &mine)
	if mine.ID != a.friends.myID() || len(mine.Friends) != 1 || mine.Friends[0].Name != "Theo" {
		t.Fatalf("%+v", mine)
	}
	aID, bID := a.friends.myID(), b.friends.myID()

	ca.do("POST", "friends/share?kind=music&on=1&list="+list.ID, nil, nil)
	ca.do("POST", "friends/share?kind=video&on=1&list=films&id="+bID, nil, nil)
	ca.do("POST", "friends/now", map[string]any{"kind": "music", "title": "Pwyll", "by": "Wren", "left": 200, "note": true}, nil)
	a.friends.mu.Lock()
	a.friends.onNote.At -= 40 // it played for a while
	a.friends.mu.Unlock()
	ca.do("POST", "friends/now", map[string]any{}, nil)
	a.friends.lookAgain()
	p := a.friends.mine(bID)
	if len(p.Lists) != 2 || p.Lists[1].Items[0].Title != "Pwyll" || p.Lists[0].Items[0].ID != "aaaaaaaaaaa" || !p.Lists[0].To || len(p.Songs) != 1 || p.Songs[0].Title != "Pwyll" {
		t.Fatalf("%+v", p)
	}
	if q := a.friends.mine("somebody"); len(q.Lists) != 1 {
		t.Error("a playlist for one friend was shown to another")
	}
	var there page
	if cb.do("GET", "friends/page?id="+aID, nil, &there); len(there.Lists) != 2 {
		t.Errorf("%+v", there)
	}

	// a song of the server, heard together: only while it's opened, whole and in part
	var whole, sealed []byte
	cs.do("GET", "audio?id="+id, nil, &whole)
	if n := cb.do("GET", "friends/audio?f="+aID+"&id="+id, nil, nil); n != 403 {
		t.Error("not opened", n)
	}
	ca.do("POST", "friends/open", map[string]any{"to": []string{bID}, "songs": []string{id}}, nil)
	if n := cb.do("GET", "friends/audio?f="+aID+"&id="+id, nil, &sealed); n != 200 || !bytes.Equal(whole, sealed) {
		t.Error("whole song", n, len(whole), len(sealed))
	}
	req, _ := http.NewRequest("GET", cb.base+"/api/friends/audio?f="+aID+"&id="+id, nil)
	req.Header.Set("Origin", cb.base)
	req.Header.Set("Range", "bytes=1001-")
	r, err := cb.c.Do(req)
	if err != nil || r.StatusCode != 206 {
		t.Fatal(err, r.StatusCode)
	}
	part, _ := io.ReadAll(r.Body)
	r.Body.Close()
	if !bytes.Equal(part, whole[1001:]) {
		t.Error("part of a song", len(part))
	}

	// a friend's playlist is saved with the music that's shown
	var l libraryPage
	cb.do("GET", "library", nil, &l)
	q, _ := b.lists.save(Playlist{Name: "Theo's", Tracks: []string{l.Tracks[0].ID}})
	cb.do("POST", "friends/share?kind=music&on=1&list="+q.ID, nil, nil)
	var got takenList
	a.friends.mu.Lock()
	clear(a.friends.pages)
	a.friends.mu.Unlock()
	if n := ca.do("POST", "friends/take?id="+bID+"&list="+q.ID, nil, &got); n != 200 || got.Have != 1 || len(s.lists.all()) != 2 || len(a.lists.all()) != 0 {
		t.Error(n, got, len(s.lists.all()), len(a.lists.all()))
	}

	// back with our own music, all of it is still there
	ca.do("POST", "far/leave", nil, nil)
	ca.do("GET", "friends", nil, &mine)
	if p := a.friends.mine(bID); len(mine.Friends) != 1 || len(p.Lists) != 2 || len(p.Songs) != 1 {
		t.Errorf("%+v", p)
	}
	if len(s.friends.Friends) != 0 {
		t.Error("the server got a friend")
	}
}

func TestScanGivesWay(t *testing.T) {
	l := openLibrary(t.TempDir(), func(string, any) {})
	last, free := make(chan struct{}), func(reader int, last chan struct{}) bool {
		done := make(chan struct{})
		go func() { l.giveWay(reader, last); close(done) }()
		select {
		case <-done:
			return true
		case <-time.After(200 * time.Millisecond):
			return false
		}
	}
	if !free(0, last) || !free(7, last) {
		t.Error("nothing plays")
	}
	l.warm(strings.NewReader("a song"))
	if free(0, last) {
		t.Error("a song was just opened")
	}
	l.played.Store(time.Now().Add(-time.Minute).UnixMilli())
	if !free(1, last) || free(2, last) {
		t.Error("two readers while something plays")
	}
	close(last)
	if !free(7, last) {
		t.Error("the end of a scan waited")
	}
}

// Videos, podcasts and radio belong to whoever sits here; places in audiobooks to the library.
func TestWhatStaysHere(t *testing.T) {
	b, bc, _ := start(t)
	a, ac, _ := start(t)
	srv := httptest.NewServer(http.HandlerFunc(b.share.serve))
	defer srv.Close()
	a.videos.Videos = []video{{ID: "aaaaaaaaaaa", Title: "Ice"}}
	ac.do("POST", "progress", map[string]any{"id": "p_mine", "pos": 100, "len": 900}, nil)
	ac.do("POST", "progress", map[string]any{"id": "bookhere", "pos": 1, "len": 900}, nil)
	bc.do("POST", "progress", map[string]any{"id": "p_theirs", "pos": 5, "len": 900}, nil)
	if s := ac.do("POST", "far/connect", map[string]string{"url": srv.URL, "code": b.share.newCode(true)}, nil); s != 200 {
		t.Fatal(s)
	}
	var v videoFile
	if ac.do("GET", "videos", nil, &v); len(v.Videos) != 1 {
		t.Error("videos", v)
	}
	if ac.do("GET", "podcasts", nil, nil) != 200 || ac.do("GET", "radio", nil, nil) != 200 {
		t.Error("podcasts or radio")
	}
	ac.do("POST", "progress", map[string]any{"id": "bookthere", "pos": 300, "len": 900}, nil)
	ac.do("POST", "progress", map[string]any{"id": "p_mine", "pos": 200, "len": 900}, nil)
	var all map[string]progress
	ac.do("GET", "progress", nil, &all)
	if all["p_mine"].Pos != 200 || all["bookthere"].Pos != 300 || all["bookhere"].Pos != 0 || b.pods.heard["p_mine"].Pos != 0 || a.pods.heard["bookthere"].Pos != 0 {
		t.Errorf("%+v", all)
	}
	ac.do("POST", "progress", map[string]any{"clear": []string{"p_mine"}}, nil)
	ac.do("POST", "progress", map[string]any{"clear": []string{"bookthere"}}, nil)
	if len(a.pods.heard) != 1 || len(b.pods.heard) != 1 {
		t.Error("not cleared", a.pods.heard, b.pods.heard)
	}
	for id, want := range map[string]bool{"p_x": true, "r_x": true, "abc": false, "l_x": false} {
		if stays("audio", id) != want {
			t.Error(id)
		}
	}
	srv.CloseClientConnections()
	srv.Close() // the podcasts go on without it
	if s := ac.do("GET", "podcasts", nil, nil); s != 200 {
		t.Error(s)
	}
}

// A friend whose sharing is off can reach us, but we can't reach them: their profile comes all the same.
func TestProfileOfAFriendWeCannotReach(t *testing.T) {
	a, ca, _ := start(t)
	b, cb, _ := start(t)
	srv := httptest.NewServer(http.HandlerFunc(a.share.serve))
	t.Cleanup(srv.Close)
	a.share.mu.Lock()
	a.share.On = true
	a.share.mu.Unlock()
	a.friends.mu.Lock()
	a.friends.Me.Address, a.friends.Me.Name = srv.URL, "Wren"
	a.friends.mu.Unlock()
	b.friends.mu.Lock()
	b.friends.Me.Name, b.friends.Me.About = "Theo", "Under the ice"
	b.friends.mu.Unlock()
	var pic bytes.Buffer
	png.Encode(&pic, image.NewGray(image.Rect(0, 0, 900, 900)))
	cb.do("POST", "friends/pic?what=avatar", pic.Bytes(), nil)
	var link struct{ Link string }
	ca.do("POST", "friends/invite", nil, &link)
	if s := cb.do("POST", "friends/add", map[string]string{"link": link.Link}, nil); s != 200 {
		t.Fatal(s)
	}
	id := b.friends.myID()
	if n := len(a.friends.Friends[0].URLs); n != 0 {
		t.Fatal("there is an address", n)
	}
	began := time.Now()
	var p page
	if s := ca.do("GET", "friends/page?id="+id, nil, &p); s != 200 || p.About != "Under the ice" || p.Avatar == "" {
		t.Fatalf("%d %+v", s, p)
	}
	var jpg []byte
	if s := ca.do("GET", "friends/pic?what=avatar&v="+p.Avatar+"&id="+id, nil, &jpg); s != 200 || len(jpg) == 0 {
		t.Error("picture", s)
	}
	if d := time.Since(began); d > 5*time.Second {
		t.Error("slow", d)
	}
}

// A phone at the server sees the friends of whoever sits at the window that's connected to it.
func TestFriendsOnThePhone(t *testing.T) {
	a, ca, _ := start(t)
	b, cb, _ := start(t)
	s, _, _ := start(t)
	for i, x := range []*App{a, b, s} {
		srv := httptest.NewServer(http.HandlerFunc(x.share.serve))
		t.Cleanup(func() { srv.CloseClientConnections(); srv.Close() })
		x.share.mu.Lock()
		x.share.On = true
		x.share.mu.Unlock()
		x.friends.mu.Lock()
		x.friends.Me.Address, x.friends.Me.Name = srv.URL, []string{"Wren", "Theo", "Server"}[i]
		x.friends.mu.Unlock()
	}
	var pic bytes.Buffer
	png.Encode(&pic, image.NewGray(image.Rect(0, 0, 500, 500)))
	ca.do("POST", "friends/pic?what=avatar", pic.Bytes(), nil)
	cb.do("POST", "friends/pic?what=avatar", pic.Bytes(), nil)
	var link struct{ Link string }
	ca.do("POST", "friends/invite", nil, &link)
	if n := cb.do("POST", "friends/add", map[string]string{"link": link.Link}, nil); n != 200 {
		t.Fatal(n)
	}
	id := b.friends.myID()
	ca.do("GET", "friends/page?id="+id, nil, nil) // the window looks at profiles by itself
	var p page
	ca.do("GET", "friends/page?id="+id, nil, &p)
	ca.do("GET", "friends/pic?what=avatar&v="+p.Avatar+"&id="+id, nil, nil)

	var k struct{ Key string }
	ph := client{t, s.friends.Me.Address, &http.Client{}, " "}
	ph.do("POST", "pair", map[string]any{"code": s.share.newCode(false), "name": "Juniper's phone"}, &k)
	ph.key = k.Key
	var l friendList
	if ph.do("GET", "friends", nil, &l); len(l.Friends) != 0 || l.Me.Name != "Server" {
		t.Fatalf("%+v", l)
	}
	if n := ph.do("POST", "friends/mirror", mirror{List: &friendList{}}, nil); n != 404 {
		t.Error("a phone changed the copy", n)
	}
	if n := ca.do("POST", "far/connect", map[string]string{"url": s.friends.Me.Address, "code": s.share.newCode(true)}, nil); n != 200 {
		t.Fatal(n)
	}
	defer a.far.api(httptest.NewRecorder(), httptest.NewRequest("POST", "/", nil), "far/leave")
	ok := false
	for range 50 {
		time.Sleep(100 * time.Millisecond)
		l = friendList{}
		if ph.do("GET", "friends", nil, &l); len(l.Friends) == 1 && ph.do("GET", "friends/pic?what=avatar&v="+p.Avatar+"&id="+id, nil, nil) == 200 && ph.do("GET", "friends/pic?what=avatar&id=me&v="+l.Me.Avatar, nil, nil) == 200 {
			ok = true
			break
		}
	}
	if !ok || l.Me.Name != "Wren" || l.Friends[0].Name != "Theo" || !l.Friends[0].Online || l.Me.Address != "" {
		t.Fatalf("%v %+v", ok, l)
	}
	var q page
	if n := ph.do("GET", "friends/page?id="+id, nil, &q); n != 200 || q.Name != "Theo" {
		t.Error(n, q)
	}
	for _, x := range []string{"../../sharing", "me-avatar-x/../..", ""} {
		if n := ph.do("GET", "friends/pic?what=avatar&id=me&v="+url.QueryEscape(x), nil, nil); n != 404 {
			t.Error("a file it shouldn't give", x, n)
		}
	}
	s.friends.copyMu.Lock()
	s.friends.copy.At = time.Now().Add(-time.Hour)
	s.friends.copyMu.Unlock()
	l = friendList{}
	if ph.do("GET", "friends", nil, &l); len(l.Friends) != 1 || l.Friends[0].Online {
		t.Error("still there an hour later", l)
	}
	if len(s.friends.Friends) != 0 {
		t.Error("the server has friends of its own")
	}
	ca.do("POST", "far/forget", nil, nil)
	l = friendList{}
	if ph.do("GET", "friends", nil, &l); len(l.Friends) != 0 {
		t.Error("the copy stayed behind")
	}
	if x, _ := os.ReadDir(s.friends.mirrorDir()); len(x) != 0 {
		t.Error("the pictures stayed behind")
	}
}

func TestInOrder(t *testing.T) {
	_, c, _ := start(t)
	ids := []string{}
	for _, n := range []string{"a", "b", "c"} {
		var p Playlist
		c.do("POST", "playlists/save", Playlist{Name: n}, &p)
		ids = append(ids, p.ID)
	}
	c.do("POST", "playlists/order", []string{ids[2], "gone", ids[0]}, nil)
	var l []Playlist
	if c.do("GET", "playlists", nil, &l); len(l) != 3 || l[0].Name+l[1].Name+l[2].Name != "cab" {
		t.Error(l)
	}
	if s := c.do("POST", "playlists/order", []byte("nonsense"), nil); s != 400 {
		t.Error(s)
	}
}

// Why a friend's profile can't be shown.
func TestFriendNotes(t *testing.T) {
	a, _, _ := start(t)
	a.friends.mu.Lock()
	x := &friend{ID: "aabbccdd", Name: "Theo", Pub: a.friends.priv.PublicKey().Bytes()}
	a.friends.Friends = append(a.friends.Friends, x)
	l := &line{news: make(chan struct{}, 1), open: map[string]bool{}, cancel: make(chan struct{})}
	a.friends.lines[x.ID] = l
	a.friends.mu.Unlock()
	note := func() string { return a.friends.list().Friends[0].Note }
	if note() != notMet {
		t.Error(note())
	}
	a.friends.mu.Lock()
	l.heard = time.Now()
	a.friends.mu.Unlock()
	if !strings.Contains(note(), "too old") {
		t.Error(note())
	}
	a.friends.mu.Lock()
	l.gives = true
	a.friends.mu.Unlock()
	if note() != "" {
		t.Error(note())
	}
}
