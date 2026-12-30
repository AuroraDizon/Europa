package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/md5"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"math"
	"math/rand/v2"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type made struct {
	rate, ch, bits int
	s              []int32
}

func (m *made) format() (int, int, int) { return m.rate, m.ch, m.bits }
func (m *made) Close() error            { return nil }
func (m *made) read(b []int32) (int, error) {
	if len(m.s) == 0 {
		return 0, io.EOF
	}
	n := copy(b[:len(b)/m.ch*m.ch], m.s)
	m.s = m.s[n:]
	return n, nil
}

func tone(rate, ch, bits, n int, hz, loud float64) *made {
	m := &made{rate: rate, ch: ch, bits: bits}
	for i := range n {
		for c := range ch {
			m.s = append(m.s, int32(loud*float64(int(1)<<(bits-1)-1)*math.Sin(2*math.Pi*hz*float64(c+1)*float64(i)/float64(rate))))
		}
	}
	return m
}

func TestFLAC(t *testing.T) {
	noise := &made{rate: 44100, ch: 2, bits: 16}
	for range 20001 * 2 {
		noise.s = append(noise.s, int32(int16(rand.Uint32())))
	}
	edge := &made{rate: 96000, ch: 2, bits: 24}
	for i := range 30000 {
		v := int32(1<<23 - 1)
		if i/7%2 == 0 {
			v = -1 << 23
		}
		edge.s = append(edge.s, v, -v-1)
	}
	long := tone(44100, 1, 16, flacBlock*2100, 300, .3) // frame numbers of one, two and three letters
	for name, m := range map[string]*made{"tone": tone(44100, 2, 16, 100000, 440, .8), "24": tone(96000, 2, 24, 50001, 1000, .5), "mono": tone(8000, 1, 16, 17, 100, 1), "odd": tone(37800, 2, 16, 9000, 100, .5), "odder": tone(352800, 1, 24, 9000, 100, .5),
		"six": tone(48000, 6, 24, 9000, 50, .4), "silence": tone(44100, 2, 16, 9000, 1, 0), "noise": noise, "edge": edge, "long": long} {
		want := bytes.Clone(raw(m.s))
		p := filepath.Join(t.TempDir(), "x.flac")
		f, _ := os.Create(p)
		if err := writeFLAC(f, m, []string{"TITLE=Ice"}, nil, nil); err != nil {
			t.Fatal(name, err)
		}
		f.Close()
		a, err := openFLAC(p)
		if err != nil {
			t.Fatal(name, err)
		}
		var got []int32
		b := make([]int32, 6000)
		for {
			n, err := a.read(b)
			got = append(got, b[:n]...)
			if err == io.EOF {
				break
			}
			if err != nil {
				a.Close()
				out, _ := exec.Command("ffmpeg", "-v", "error", "-err_detect", "explode", "-i", p, "-map", "0:a", "-f", "null", "-").CombinedOutput()
				t.Fatal(name, len(got), err, string(out))
			}
		}
		a.Close()
		if !bytes.Equal(raw(got), want) {
			t.Fatal(name, "came back different")
		}
		if ff, err := exec.LookPath("ffmpeg"); err == nil {
			if out, err := exec.Command(ff, "-v", "error", "-err_detect", "explode", "-i", p, "-map", "0:a", "-f", "null", "-").CombinedOutput(); err != nil || len(out) > 0 {
				t.Fatal(name, "ffmpeg:", string(out), err)
			}
			// a browser can't jump to the end unless every block, also the last, says when it plays
			if out, _ := exec.Command("ffprobe", "-v", "error", "-show_entries", "packet=pts,duration", "-of", "csv", p).CombinedOutput(); bytes.Contains(out, []byte("N/A")) || len(out) == 0 {
				t.Fatal(name, "blocks without a time")
			}
		}
	}
}

func raw(s []int32) []byte { return []byte(fmt.Sprint(s)) }

// level measures how loud one tone is in CD sound.
func level(b []byte, hz float64, skip int) (tone, rest float64) {
	var re, im, all float64
	n := len(b)/4 - 2*skip
	for i := range n {
		k := (i + skip) * 4
		v := float64(int16(uint16(b[k])|uint16(b[k+1])<<8)) / 32768
		w := 2 * math.Pi * hz * float64(i+skip) / cdRate
		re += v * math.Cos(w)
		im += v * math.Sin(w)
		all += v * v
	}
	tone = 2 * math.Hypot(re, im) / float64(n)
	return tone, math.Sqrt(max(0, all/float64(n)-tone*tone/2))
}

func TestToCD(t *testing.T) {
	never := func() bool { return false }
	for _, rate := range []int{48000, 96000, 22050, 44100, 192000} {
		var b bytes.Buffer
		n, err := toCD(&b, tone(rate, 2, 24, rate*2, 1000, .5), never)
		if err != nil {
			t.Fatal(err)
		}
		if d := n/4 - cdRate*2; d < -1 || d > 1 {
			t.Errorf("%d: %d moments too many", rate, d)
		}
		loud, rest := level(b.Bytes(), 1000, 4410)
		if math.Abs(loud-.5) > .001 || rest > 1e-4 {
			t.Errorf("%d: loudness %.4f, dirt %.6f", rate, loud, rest)
		}
	}
	var b bytes.Buffer // a tone too high for a CD mustn't come back as another one
	toCD(&b, tone(96000, 2, 24, 96000, 30000, .5), never)
	if _, rest := level(b.Bytes(), 14100, 4410); rest > 1e-3 {
		t.Error("folded back", rest)
	}
	m := tone(44100, 2, 16, 5000, 700, .9)
	want := fmt.Sprint(m.s)
	b.Reset()
	toCD(&b, m, never)
	got := make([]int32, 10000)
	unpack(b.Bytes(), got, 2, 16, false, false, false)
	if fmt.Sprint(got) != want {
		t.Error("CD sound must stay exactly the same")
	}
}

func TestDiscID(t *testing.T) {
	x := toc{End: 95462 - 150} // the example in MusicBrainz' own explanation
	for i, v := range []int{150, 15363, 32314, 46592, 63414, 80489} {
		x.Tracks = append(x.Tracks, cdTrack{No: i + 1, Start: v - 150})
	}
	x.settle()
	if x.discID() != "49HHV7Eb8UKF3aQiNmu1GR8vKTY-" || x.lookup() != "1 6 95462 150 15363 32314 46592 63414 80489" {
		t.Error(x.discID(), x.lookup())
	}
	x.Tracks[5].Data = true // files after the music
	x.settle()
	if x.Tracks[4].Len != 80489-63414-11400 || x.End != 80489-150-11400 {
		t.Error(x)
	}
}

func TestNames(t *testing.T) {
	for in, want := range map[string]string{"AC/DC": "AC_DC", "What?": "What_", "con": "_con", " . ": "_", "a  b.": "a b", "Ünï": "Ünï"} {
		if got := fileName(in); got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
}

func TestFromName(t *testing.T) {
	for in, want := range map[string]string{"Tchaikovsky - Sleeping Beauty Waltz [2Sb8WCPjPDs]": "Tchaikovsky|Sleeping Beauty Waltz|0", "03 Mara - Salt": "Mara|Salt|3", "HenryVII": "|HenryVII|0",
		"Canon in D (Pachelbel's Canon) - Cello & Piano [Ptk_1Dc2iPY]": "|Canon in D (Pachelbel's Canon) - Cello & Piano|0", "Winter\uff1a slow": "|Winter: slow|0", "99 Luftballons": "|Luftballons|99", "[2Sb8WCPjPDs]": "|[2Sb8WCPjPDs]|0"} {
		if a, b, n := fromName(in); fmt.Sprintf("%s|%s|%d", a, b, n) != want {
			t.Errorf("%q: %q %q %d", in, a, b, n)
		}
	}
}

func TestVideos(t *testing.T) {
	const id = "YE7VzlLtp-4"
	for _, in := range []string{"https://www.youtube.com/watch?v=YE7VzlLtp-4&list=PLx&t=3", "youtu.be/YE7VzlLtp-4?si=abc", " https://m.youtube.com/shorts/YE7VzlLtp-4 ", "https://music.youtube.com/watch?v=YE7VzlLtp-4"} {
		if got, err := videoOf(in); got != id {
			t.Error(in, got, err)
		}
	}
	for _, in := range []string{"", "https://example.com/watch?v=YE7VzlLtp-4", "https://youtube.com.example.com/watch?v=YE7VzlLtp-4", "https://www.youtube.com/watch?v=../../x", "https://www.youtube.com/playlist?list=PL123"} {
		if got, err := videoOf(in); err == nil {
			t.Error("taken:", in, got)
		}
	}
	a, c, _ := start(t)
	asked := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked++
		if strings.HasSuffix(r.URL.Path, ".jpg") {
			w.Write([]byte("\xFF\xD8picture"))
			return
		}
		io.WriteString(w, `{"title":"Ice","author_name":"Wren - Topic"}`)
	}))
	defer srv.Close()
	o, p := oembed, pictures
	oembed, pictures = srv.URL, srv.URL+"/"
	defer func() { oembed, pictures = o, p }()
	var l Playlist
	c.do("POST", "videos/list", Playlist{Name: "Live"}, &l)
	for range 2 { // the second time it's only there once
		if s := c.do("POST", "videos/add", map[string]string{"url": "youtu.be/" + id, "list": l.ID}, nil); s != 200 {
			t.Fatal(s)
		}
	}
	c.do("POST", "videos/seen", map[string]any{"id": id, "pos": 12.5, "len": 60}, nil)
	for range 2 {
		if s := c.do("GET", "thumb?id="+id, nil, nil); s != 200 {
			t.Fatal("no picture", s)
		}
	}
	if s := c.do("GET", "thumb?id=../../settings", nil, nil); s != 404 || asked != 2 {
		t.Error(s, asked)
	}
	var im imported
	c.do("POST", "videos/import", map[string]any{"list": "PLBCF2DAC6FFB574DE", "ids": []string{id, "aaaaaaaaaaa", "bbbbbbbbbbb"}}, &im)
	if im.Added != 3 || im.Missing != 0 || im.Name != "Ice" {
		t.Error(im)
	}
	c.do("POST", "videos/import", map[string]any{"list": "PLBCF2DAC6FFB574DE", "ids": []string{id, "aaaaaaaaaaa", "bbbbbbbbbbb", "ccccccccccc"}}, &im)
	if im.Added != 1 || len(a.videos.Lists) != 2 || len(a.videos.Lists[1].Tracks) != 4 {
		t.Error("only what's new:", im, a.videos.Lists)
	}
	for _, x := range []string{"aaaaaaaaaaa", "bbbbbbbbbbb", "ccccccccccc"} {
		c.do("POST", "videos/remove?id="+x, nil, nil)
	}
	c.do("POST", "videos/unlist?id="+im.ID, nil, nil)
	b := openVideos(a)
	if len(b.Videos) != 1 || b.Videos[0].By != "Wren" || b.Videos[0].Pos != 12.5 || b.Videos[0].Seen == 0 || len(b.Lists) != 1 || len(b.Lists[0].Tracks) != 1 {
		t.Errorf("%+v", b.videoFile)
	}
	c.do("POST", "videos/remove?id="+id, nil, nil)
	if b = openVideos(a); len(b.Videos) != 0 || len(b.Lists[0].Tracks) != 0 {
		t.Errorf("%+v", b.videoFile)
	}
}

func TestFriends(t *testing.T) {
	a, ca, _ := start(t)
	b, cb, _ := start(t)
	for _, x := range []*App{a, b} {
		srv := httptest.NewServer(http.HandlerFunc(x.share.serve))
		t.Cleanup(srv.Close)
		x.share.mu.Lock()
		x.share.On = true
		x.share.mu.Unlock()
		x.friends.mu.Lock()
		x.friends.Me.Address = srv.URL
		x.friends.mu.Unlock()
	}
	a.friends.Me.Name, b.friends.Me.Name = "Wren", "Theo"
	var link struct{ Link string }
	ca.do("POST", "friends/invite", nil, &link)
	var got map[string]string
	if s := cb.do("POST", "friends/add", map[string]string{"link": "Hi! " + link.Link + "\n"}, &got); s != 200 || got["name"] != "Wren" {
		t.Fatal(s, got)
	}
	c, cc, _ := start(t)
	if s := cc.do("POST", "friends/add", map[string]string{"link": link.Link}, &got); s == 200 || len(c.friends.Friends) != 0 {
		t.Error("a link worked twice")
	}
	aID, bID := a.friends.myID(), b.friends.myID()
	if len(a.friends.Friends) != 1 || a.friends.Friends[0].Name != "Theo" || a.friends.Friends[0].ID != bID {
		t.Fatalf("%+v", a.friends.Friends)
	}
	// a profile with a picture, a played song and a shared playlist
	var pic bytes.Buffer
	png.Encode(&pic, image.NewRGBA(image.Rect(0, 0, 900, 500)))
	if s := ca.do("POST", "friends/pic?what=avatar", pic.Bytes(), nil); s != 200 {
		t.Fatal(s)
	}
	if s := ca.do("POST", "friends/pic?what=banner", []byte("no picture"), nil); s != 400 {
		t.Error("took anything as a picture", s)
	}
	var l libraryPage
	ca.do("GET", "library", nil, &l)
	ca.do("POST", "heard", []map[string]any{{"id": l.Tracks[0].ID, "at": time.Now().Unix() - 60}}, nil)
	p, _ := a.lists.save(Playlist{Name: "Night", Tracks: []string{l.Tracks[2].ID, l.Tracks[0].ID}})
	ca.do("POST", "friends/share?kind=music&on=1&list="+p.ID, nil, nil)
	var seen page
	cb.do("GET", "friends/page?id="+aID, nil, &seen)
	if seen.Name != "Wren" || seen.Avatar == "" || len(seen.Songs) != 1 || seen.Songs[0].Title != "Conamara" || len(seen.Lists) != 1 || len(seen.Lists[0].Items) != 2 || seen.Address != "" {
		t.Errorf("%+v", seen)
	}
	var jpg []byte
	cb.do("GET", "friends/pic?what=avatar&v="+seen.Avatar+"&id="+aID, nil, &jpg)
	if c, err := jpeg.DecodeConfig(bytes.NewReader(jpg)); err != nil || c.Width != 360 {
		t.Error("picture", err, len(jpg))
	}
	var took takenList
	cb.do("POST", "friends/take?id="+aID+"&list="+p.ID, nil, &took)
	if took.Have != 2 || took.Missing != 0 {
		t.Error(took)
	}
	// hearing a song: only one that's open, only for that friend, and the same bytes from any place
	song := l.Tracks[1].ID
	if s := cb.do("GET", "friends/audio?f="+aID+"&id="+song, nil, nil); s != 403 {
		t.Error("heard a song that wasn't on", s)
	}
	ca.do("POST", "friends/open", map[string]any{"to": []string{bID}, "songs": []string{song}}, nil)
	var whole []byte
	cb.do("GET", "friends/audio?f="+aID+"&id="+song, nil, &whole)
	x, _ := a.lib.get(song)
	want, _ := os.ReadFile(x.Path)
	if !bytes.Equal(whole, want) {
		t.Fatal("the sound came across wrong", len(whole), len(want))
	}
	req, _ := http.NewRequest("GET", cb.base+"/api/friends/audio?f="+aID+"&id="+song, nil)
	req.Header.Set("Origin", cb.base)
	req.Header.Set("Range", "bytes=100003-200000")
	r, err := cb.c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	part, _ := io.ReadAll(r.Body)
	r.Body.Close()
	if r.StatusCode != 206 || !bytes.Equal(part, want[100003:200001]) || !strings.HasPrefix(r.Header.Get("Content-Range"), "bytes 100003-200000/") {
		t.Error("from the middle", r.StatusCode, len(part), r.Header)
	}
	// what goes over the line can't be read, changed or sent again
	key, _ := a.friends.keyWith(b.friends.priv.PublicKey().Bytes())
	env := b.friends.seal(key, talk{At: time.Now().UnixMilli(), Name: "Theo"})
	send := func(b []byte) int {
		r, err := http.Post(a.friends.Me.Address+"/friend/talk", "application/json", bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		r.Body.Close()
		return r.StatusCode
	}
	if bytes.Contains(env, []byte("Theo")) || send(env) != 200 || send(env) != 403 {
		t.Error("sealing")
	}
	other, _ := c.friends.keyWith(a.friends.priv.PublicKey().Bytes())
	if s := send(c.friends.seal(other, talk{At: time.Now().UnixMilli(), Name: "Theo"})); s != 403 {
		t.Error("a stranger got in", s)
	}
	// a playlist for one friend only
	q, _ := a.lists.save(Playlist{Name: "For Theo", Tracks: []string{l.Tracks[0].ID}})
	ca.do("POST", "friends/share?kind=music&on=1&list="+q.ID+"&id="+bID, nil, nil)
	cb.do("GET", "friends/page?id="+aID, nil, &seen)
	if len(seen.Lists) != 2 || !seen.Lists[1].To || len(a.friends.mine("another").Lists) != 1 {
		t.Errorf("%+v", seen.Lists)
	}
	a.friends.Me.Name = ""
	if n := a.friends.name(); n == "" || n == "Someone" {
		t.Error("no name", n)
	}
	cb.do("POST", "friends/remove?id="+aID, nil, nil)
	time.Sleep(100 * time.Millisecond)
	if len(a.friends.Friends) != 0 || len(b.friends.Friends) != 0 {
		t.Error("still friends")
	}
	close(a.quit)
	close(b.quit)
	close(c.quit)
}

func TestPodcasts(t *testing.T) {
	a, c, music := start(t)
	sound := bytes.Repeat([]byte("ice "), 5000)
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/feed":
			fmt.Fprintf(w, `<?xml version="1.0" encoding="ISO-8859-1"?><rss xmlns:itunes="http://www.itunes.com/dtds/podcast-1.0.dtd"><channel><title>Caf`+"\xe9"+` Europa</title><itunes:author>Mara</itunes:author><itunes:image href="%s/pic"/><image><url>%[1]s/other</url></image>
<item><title>Old &amp; cold</title><guid>1</guid><pubDate>Mon, 05 Jan 2026 10:00:00 GMT</pubDate><itunes:duration>1:02:03</itunes:duration><description><![CDATA[<p>Hello<br>there</p><script>bad()</script>]]></description><enclosure url="%[1]s/a.mp3" type="audio/mpeg"/></item>
<item><title>New</title><pubDate>Tue, 06 Jan 2026 10:00:00 +0000</pubDate><itunes:duration>90</itunes:duration><enclosure url="%[1]s/b.mp3" type="audio/mpeg"/></item>
<item><title>No sound</title></item><item><title>Bad</title><enclosure url="file:///c:/secret" type="audio/mpeg"/></item></channel></rss>`, srv.URL)
		case "/page":
			io.WriteString(w, `<html><head><link rel="alternate" type="application/rss+xml" href="/feed"></head></html>`)
		case "/a.mp3", "/b.mp3":
			http.ServeContent(w, r, "x.mp3", time.Unix(1, 0), bytes.NewReader(sound))
		case "/pic":
			png.Encode(w, image.NewRGBA(image.Rect(0, 0, 1400, 1400)))
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	var got struct {
		ID, T string
		Count int
	}
	if s := c.do("POST", "podcasts/add", map[string]string{"url": srv.URL + "/page"}, &got); s != 200 || got.T != "Café Europa" || got.Count != 2 {
		t.Fatal(s, got)
	}
	for _, u := range []string{srv.URL + "/none", "https://open.spotify.com/show/x", "file:///c:/x", ""} {
		if s := c.do("POST", "podcasts/add", map[string]string{"url": u}, nil); s != 400 {
			t.Error("took", u, s)
		}
	}
	var page struct{ Episodes []episode }
	c.do("GET", "podcasts/show?id="+got.ID, nil, &page)
	if e := page.Episodes; e[0].Title != "New" || e[1].Title != "Old & cold" || e[1].Len != 3723 || e[1].About != "Hello\nthere" {
		t.Fatalf("%+v", e)
	}
	id := page.Episodes[1].ID
	req, _ := http.NewRequest("GET", c.base+"/api/audio?id="+id, nil)
	req.Header.Set("Origin", c.base)
	req.Header.Set("Range", "bytes=4-7")
	r, _ := c.c.Do(req)
	b, _ := io.ReadAll(r.Body)
	r.Body.Close()
	if r.StatusCode != 206 || string(b) != "ice " {
		t.Error(r.StatusCode, len(b))
	}
	var pic []byte
	c.do("GET", "cover?id="+id, nil, &pic)
	if x, err := jpeg.DecodeConfig(bytes.NewReader(pic)); err != nil || x.Width != 500 {
		t.Error("picture", err)
	}
	c.do("POST", "progress", map[string]any{"id": id, "pos": 100.5, "len": 3723}, nil)
	again := openPodcasts(a)
	if again.heard[id].Pos != 100.5 || again.heard[id].Done || len(again.shows) != 1 || len(again.shows[0].Episodes) != 2 {
		t.Errorf("%+v", again.heard)
	}
	c.do("POST", "progress", map[string]any{"id": id, "pos": 3710, "len": 3723}, nil)
	if !a.pods.heard[id].Done {
		t.Error("should be heard")
	}
	// audiobooks: a marked folder, and a folder's name
	song := trackID(filepath.Join(music, "01 Conamara.wav"))
	c.do("POST", "books", map[string]any{"ids": []string{song}, "on": true}, nil)
	if x, _ := a.lib.get(song); !x.Book {
		t.Error("not a book")
	}
	a.lib.scan()
	if l := openLibrary(a.dir, a.tell); !l.tracks[song].Book || len(l.books) != 1 {
		t.Error("forgotten")
	}
	c.do("POST", "books", map[string]any{"ids": []string{song}, "on": false}, nil)
	if x, _ := a.lib.get(song); x.Book {
		t.Error("still a book")
	}
	for p, want := range map[string]bool{`D:\Audiobooks\Verne\1.mp3`: true, `/home/x/audio books/1.mp3`: true, `/music/Audiobooker/1.mp3`: false} {
		if bookFolder.MatchString(p) != want {
			t.Error(p)
		}
	}
}

func TestUpdates(t *testing.T) {
	a, c, _ := start(t)
	pub, priv, _ := ed25519.GenerateKey(nil)
	old, oldKey := releasesAPI, updatePublic
	defer func() { releasesAPI, updatePublic = old, oldKey }()
	updatePublic = base64.StdEncoding.EncodeToString(pub)
	exe, apk := bytes.Repeat([]byte("new"), 9000), []byte("the app")
	sum := func(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }
	version, spoil := "99.0.0", ""
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		list, _ := json.Marshal(map[string]any{"app": "europa", "version": version, "files": map[string]string{ownAsset: sum(exe), "Europa.apk": sum(apk)}})
		switch filepath.Base(r.URL.Path) {
		case "latest":
			as := []map[string]string{}
			for _, n := range []string{ownAsset, "Europa.apk", updateList, updateList + ".sig"} {
				as = append(as, map[string]string{"name": n, "browser_download_url": srv.URL + "/" + n})
			}
			json.NewEncoder(w).Encode(map[string]any{"tag_name": "v" + version, "assets": as})
		case updateList:
			if spoil == "list" {
				list = bytes.Replace(list, []byte("europa"), []byte("europb"), 1)
			}
			w.Write(list)
		case updateList + ".sig":
			io.WriteString(w, base64.StdEncoding.EncodeToString(ed25519.Sign(priv, list)))
		case ownAsset:
			if spoil == "exe" {
				w.Write([]byte("something else"))
				return
			}
			w.Write(exe)
		case "Europa.apk":
			w.Write(apk)
		}
	}))
	defer srv.Close()
	releasesAPI = srv.URL
	spoil = "list"
	if err := a.updates.look(); err == nil {
		t.Fatal("took a changed list")
	}
	spoil = ""
	if err := a.updates.look(); err != nil || !a.updates.state().Newer || !a.updates.state().App {
		t.Fatal(err, a.updates.state())
	}
	to := filepath.Join(t.TempDir(), "x.new")
	spoil = "exe"
	if err := a.updates.download(ownAsset, to, func(int) {}); err == nil {
		t.Error("took a wrong program")
	}
	if _, err := os.Stat(to); err == nil {
		t.Error("left it there")
	}
	spoil = ""
	if err := a.updates.download(ownAsset, to, func(int) {}); err != nil {
		t.Error(err)
	}
	var b []byte
	if s := c.do("GET", "update/app", nil, &b); s != 200 || !bytes.Equal(b, apk) {
		t.Error("app", s)
	}
	version = "0.0.1"
	if err := a.updates.look(); err != nil || a.updates.state().Newer {
		t.Error("an older one isn't newer", err)
	}
	for _, x := range [][3]string{{"0.10.0", "0.9.9", "y"}, {"0.4.0", "0.4.0", ""}, {"1.0.0", "0.99.99", "y"}, {"0.3.9", "0.4.0", ""}} {
		if newer(x[0], x[1]) != (x[2] == "y") {
			t.Error(x)
		}
	}
}

func TestRadio(t *testing.T) {
	a, c, _ := start(t)
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/x.pls":
			w.Header().Set("Content-Type", "audio/x-scpls")
			fmt.Fprintf(w, "[playlist]\nFile1=%s/live\nTitle1=Ice\n", srv.URL)
		case "/live":
			w.Header().Set("Content-Type", "audio/mpeg")
			w.Header().Set("Icy-Name", "Radio Europa")
			if r.Header.Get("Icy-Metadata") == "" {
				io.WriteString(w, "aaaa")
				return
			}
			w.Header().Set("Icy-Metaint", "10")
			io.WriteString(w, "0123456789"+"\x02StreamTitle='Wren - Don't Melt';"+"abcdefghij"+"\x00"+"klm")
		case "/page":
			io.WriteString(w, "<html>https://x.y/</html>")
		}
	}))
	defer srv.Close()
	var s station
	if n := c.do("POST", "radio/add", map[string]string{"url": srv.URL + "/x.pls"}, &s); n != 200 || s.Name != "Radio Europa" || s.URL != srv.URL+"/live" {
		t.Fatal(n, s)
	}
	for _, u := range []string{srv.URL + "/page", "", "file:///c:/x"} {
		if n := c.do("POST", "radio/add", map[string]string{"url": u}, nil); n != 400 {
			t.Error("took", u, n)
		}
	}
	var b []byte
	c.do("GET", "audio?id="+s.ID, nil, &b)
	if string(b) != "0123456789abcdefghijklm" || a.radio.now[s.ID] != "Wren - Don't Melt" {
		t.Errorf("%q %q", b, a.radio.now[s.ID])
	}
	if len(openRadio(a).stations) != 1 {
		t.Error("not kept")
	}
}

func TestEdit(t *testing.T) {
	ff, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("no ffmpeg")
	}
	sound := func(p string) string {
		out, err := exec.Command(ff, "-v", "error", "-i", p, "-map", "0:a", "-f", "md5", "-").CombinedOutput()
		if err != nil {
			t.Fatal(p, string(out))
		}
		return string(out)
	}
	a, c, music := start(t)
	var pic bytes.Buffer
	png.Encode(&pic, image.NewRGBA(image.Rect(0, 0, 300, 300)))
	str := func(s string) *string { return &s }
	for _, x := range [][]string{{"three.mp3", "-id3v2_version", "3", "-metadata", "comment=stay", "-metadata", "composer=Bach"}, {"four.mp3", "-id3v2_version", "4", "-metadata", "composer=Bach"}, {"none.mp3", "-id3v2_version", "0", "-write_id3v1", "0"}, {"x.flac", "-metadata", "composer=Bach"}, {"x.m4a"}} {
		p := filepath.Join(music, x[0])
		cmd := append([]string{"-v", "error", "-f", "lavfi", "-i", "sine=440:duration=3", "-metadata", "title=Old", "-metadata", "artist=Nobody", "-metadata", "date=1999"}, x[1:]...)
		if out, err := exec.Command(ff, append(cmd, p)...).CombinedOutput(); err != nil {
			t.Fatal(string(out))
		}
	}
	os.WriteFile(filepath.Join(music, "broken.mp3"), []byte("ID3\x03\x00\x00\x7f\x7f\x7f\x7fnothing"), 0o600)
	a.lib.scan()
	pl, _ := a.lists.save(Playlist{Name: "All", Tracks: []string{trackID(filepath.Join(music, "three.mp3"))}})
	for _, n := range []string{"three.mp3", "four.mp3", "none.mp3", "x.flac", "x.m4a"} {
		p := filepath.Join(music, n)
		id := trackID(p)
		before := sound(p)
		var out struct {
			Done, Only int
			Problems   []string
			Moved      map[string]string
		}
		ask := map[string]any{"songs": map[string]change{id: {Title: str("The Earth  Spins ünd 月"), Artist: str("Horrible Histories"), Album: str("Songs"), No: str("7"), Year: str("2009")}}, "cover": pic.Bytes()}
		c.do("POST", "edit", ask, &out)
		if out.Done != 1 || len(out.Problems) > 0 || (n == "x.m4a") != (out.Only == 1) {
			t.Fatal(n, out)
		}
		x, _ := a.lib.get(id)
		if x.Title != "The Earth Spins ünd 月" || x.Artist != "Horrible Histories" || x.No != 7 || x.Year != 2009 || x.Album != "Songs" {
			t.Errorf("%s: %+v", n, x)
		}
		if sound(p) != before {
			t.Error(n, "sounds different")
		}
		if n != "x.m4a" {
			if !x.Cover || !bytes.Equal(ownCover(p), pic.Bytes()) {
				t.Error(n, "cover")
			}
			probe, _ := exec.Command("ffprobe", "-v", "error", "-show_entries", "format_tags", "-of", "default=nw=1", p).Output()
			if !strings.Contains(string(probe), "The Earth Spins ünd 月") || n != "none.mp3" && !strings.Contains(string(probe), "Bach") {
				t.Error(n, "for others:", string(probe))
			}
		}
		// twice, and only one thing: the rest stays
		c.do("POST", "edit", map[string]any{"songs": map[string]change{id: {Artist: str("")}}}, &out)
		if x, _ = a.lib.get(id); x.Artist != "" || x.Title != "The Earth Spins ünd 月" || sound(p) != before {
			t.Errorf("%s: %+v", n, x)
		}
	}
	// another file name: playlists and history follow
	id := trackID(filepath.Join(music, "three.mp3"))
	var out struct {
		Problems []string
		Moved    map[string]string
	}
	c.do("POST", "edit", map[string]any{"songs": map[string]change{id: {}}, "files": map[string]string{id: "four"}}, &out)
	if len(out.Problems) != 1 {
		t.Error("over another file", out)
	}
	c.do("POST", "edit", map[string]any{"songs": map[string]change{id: {}}, "files": map[string]string{id: "../The: Earth?.mp3"}}, &out)
	now := out.Moved[id]
	if x, ok := a.lib.get(now); !ok || filepath.Dir(x.Path) != music || filepath.Base(x.Path) != "_The_ Earth_.mp3" {
		t.Error(out, x)
	}
	if p, _ := a.lists.get(pl.ID); p.Tracks[0] != now {
		t.Error("the playlist lost it")
	}
	n := len(a.lib.tracks)
	a.lib.scan()
	if x, _ := a.lib.get(trackID(filepath.Join(music, "x.m4a"))); len(a.lib.tracks) != n || x.Title != "The Earth Spins ünd 月" {
		t.Error("forgotten after a scan", n, len(a.lib.tracks), x)
	}
	bad := filepath.Join(music, "broken.mp3")
	was, _ := os.ReadFile(bad)
	c.do("POST", "edit", map[string]any{"songs": map[string]change{trackID(bad): {Title: str("X")}}}, nil)
	if left, _ := filepath.Glob(filepath.Join(music, ".europa-edit*")); len(left) > 0 {
		t.Error("left", left)
	}
	_ = was
}

type client struct {
	t    *testing.T
	base string
	c    *http.Client
	key  string
}

func (c client) do(method, what string, body, out any) int {
	c.t.Helper()
	var r io.Reader
	switch b := body.(type) {
	case nil:
	case []byte:
		r = bytes.NewReader(b)
	default:
		x, _ := json.Marshal(b)
		r = bytes.NewReader(x)
	}
	req, _ := http.NewRequest(method, c.base+"/api/"+what, r)
	if c.key != "" {
		req.Header.Set("Authorization", "Bearer "+c.key)
	} else {
		req.Header.Set("Origin", c.base)
	}
	res, err := c.c.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	switch o := out.(type) {
	case nil:
	case *[]byte:
		*o = b
	default:
		if err := json.Unmarshal(b, out); err != nil {
			c.t.Fatal(what, err, string(b))
		}
	}
	return res.StatusCode
}

func start(t *testing.T) (*App, client, string) {
	dir, music := t.TempDir(), t.TempDir()
	for i, n := range []string{"01 Conamara.wav", "02 Pwyll.wav", "03 Thera.wav"} {
		f, _ := os.Create(filepath.Join(music, n))
		if err := writeSong(f.Name(), "wav", tone(44100, 2, 16, 44100*(i+5), 200*float64(i+1), .4), song{Title: strings.TrimSuffix(n[3:], ".wav"), Artist: "Wren", Album: "Ice", No: i + 1, Of: 3}); err != nil {
			t.Fatal(err)
		}
		f.Close()
	}
	a := newApp(dir, "")
	srv := httptest.NewServer(a)
	t.Cleanup(srv.Close)
	u, _ := url.Parse(srv.URL)
	fmt.Sscan(u.Port(), &a.port)
	jar, _ := cookiejar.New(nil)
	c := client{t, srv.URL, &http.Client{Jar: jar}, ""}
	if s := c.do("GET", "library", nil, nil); s != 401 {
		t.Fatal("let in without a key", s)
	}
	r, err := c.c.Get(a.ticket())
	if err != nil {
		t.Fatal(err)
	}
	r.Body.Close()
	a.lib.addFolders([]string{music})
	a.lib.scan()
	return a, c, music
}

type libraryPage struct{ Tracks []Track }

func TestLibraryAndSharing(t *testing.T) {
	a, c, music := start(t)
	var l libraryPage
	c.do("GET", "library", nil, &l)
	if len(l.Tracks) != 3 || l.Tracks[1].Title != "Pwyll" || l.Tracks[1].Artist != "Wren" || math.Abs(l.Tracks[1].Length-6) > .01 || l.Tracks[1].Rate != 44100 {
		t.Fatalf("%+v", l)
	}
	var p Playlist
	c.do("POST", "playlists/save", Playlist{Name: "Night", Tracks: []string{l.Tracks[2].ID, l.Tracks[0].ID}}, &p)
	var m3u []byte
	c.do("GET", "playlists/export?id="+p.ID, nil, &m3u)
	if !strings.Contains(string(m3u), "#EXTINF:7,Wren - Thera\n") {
		t.Error(string(m3u))
	}
	var in struct {
		ID      string
		Missing int
	}
	c.do("POST", "playlists/import?name=Back", []byte(strings.ReplaceAll(string(m3u), music, "/elsewhere/"+filepath.Base(music))+"gone.mp3\n"), &in)
	if q, _ := a.lists.get(in.ID); in.Missing != 1 || fmt.Sprint(q.Tracks) != fmt.Sprint(p.Tracks) {
		t.Error(in, q)
	}

	srv := httptest.NewServer(http.HandlerFunc(a.share.serve))
	defer srv.Close()
	ph := client{t, srv.URL, &http.Client{}, "none"}
	if s := ph.do("GET", "library", nil, nil); s != 401 {
		t.Fatal("a stranger got in", s)
	}
	code := a.share.newCode(false)
	if s := ph.do("POST", "pair", map[string]any{"code": "AAAA-AAAA"}, nil); s != 403 {
		t.Fatal("wrong code", s)
	}
	var k struct{ Key string }
	ph.key = " " // the app has none yet
	ph.do("POST", "pair", map[string]any{"code": strings.ToLower(code), "name": "Juniper's phone"}, &k)
	if k.Key == "" {
		t.Fatal("the app couldn't connect")
	}
	if s := ph.do("POST", "pair", map[string]any{"code": code}, nil); s != 403 {
		t.Fatal("a code works only once", s)
	}
	ph.key = k.Key
	var b []byte
	if s := ph.do("GET", "audio?id="+l.Tracks[0].ID, nil, &b); s != 200 || string(b[:4]) != "RIFF" {
		t.Fatal(s)
	}
	for _, x := range []string{"GET settings-x", "POST quit", "POST folders/add?path=C:/", "GET share", "GET lastfm", "POST disc/eject", "POST show?id=" + l.Tracks[0].ID, "POST skins/add?name=x"} {
		m, w, _ := strings.Cut(x, " ")
		if s := ph.do(m, w, nil, nil); s != 404 {
			t.Error("a phone could", x, s)
		}
	}
	saved, _ := os.ReadFile(filepath.Join(a.dir, "sharing.json"))
	if strings.Contains(string(saved), k.Key) {
		t.Error("the key itself is kept")
	}
	a.share.remove(a.share.state().Devices[0].ID)
	if s := ph.do("GET", "library", nil, nil); s != 401 {
		t.Fatal("still in", s)
	}
	// another page on this computer
	req, _ := http.NewRequest("POST", c.base+"/api/quit", nil)
	req.Header.Set("Origin", "http://127.0.0.1:9")
	if r, _ := c.c.Do(req); r.StatusCode != 403 {
		t.Error("another page got in", r.StatusCode)
	}

	// a drive that's unplugged keeps its songs; a deleted song goes
	os.Remove(filepath.Join(music, "02 Pwyll.wav"))
	a.lib.scan()
	if len(a.lib.tracks) != 2 {
		t.Error("deleted song stayed")
	}
	os.Rename(music, music+"-away")
	a.lib.scan()
	if len(a.lib.tracks) != 2 {
		t.Error("songs of an unplugged drive went")
	}
	os.Rename(music+"-away", music)
	if again := openLibrary(a.dir, a.tell); len(again.tracks) != 2 {
		t.Error("not kept")
	}
}

func TestRipAndBurn(t *testing.T) {
	a, c, music := start(t)
	a.pretend = music
	wait := func() jobState {
		for range 400 {
			time.Sleep(50 * time.Millisecond)
			if !a.disc.working() {
				break
			}
		}
		a.disc.mu.Lock()
		defer a.disc.mu.Unlock()
		return a.disc.job
	}
	kinds := []string{"flac", "wav"}
	if _, err := exec.LookPath("lame"); err == nil || onWindows {
		kinds = append(kinds, "mp3")
	}
	for _, kind := range kinds {
		out := t.TempDir()
		var no map[string]string
		c.do("POST", "disc/rip", ripAsk{Drive: "pretend", Artist: "Wren", Album: "Ice: Two", Year: "2026", Folder: out, Kind: kind, Tracks: []ripTrack{{2, "Pwyll?", ""}, {3, "Thera", "Theo"}}}, &no)
		if j := wait(); j.Error != "" || no["error"] != "" {
			t.Fatal(kind, j, no)
		}
		p := filepath.Join(out, "Wren", "Ice_ Two", "02 Pwyll_."+kind)
		i, err := os.Stat(p)
		if err != nil {
			t.Fatal(err)
		}
		x := readTrack(p, i)
		if x.Title != "Pwyll?" || x.Artist != "Wren" || x.Album != "Ice: Two" || x.No != 2 || math.Abs(x.Length-6) > .1 {
			t.Errorf("%s: %+v", kind, x)
		}
		p2 := strings.Replace(p, "02 Pwyll_", "03 Thera", 1)
		i2, _ := os.Stat(p2)
		if y := readTrack(p2, i2); y.Artist != "Theo" || y.AlbumArtist != "Wren" {
			t.Errorf("%s: %+v", kind, y)
		}
		if kind != "mp3" { // exactly the same sound as on the CD
			var one, two bytes.Buffer
			s1, _ := openAudio(filepath.Join(music, "02 Pwyll.wav"))
			s2, err := openAudio(p)
			if err != nil {
				t.Fatal(err)
			}
			toCD(&one, s1, a.disc.stopping)
			toCD(&two, s2, a.disc.stopping)
			s1.Close()
			s2.Close()
			if !bytes.Equal(one.Bytes(), two.Bytes()) {
				t.Error(kind, "isn't the same sound")
			}
		}
	}
	a.lib.addFolders([]string{music})
	a.lib.scan()
	var ids []string
	for _, n := range []string{"03 Thera.wav", "01 Conamara.wav"} {
		ids = append(ids, trackID(filepath.Join(music, n)))
	}
	c.do("POST", "disc/burn", map[string]any{"drive": "pretend", "tracks": ids}, nil)
	if j := wait(); j.Error != "" {
		t.Fatal(j)
	}
	b, err := os.ReadFile(filepath.Join(music, "burned", "01.wav"))
	if err != nil || (len(b)-44)%cdSector != 0 || len(b)-44 < 7*cdRate*4 {
		t.Error(err, len(b))
	}
}

func TestLastFM(t *testing.T) {
	a, c, _ := start(t)
	var got []url.Values
	answer := `{"token":"tok"}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		got = append(got, r.Form)
		io.WriteString(w, answer)
	}))
	defer srv.Close()
	old := lastfmURL
	lastfmURL = srv.URL
	defer func() { lastfmURL = old }()
	h := a.heard
	h.mu.Lock()
	h.Key, h.Secret = "k", "s"
	h.token = "tok"
	h.mu.Unlock()
	answer = `{"session":{"name":"wren","key":"sess"}}`
	c.do("POST", "lastfm/finish", nil, nil)
	if want := fmt.Sprintf("%x", md5.Sum([]byte("api_keykmethodauth.getSessiontokentoks"))); got[0].Get("api_sig") != want {
		t.Error("signature", got[0])
	}
	var st map[string]any
	c.do("GET", "lastfm", nil, &st)
	if st["user"] != "wren" {
		t.Fatal(st)
	}
	var l libraryPage
	c.do("GET", "library", nil, &l)
	a.lib.mu.Lock()
	a.lib.tracks[l.Tracks[0].ID].Length = 200
	a.lib.mu.Unlock()
	answer = `{"error":11,"message":"offline"}`
	at := time.Now().Unix() - 300
	play := []map[string]any{{"id": l.Tracks[0].ID, "at": at}}
	c.do("POST", "heard", play, nil)
	c.do("POST", "heard", play, nil) // sent twice, counted once
	time.Sleep(300 * time.Millisecond)
	if h.state()["waiting"] != 1 {
		t.Fatal("it should wait", h.state())
	}
	answer = `{"scrobbles":{}}`
	h.poke <- struct{}{}
	time.Sleep(300 * time.Millisecond)
	last := got[len(got)-1]
	if h.state()["waiting"] != 0 || last.Get("track[0]") != "Conamara" || last.Get("artist[0]") != "Wren" || last.Get("timestamp[0]") != fmt.Sprint(at) || last.Get("sk") != "sess" {
		t.Error(h.state(), last)
	}
	var p []play_
	c.do("GET", "heard", nil, &p)
	if len(p) != 1 {
		t.Error(p)
	}
}

type play_ = struct{ ID string }

func TestMeasure(t *testing.T) {
	ff, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("no ffmpeg")
	}
	dir := t.TempDir()
	for name, args := range map[string]string{"a.mp3": "-b:a 192k", "v.mp3": "-q:a 2", "x.ogg": "-c:a libvorbis", "x.opus": "", "a.m4a": "-c:a aac", "l.m4a": "-c:a alac", "x.wma": "", "x.aiff": "", "f.wav": "-c:a pcm_f32le", "t.wav": "-c:a pcm_s24le", "x.flac": "", "y.flac": "-compression_level 12 -sample_fmt s32", "x.wv": ""} {
		p := filepath.Join(dir, name)
		cmd := append([]string{"-v", "error", "-f", "lavfi", "-i", "sine=440:duration=12.5:sample_rate=48000", "-af", "volume=4", "-ac", "2", "-metadata", "title=Ice " + name, "-metadata", "artist=Mara"}, strings.Fields(args)...)
		if out, err := exec.Command(ff, append(cmd, p)...).CombinedOutput(); err != nil {
			t.Fatal(name, string(out))
		}
		i, _ := os.Stat(p)
		x := readTrack(p, i)
		if math.Abs(x.Length-12.5) > .15 {
			t.Errorf("%s: %.2f seconds", name, x.Length)
		}
		if x.Title != "Ice "+name {
			t.Errorf("%s: title %q", name, x.Title)
		}
		if isALAC(p) != (name == "l.m4a") {
			t.Error(name, "ALAC?")
		}
		a, err := openAudio(p)
		if err != nil {
			t.Error(name, err)
			continue
		}
		var b bytes.Buffer
		n, err := toCD(&b, a, func() bool { return false })
		a.Close()
		loud, rest := level(b.Bytes(), 440, 8000)
		if err != nil || math.Abs(float64(n)/4/cdRate-12.5) > .15 || math.Abs(loud-.353) > .02 || rest > .01 {
			t.Errorf("%s: %T %v, %.2f s, loudness %.3f, dirt %.4f", name, a, err, float64(n)/4/cdRate, loud, rest)
		} else {
			t.Logf("%s: %T fine", name, a)
		}
	}
}

func TestReleasePlaces(t *testing.T) {
	for url, want := range map[string]bool{
		"https://github.com/Nox-Requiem/Europa/releases/download/v1/Europa.exe": true,
		"https://github.com/AuroraDizon/Europa/releases/download/v1/Europa.exe": true,
		"https://github.com/Somebody/Europa/releases/download/v1/Europa.exe":    false,
		"https://example.com/Nox-Requiem/Europa/releases/download/v1/x":         false,
	} {
		if fromUs(url) != want {
			t.Errorf("%s: %v", url, !want)
		}
	}
}

// Before the move only the old address has releases, and after it the new one.
func TestReleaseMoves(t *testing.T) {
	was := releasesAPI
	defer func() { releasesAPI = was }()
	for _, home := range projects {
		var asked []string
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			asked = append(asked, r.URL.Path)
			if r.URL.Path != "/repos/"+home+"/releases/latest" {
				w.WriteHeader(404)
				return
			}
			io.WriteString(w, `not json`)
		}))
		releasesAPI = s.URL
		if err := (&Updates{}).look(); err == nil || err == errNoRelease {
			t.Errorf("%s wasn't found: %v, asked %v", home, err, asked)
		}
		s.Close()
	}
}
