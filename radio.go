package main

// Internet radio: stations by their address, or found by name in the free Radio Browser list. A station
// has an ID that starts with r_ and plays like a song without an end.

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"image"
	"image/jpeg"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"

	"golang.org/x/image/draw"
)

type station struct {
	ID      string `json:"id"`
	Name    string `json:"t"`
	About   string `json:"a,omitempty"`
	URL     string `json:"url"`
	Picture string `json:"picture,omitempty"`
	UUID    string `json:"uuid,omitempty"`
}

type Radio struct {
	app      *App
	mu       sync.Mutex
	stations []station
	now      map[string]string // what each says it's playing
}

func openRadio(a *App) *Radio {
	return &Radio{app: a, stations: load[[]station](a.dir, "radio"), now: map[string]string{}}
}

func (r *Radio) find(id string) (station, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	i := slices.IndexFunc(r.stations, func(s station) bool { return s.ID == id })
	if i < 0 {
		return station{}, false
	}
	return r.stations[i], true
}

func tune(u string, names bool, r *http.Request) (*http.Response, error) {
	req, err := http.NewRequest("GET", u, nil)
	if err != nil {
		return nil, errors.New("That isn't an address.")
	}
	if r != nil {
		req = req.WithContext(r.Context())
	}
	req.Header.Set("User-Agent", "Europa/"+appVersion)
	if names {
		req.Header.Set("Icy-MetaData", "1")
	}
	res, err := longOnes.Do(req)
	if err != nil {
		return nil, errors.New("The station can't be reached.")
	}
	if res.StatusCode != 200 {
		res.Body.Close()
		return nil, errors.New("The station doesn't answer.")
	}
	return res, nil
}

var listLine = regexp.MustCompile(`(?im)^(?:file\d+\s*=\s*)?(https?://\S+)`)

// add takes a stream's address, or that of a little file (.pls, .m3u) that names it.
func (r *Radio) add(s station) (station, error) {
	s.URL = strings.TrimSpace(s.URL)
	if !strings.Contains(s.URL, "://") {
		s.URL = "http://" + s.URL
	}
	if u, err := url.Parse(s.URL); err != nil || u.Host == "" || u.Scheme != "http" && u.Scheme != "https" {
		return s, errors.New("That isn't an address. A station's address is often called its stream.")
	}
	for range 3 {
		res, err := tune(s.URL, false, nil)
		if err != nil {
			return s, err
		}
		kind := strings.ToLower(res.Header.Get("Content-Type"))
		if s.Name == "" {
			s.Name = words(res.Header.Get("Icy-Name"), 100)
		}
		if s.About == "" {
			s.About = words(res.Header.Get("Icy-Genre"), 100)
		}
		if (strings.HasPrefix(kind, "audio/") || strings.HasPrefix(kind, "application/ogg")) && !strings.Contains(kind, "mpegurl") && !strings.Contains(kind, "scpls") {
			res.Body.Close()
			break
		}
		b, _ := io.ReadAll(io.LimitReader(res.Body, 64<<10))
		res.Body.Close()
		m := listLine.FindSubmatch(b)
		if bytes.Contains(b, []byte("#EXT-X-")) {
			return s, errors.New("That station sends in a way (HLS) that Europa doesn't play yet. Many stations have a second address, for MP3 or AAC.")
		}
		if m == nil || strings.Contains(kind, "html") {
			return s, errors.New("That's a web page, not a station's stream. Try searching for the station's name.")
		}
		s.URL = string(m[1])
	}
	if s.Name == "" {
		u, _ := url.Parse(s.URL)
		s.Name = u.Hostname()
	}
	s.Name, s.About = clip(s.Name, 100), clip(s.About, 120)
	s.ID = "r_" + shortID(s.URL)
	r.mu.Lock()
	defer r.mu.Unlock()
	if i := slices.IndexFunc(r.stations, func(x station) bool { return x.ID == s.ID }); i >= 0 {
		r.stations[i] = s
	} else {
		r.stations = append(r.stations, s)
	}
	return s, saveKept(r.app.dir, "radio", r.stations)
}

var radioList = []string{"https://de1.api.radio-browser.info", "https://de2.api.radio-browser.info", "https://fi1.api.radio-browser.info"}

func (r *Radio) search(q string) ([]station, error) {
	out := []station{}
	seen := map[string]bool{}
	worked := false
	for _, by := range []string{"name", "tag"} {
		for _, at := range radioList {
			b, _, err := grab(at+"/json/stations/search?limit=30&hidebroken=true&order=clickcount&reverse=true&"+by+"="+url.QueryEscape(clip(q, 80)), 8<<20)
			if err != nil {
				continue
			}
			worked = true
			var l []struct {
				Name, Country, Tags, Codec, Favicon, StationUUID string
				URL                                              string `json:"url_resolved"`
				HLS, Bitrate                                     int
			}
			json.Unmarshal(b, &l)
			for _, x := range l {
				if x.HLS == 1 || x.URL == "" || seen[x.URL] || len(out) >= 40 {
					continue
				}
				seen[x.URL] = true
				about := []string{}
				for _, t := range append([]string{x.Country}, strings.Split(x.Tags, ",")...) {
					if t = strings.TrimSpace(t); t != "" && len(about) < 3 {
						about = append(about, t)
					}
				}
				out = append(out, station{Name: words(x.Name, 100), About: strings.Join(about, " · "), URL: x.URL, Picture: x.Favicon, UUID: x.StationUUID})
			}
			break
		}
		if len(out) >= 12 {
			break
		}
	}
	if !worked {
		return nil, errors.New("The list of stations can't be reached. Is there an internet connection?")
	}
	return out, nil
}

var titleIn = regexp.MustCompile(`StreamTitle='(.*?)';`)

// audio passes the stream on, and reads what's playing out of it on the way.
func (r *Radio) audio(w http.ResponseWriter, q *http.Request, id string) {
	s, ok := r.find(id)
	if !ok {
		fail(w, 404, "That station isn't in the list any more.")
		return
	}
	res, err := tune(s.URL, true, q)
	if err != nil {
		fail(w, 502, err.Error())
		return
	}
	defer res.Body.Close()
	kind := strings.ToLower(res.Header.Get("Content-Type"))
	if strings.Contains(kind, "aac") {
		kind = "audio/aac"
	} else if !strings.HasPrefix(kind, "audio/") && !strings.HasPrefix(kind, "application/ogg") {
		kind = "audio/mpeg"
	}
	w.Header().Set("Content-Type", kind)
	w.WriteHeader(200)
	if s.UUID != "" { // the list likes to know what's listened to
		go func() {
			if x, err := ask(radioList[0] + "/json/url/" + url.PathEscape(s.UUID)); err == nil {
				x.Body.Close()
			}
		}()
	}
	fl, _ := w.(http.Flusher)
	every := 0
	for _, c := range res.Header.Get("Icy-Metaint") {
		if c < '0' || c > '9' || every > 1<<24 {
			every = 0
			break
		}
		every = every*10 + int(c-'0')
	}
	in := bufio.NewReaderSize(res.Body, 32<<10)
	buf := make([]byte, 8<<10)
	left := every
	for {
		n := len(buf)
		if every > 0 {
			n = min(n, left)
		}
		k, err := in.Read(buf[:n])
		if k > 0 {
			if _, e := w.Write(buf[:k]); e != nil {
				return
			}
			if fl != nil && in.Buffered() == 0 {
				fl.Flush()
			}
		}
		if err != nil {
			return
		}
		if every == 0 {
			continue
		}
		if left -= k; left > 0 {
			continue
		}
		left = every
		size, err := in.ReadByte()
		if err != nil {
			return
		}
		b := make([]byte, int(size)*16)
		if _, err := io.ReadFull(in, b); err != nil {
			return
		}
		if m := titleIn.FindSubmatch(b); m != nil {
			t := words(strings.ToValidUTF8(string(m[1]), ""), 200)
			r.mu.Lock()
			same := r.now[id] == t
			r.now[id] = t
			r.mu.Unlock()
			if !same {
				r.app.tell("radio", map[string]string{"id": id, "title": t})
			}
		}
	}
}

func (r *Radio) cover(id string) []byte {
	s, ok := r.find(id)
	if !ok || s.Picture == "" {
		return nil
	}
	kept := filepath.Join(r.app.dir, "radio-pictures", shortID(s.Picture)+".jpg")
	if b, err := os.ReadFile(kept); err == nil {
		return b
	}
	b, _, err := grab(s.Picture, 5<<20)
	if err != nil {
		return nil
	}
	if c, _, err := image.DecodeConfig(bytes.NewReader(b)); err != nil || c.Width*c.Height > 40e6 {
		return nil
	}
	m, _, err := image.Decode(bytes.NewReader(b))
	if err != nil {
		return nil
	}
	const side = 300 // on white, since most are made for that; the whole of it shows
	d := image.NewRGBA(image.Rect(0, 0, side, side))
	draw.Draw(d, d.Bounds(), image.White, image.Point{}, draw.Src)
	k := side / float64(max(m.Bounds().Dx(), m.Bounds().Dy()))
	x, y := int(float64(m.Bounds().Dx())*k), int(float64(m.Bounds().Dy())*k)
	draw.CatmullRom.Scale(d, image.Rect((side-x)/2, (side-y)/2, (side+x)/2, (side+y)/2), m, m.Bounds(), draw.Over, nil)
	var out bytes.Buffer
	if jpeg.Encode(&out, d, &jpeg.Options{Quality: 87}) != nil {
		return nil
	}
	if os.MkdirAll(filepath.Dir(kept), 0o700) == nil {
		swapIn(kept, out.Bytes())
	}
	return out.Bytes()
}

func (r *Radio) api(w http.ResponseWriter, q *http.Request, what string) bool {
	id := q.URL.Query().Get("id")
	switch q.Method + " " + what {
	case "GET radio":
		r.mu.Lock()
		l := append([]station{}, r.stations...)
		r.mu.Unlock()
		reply(w, 200, l)
	case "GET radio/now":
		r.mu.Lock()
		t := r.now[id]
		r.mu.Unlock()
		reply(w, 200, map[string]string{"title": t})
	case "GET radio/search":
		l, err := r.search(q.URL.Query().Get("q"))
		if err != nil {
			done(w, err)
			return true
		}
		reply(w, 200, l)
	case "POST radio/add":
		var s station
		if err := read(q, &s); err != nil {
			done(w, err)
			return true
		}
		s, err := r.add(s)
		if err != nil {
			done(w, err)
			return true
		}
		r.app.tell("radio", nil)
		reply(w, 200, s)
	case "POST radio/order":
		var ids []string
		if err := read(q, &ids); err != nil {
			done(w, err)
			return true
		}
		at := func(s station) int {
			if i := slices.Index(ids, s.ID); i >= 0 {
				return i
			}
			return len(ids)
		}
		r.mu.Lock()
		next := slices.Clone(r.stations)
		slices.SortStableFunc(next, func(a, b station) int { return at(a) - at(b) })
		r.stations = next
		err := saveKept(r.app.dir, "radio", next)
		r.mu.Unlock()
		done(w, err)
	case "POST radio/rename", "POST radio/remove":
		name := clip(q.URL.Query().Get("name"), 100)
		r.mu.Lock()
		next := slices.Clone(r.stations)
		if i := slices.IndexFunc(next, func(s station) bool { return s.ID == id }); i >= 0 {
			if what == "radio/remove" {
				next = slices.Delete(next, i, i+1)
			} else if name != "" {
				next[i].Name = name
			}
		}
		r.stations = next
		err := saveKept(r.app.dir, "radio", next)
		r.mu.Unlock()
		r.app.tell("radio", nil)
		done(w, err)
	default:
		return false
	}
	return true
}
