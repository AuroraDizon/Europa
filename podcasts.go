package main

// Podcasts: their feeds, episodes and pictures. An episode has an ID that starts with p_, and plays the same
// way a song does, on every device. Also how far each episode and audiobook has been heard.

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"image"
	"image/jpeg"
	"io"
	"net/http"
	"net/mail"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/image/draw"
)

type episode struct {
	ID    string  `json:"id"`
	Title string  `json:"t"`
	Show  string  `json:"a"`
	At    int64   `json:"at"`
	Len   float64 `json:"len,omitempty"`
	About string  `json:"about,omitempty"`
	URL   string  `json:"url"`
}

type show struct {
	ID       string    `json:"id"`
	URL      string    `json:"url"`
	Title    string    `json:"t"`
	By       string    `json:"by,omitempty"`
	About    string    `json:"about,omitempty"`
	Picture  string    `json:"picture,omitempty"`
	Checked  time.Time `json:"checked"`
	Problem  string    `json:"problem,omitempty"`
	Episodes []episode `json:"-"`
}

type progress struct {
	Pos  float64 `json:"pos"`
	Len  float64 `json:"len,omitempty"`
	At   int64   `json:"at"`
	Done bool    `json:"done,omitempty"`
}

type Podcasts struct {
	app   *App
	mu    sync.Mutex
	shows []*show
	heard map[string]progress
	saved time.Time
}

func openPodcasts(a *App) *Podcasts {
	p := &Podcasts{app: a, shows: load[[]*show](a.dir, "podcasts"), heard: load[map[string]progress](a.dir, "progress")}
	if p.heard == nil {
		p.heard = map[string]progress{}
	}
	for _, s := range p.shows {
		s.Episodes = load[[]episode](p.dir(), s.ID)
	}
	go func() {
		for {
			p.refresh(false)
			select {
			case <-a.quit:
				return
			case <-time.After(20 * time.Minute):
			}
		}
	}()
	return p
}

func (p *Podcasts) dir() string {
	d := filepath.Join(p.app.dir, "podcasts")
	os.MkdirAll(d, 0o700)
	return d
}

func shortID(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:8]) }

// ---- reading a feed

type feed struct {
	Channel struct {
		Title  string   `xml:"title"`
		About  string   `xml:"description"`
		Author string   `xml:"http://www.itunes.com/dtds/podcast-1.0.dtd author"`
		Images []xmlPic `xml:"image"`
		Items  []struct {
			Title string `xml:"title"`
			GUID  string `xml:"guid"`
			Date  string `xml:"pubDate"`
			About string `xml:"description"`
			Long  string `xml:"http://purl.org/rss/1.0/modules/content/ encoded"`
			Dur   string `xml:"http://www.itunes.com/dtds/podcast-1.0.dtd duration"`
			Files []struct {
				URL  string `xml:"url,attr"`
				Kind string `xml:"type,attr"`
			} `xml:"enclosure"`
		} `xml:"item"`
	} `xml:"channel"`
}
type xmlPic struct {
	Href string `xml:"href,attr"` // Apple's kind
	URL  string `xml:"url"`       // the ordinary kind
}

var marks = regexp.MustCompile(`(?s)<(script|style).*?</(script|style)>|<[^>]*>`)
var breaks = regexp.MustCompile(`(?i)<(br|/p|/li|/h\d)[^>]*>`)
var gaps = regexp.MustCompile(`\n\s*\n\s*`)

func words(s string, n int) string {
	s = html.UnescapeString(marks.ReplaceAllString(breaks.ReplaceAllString(s, "\n"), ""))
	return clip(gaps.ReplaceAllString(strings.TrimSpace(s), "\n\n"), n)
}

func seconds(s string) (t float64) {
	for _, x := range strings.Split(strings.TrimSpace(s), ":") {
		n, err := strconv.ParseFloat(x, 64)
		if err != nil || n < 0 {
			return 0
		}
		t = t*60 + n
	}
	return
}

func readFeed(b []byte, link string) (*show, error) {
	d := xml.NewDecoder(bytes.NewReader(b))
	d.Strict = false
	d.Entity = xml.HTMLEntity
	d.CharsetReader = func(name string, r io.Reader) (io.Reader, error) { // old feeds; their letters are one byte each
		b, err := io.ReadAll(r)
		if strings.EqualFold(name, "utf-8") || strings.EqualFold(name, "us-ascii") {
			return bytes.NewReader(b), err
		}
		var s strings.Builder
		for _, c := range b {
			s.WriteRune(rune(c))
		}
		return strings.NewReader(s.String()), err
	}
	var f feed
	if err := d.Decode(&f); err != nil || f.Channel.Title == "" {
		return nil, errors.New("There's no podcast at that address.")
	}
	c := f.Channel
	s := &show{ID: shortID(link), URL: link, Title: words(c.Title, 200), By: words(c.Author, 200), About: words(c.About, 3000), Checked: time.Now()}
	for _, p := range c.Images {
		if p.Href != "" {
			s.Picture = p.Href
			break
		}
		if s.Picture == "" {
			s.Picture = strings.TrimSpace(p.URL)
		}
	}
	seen := map[string]bool{}
	for _, i := range c.Items {
		file := ""
		for _, x := range i.Files {
			if u, err := url.Parse(strings.TrimSpace(x.URL)); err == nil && (u.Scheme == "http" || u.Scheme == "https") && !strings.HasPrefix(x.Kind, "video/") && !strings.HasPrefix(x.Kind, "image/") {
				file = u.String()
				break
			}
		}
		if file == "" {
			continue
		}
		key := strings.TrimSpace(i.GUID)
		if key == "" {
			key = file
		}
		e := episode{ID: "p_" + shortID(link+" "+key), Title: words(i.Title, 300), Show: s.Title, Len: seconds(i.Dur), URL: file}
		if e.About = i.About; len(i.Long) > len(e.About) {
			e.About = i.Long
		}
		e.About = words(e.About, 2500)
		if t, err := mail.ParseDate(strings.TrimSpace(i.Date)); err == nil {
			e.At = t.Unix()
		}
		if e.Title == "" {
			e.Title = "Episode"
		}
		if !seen[e.ID] {
			seen[e.ID] = true
			s.Episodes = append(s.Episodes, e)
		}
	}
	if len(s.Episodes) == 0 {
		return nil, errors.New("That feed has no episodes to listen to.")
	}
	slices.SortStableFunc(s.Episodes, func(a, b episode) int { return int(b.At - a.At) })
	return s, nil
}

func grab(u string, most int64) ([]byte, string, error) {
	r, err := ask(u)
	if err != nil {
		return nil, "", errors.New("That address can't be reached.")
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return nil, "", fmt.Errorf("That address gives an error (%d).", r.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(r.Body, most))
	return b, r.Request.URL.String(), err
}

var (
	appleID    = regexp.MustCompile(`/id(\d{5,})`)
	feedInPage = regexp.MustCompile(`(?i)<link[^>]+type=["']application/rss\+xml["'][^>]*>`)
	hrefIn     = regexp.MustCompile(`(?i)href=["']([^"']+)["']`)
	appleAt    = "https://itunes.apple.com"
)

type foundShow struct {
	Title   string `json:"t"`
	By      string `json:"by"`
	URL     string `json:"url"`
	Picture string `json:"-"`
}

func askApple(what string) ([]foundShow, error) {
	b, _, err := grab(appleAt+what, 8<<20)
	if err != nil {
		return nil, errors.New("The podcast list can't be reached. Is there an internet connection?")
	}
	var v struct {
		Results []struct{ CollectionName, ArtistName, FeedURL string }
	}
	json.Unmarshal(b, &v)
	out := []foundShow{}
	for _, x := range v.Results {
		if x.FeedURL != "" {
			out = append(out, foundShow{Title: x.CollectionName, By: x.ArtistName, URL: x.FeedURL})
		}
	}
	return out, nil
}

// add takes the address of a feed, of a podcast's own page, or of its page at Apple.
func (p *Podcasts) add(s string) (*show, error) {
	s = strings.TrimSpace(s)
	for _, x := range []string{"feed:", "podcast:", "pcast:"} {
		s = strings.TrimPrefix(s, x)
	}
	s = strings.TrimPrefix(s, "//")
	if !strings.Contains(s, "://") {
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil || u.Host == "" || u.Scheme != "http" && u.Scheme != "https" {
		return nil, errors.New("That isn't an address. A podcast's address is often called its RSS feed.")
	}
	switch h := u.Hostname(); {
	case strings.HasSuffix(h, "spotify.com"):
		return nil, errors.New("Spotify doesn't let other players in. Search for the podcast's name here instead: most are found.")
	case strings.HasSuffix(h, "apple.com"):
		m := appleID.FindStringSubmatch(u.Path)
		if m == nil {
			return nil, errors.New("That isn't the page of a podcast.")
		}
		l, err := askApple("/lookup?entity=podcast&id=" + m[1])
		if err != nil {
			return nil, err
		}
		if len(l) == 0 {
			return nil, errors.New("Apple doesn't say where that podcast comes from.")
		}
		s = l[0].URL
	}
	b, at, err := grab(s, 40<<20)
	if err != nil {
		return nil, err
	}
	x, err := readFeed(b, s)
	if err != nil {
		for _, l := range feedInPage.FindAllString(string(b[:min(len(b), 1<<20)]), 3) { // a page that says where its feed is
			h := hrefIn.FindStringSubmatch(l)
			base, _ := url.Parse(at)
			if h == nil || base == nil {
				continue
			}
			if to, e := base.Parse(html.UnescapeString(h[1])); e == nil {
				if b, _, e := grab(to.String(), 40<<20); e == nil {
					if y, e := readFeed(b, to.String()); e == nil {
						x, err = y, nil
						break
					}
				}
			}
		}
	}
	if err != nil {
		return nil, err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if i := slices.IndexFunc(p.shows, func(y *show) bool { return y.ID == x.ID }); i >= 0 {
		p.shows[i] = x
	} else {
		p.shows = append(p.shows, x)
	}
	save(p.dir(), x.ID, x.Episodes)
	if err := saveKept(p.app.dir, "podcasts", p.shows); err != nil {
		return nil, errors.New("The podcast couldn't be saved. " + err.Error())
	}
	go p.app.tell("podcasts", nil)
	return x, nil
}

// refresh looks for new episodes, of each podcast at most once an hour unless it's asked for.
var podcastID = regexp.MustCompile(`^[a-f0-9]{8,64}$`)

func (p *Podcasts) refresh(now bool) {
	if f := p.app.far; f.home().URL != "" { // the home looks for new episodes; this one only while it's away
		f.mu.Lock()
		lately := time.Since(f.pulled) < 2*time.Hour
		f.mu.Unlock()
		if lately {
			return
		}
	}
	p.mu.Lock()
	all := slices.Clone(p.shows)
	p.mu.Unlock()
	changed := false
	for _, s := range all {
		if !now && time.Since(s.Checked) < time.Hour {
			continue
		}
		b, _, err := grab(s.URL, 40<<20)
		var x *show
		if err == nil {
			x, err = readFeed(b, s.URL)
		}
		p.mu.Lock()
		if i := slices.IndexFunc(p.shows, func(y *show) bool { return y.ID == s.ID }); i >= 0 {
			if err != nil {
				y := *s
				y.Checked, y.Problem = time.Now(), err.Error()
				p.shows[i] = &y
			} else {
				p.shows[i] = x
				save(p.dir(), x.ID, x.Episodes)
			}
			changed = true
		}
		p.mu.Unlock()
	}
	if changed {
		p.mu.Lock()
		save(p.app.dir, "podcasts", p.shows)
		p.mu.Unlock()
		p.app.tell("podcasts", nil)
	}
}

// ---- playing

func (p *Podcasts) find(id string) (e episode, s *show, ok bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, s := range p.shows {
		for _, e := range s.Episodes {
			if e.ID == id {
				return e, s, true
			}
		}
	}
	return
}

var longOnes = &http.Client{Transport: &http.Transport{ResponseHeaderTimeout: 30 * time.Second, IdleConnTimeout: time.Minute}}

// audio passes an episode on from where it's published.
func (p *Podcasts) audio(w http.ResponseWriter, r *http.Request, id string) {
	e, _, ok := p.find(id)
	if !ok {
		fail(w, 404, "That episode isn't there any more.")
		return
	}
	req, err := http.NewRequestWithContext(r.Context(), "GET", e.URL, nil)
	if err != nil {
		fail(w, 502, "That episode has no working address.")
		return
	}
	req.Header.Set("User-Agent", "Europa/"+appVersion)
	req.Header.Set("Accept-Encoding", "identity")
	if x := r.Header.Get("Range"); x != "" {
		req.Header.Set("Range", x)
	}
	res, err := longOnes.Do(req)
	if err != nil {
		fail(w, 502, "The episode can't be reached. Is there an internet connection?")
		return
	}
	defer res.Body.Close()
	if res.StatusCode != 200 && res.StatusCode != 206 && res.StatusCode != 416 {
		fail(w, 502, fmt.Sprintf("The podcast's maker doesn't give this episode (%d).", res.StatusCode))
		return
	}
	kind := res.Header.Get("Content-Type")
	if !strings.HasPrefix(kind, "audio/") {
		kind = "audio/mpeg"
	}
	w.Header().Set("Content-Type", kind)
	for _, h := range []string{"Content-Length", "Content-Range", "Accept-Ranges"} {
		if v := res.Header.Get(h); v != "" {
			w.Header().Set(h, v)
		}
	}
	w.WriteHeader(res.StatusCode)
	io.Copy(w, res.Body)
}

// cover is a podcast's picture, by the ID of an episode or of the podcast.
func (p *Podcasts) cover(id string) []byte {
	p.mu.Lock()
	i := slices.IndexFunc(p.shows, func(s *show) bool { return "p_"+s.ID == id })
	var s *show
	if i >= 0 {
		s = p.shows[i]
	}
	p.mu.Unlock()
	if s == nil {
		if _, s, _ = p.find(id); s == nil {
			return nil
		}
	}
	kept := filepath.Join(p.dir(), s.ID+"-"+shortID(s.Picture)+".jpg")
	if b, err := os.ReadFile(kept); err == nil {
		return b
	}
	if s.Picture == "" {
		return nil
	}
	b, _, err := grab(s.Picture, 25<<20)
	if err != nil {
		return nil
	}
	if c, _, err := image.DecodeConfig(bytes.NewReader(b)); err != nil || c.Width*c.Height > 60e6 {
		return nil
	}
	m, _, err := image.Decode(bytes.NewReader(b))
	if err != nil {
		return nil
	}
	k := min(1, 500/float64(max(1, min(m.Bounds().Dx(), m.Bounds().Dy()))))
	d := image.NewRGBA(image.Rect(0, 0, max(1, int(float64(m.Bounds().Dx())*k)), max(1, int(float64(m.Bounds().Dy())*k))))
	draw.CatmullRom.Scale(d, d.Bounds(), m, m.Bounds(), draw.Src, nil)
	var out bytes.Buffer
	if jpeg.Encode(&out, d, &jpeg.Options{Quality: 86}) != nil {
		return nil
	}
	swapIn(kept, out.Bytes())
	return out.Bytes()
}

// at writes down how far something has been heard.
func (p *Podcasts) at(id string, pos, length float64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	h := progress{Pos: max(0, pos), Len: length, At: time.Now().Unix()}
	if h.Len == 0 {
		h.Len = p.heard[id].Len
	}
	h.Done = h.Len > 0 && h.Pos > h.Len-max(20, h.Len*.015)
	p.heard[id] = h
	if len(p.heard) > 20000 { // the oldest is forgotten
		old := ""
		for k, x := range p.heard {
			if old == "" || x.At < p.heard[old].At {
				old = k
			}
		}
		delete(p.heard, old)
	}
	save(p.app.dir, "progress", p.heard)
}

func (p *Podcasts) api(w http.ResponseWriter, r *http.Request, what string) bool {
	q := r.URL.Query()
	id := q.Get("id")
	switch r.Method + " " + what {
	case "GET podcasts":
		type row struct {
			show
			Count int   `json:"count"`
			Last  int64 `json:"last"`
		}
		rows, fresh := []row{}, []episode{}
		p.mu.Lock()
		for _, s := range p.shows {
			o := row{show: *s, Count: len(s.Episodes)}
			if len(s.Episodes) > 0 {
				o.Last = s.Episodes[0].At
			}
			o.About = ""
			rows = append(rows, o)
			for _, e := range s.Episodes[:min(8, len(s.Episodes))] {
				e.About = ""
				fresh = append(fresh, e)
			}
		}
		p.mu.Unlock()
		slices.SortFunc(rows, func(a, b row) int { return strings.Compare(strings.ToLower(a.Title), strings.ToLower(b.Title)) })
		slices.SortStableFunc(fresh, func(a, b episode) int { return int(b.At - a.At) })
		reply(w, 200, map[string]any{"shows": rows, "fresh": fresh[:min(40, len(fresh))]})
	case "GET podcasts/show":
		p.mu.Lock()
		i := slices.IndexFunc(p.shows, func(s *show) bool { return s.ID == id })
		var s show
		if i >= 0 {
			s = *p.shows[i]
		}
		p.mu.Unlock()
		if i < 0 {
			fail(w, 404, "That podcast isn't in the list any more.")
			return true
		}
		reply(w, 200, map[string]any{"show": s, "episodes": s.Episodes})
	case "GET podcasts/episodes":
		out := []episode{}
		for _, x := range strings.Split(q.Get("ids"), ",") {
			if e, _, ok := p.find(x); ok && len(out) < 500 {
				out = append(out, e)
			}
		}
		reply(w, 200, out)
	case "GET podcasts/search":
		l, err := askApple("/search?media=podcast&limit=25&term=" + url.QueryEscape(clip(q.Get("q"), 100)))
		if err != nil {
			done(w, err)
			return true
		}
		reply(w, 200, l)
	case "POST podcasts/add":
		var ask struct{ URL string }
		if err := read(r, &ask); err != nil {
			done(w, err)
			return true
		}
		s, err := p.add(ask.URL)
		if err != nil {
			done(w, err)
			return true
		}
		reply(w, 200, map[string]any{"id": s.ID, "t": s.Title, "count": len(s.Episodes)})
	case "POST podcasts/remove":
		p.mu.Lock()
		p.shows = slices.DeleteFunc(slices.Clone(p.shows), func(s *show) bool { return s.ID == id })
		err := saveKept(p.app.dir, "podcasts", p.shows)
		p.mu.Unlock()
		done(w, err)
		p.app.tell("podcasts", nil)
	case "POST podcasts/refresh":
		p.refresh(true)
		done(w, nil)
	case "GET progress":
		p.mu.Lock()
		b, _ := json.Marshal(p.heard)
		p.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.Write(b)
	case "POST progress":
		var ask struct {
			ID       string
			Pos, Len float64
			Clear    []string
		}
		if err := read(r, &ask); err != nil {
			done(w, err)
			return true
		}
		if len(ask.Clear) > 0 {
			p.mu.Lock()
			for _, x := range ask.Clear {
				delete(p.heard, x)
			}
			save(p.app.dir, "progress", p.heard)
			p.mu.Unlock()
		} else if len(ask.ID) > 0 && len(ask.ID) < 40 {
			p.at(ask.ID, ask.Pos, ask.Len)
		}
		done(w, nil)
	case "POST books": // these songs' folders hold audiobooks, or don't
		var ask struct {
			IDs    []string
			Folder string
			On     bool
		}
		if err := read(r, &ask); err != nil {
			done(w, err)
			return true
		}
		p.app.lib.markBooks(ask.IDs, ask.Folder, ask.On)
		p.app.tell("scan", map[string]any{"busy": false, "found": 0})
		done(w, nil)
	default:
		return false
	}
	return true
}
