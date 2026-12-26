package main

import (
	"bytes"
	"image"
	"io/fs"
	"net/http"
	"net/url"
	"strings"
)

// popState is what the small player on top of other windows shows. The page tells it whenever something
// changes; the drawing is in popout_windows.go.
type popState struct {
	On      bool    `json:"on"`
	Playing bool    `json:"playing"`
	Live    bool    `json:"live"` // radio: there is no song before or after
	Title   string  `json:"title"`
	Who     string  `json:"who"`
	Song    string  `json:"song"`  // whose cover to show,
	Video   string  `json:"video"` // or whose small picture
	Pos     float64 `json:"pos"`
	Len     float64 `json:"len"`
	Ice     string  `json:"ice"`
	Deep    string  `json:"deep"`
}

func (a *App) popAPI(w http.ResponseWriter, r *http.Request, what string) bool {
	if r.Method+" "+what != "POST popout" {
		return false
	}
	var s popState
	err := read(r, &s)
	if err == nil {
		popOut(a, s)
	}
	done(w, err)
	return true
}

func (a *App) hasWindow() bool { a.mu.Lock(); defer a.mu.Unlock(); return len(a.windows) > 0 }

// popPicture is the cover, or Europa when there's none.
func (a *App) popPicture(s popState) image.Image {
	var b []byte
	if own := strings.TrimPrefix(s.Song, farOwn); own != s.Song {
		b, _ = a.lib.cover(own, true)
	} else if a.far.now().URL != "" && s.Video != "" {
		b = a.far.get("thumb?id=" + url.QueryEscape(s.Video))
	} else if a.far.now().URL != "" && s.Song != "" {
		b = a.far.get("cover?s=small&id=" + url.QueryEscape(s.Song))
	} else if s.Video != "" {
		b = a.videos.picture(s.Video)
	} else if s.Song != "" {
		if b, _ = a.lib.cover(s.Song, true); strings.HasPrefix(s.Song, "p_") {
			b = a.pods.cover(s.Song)
		} else if strings.HasPrefix(s.Song, "r_") {
			b = a.radio.cover(s.Song)
		}
	}
	if m, _, err := image.Decode(bytes.NewReader(b)); err == nil && len(b) > 0 {
		return m
	}
	b, _ = fs.ReadFile(webFS, "web/icon.png")
	m, _, err := image.Decode(bytes.NewReader(b))
	if err != nil {
		return image.NewRGBA(image.Rect(0, 0, 1, 1))
	}
	r := m.Bounds() // only the moon, without the logo's ring
	r = r.Inset(r.Dx() * 105 / 1000)
	return m.(interface {
		SubImage(image.Rectangle) image.Image
	}).SubImage(r)
}

func hexColor(s string, or [3]float64) [3]float64 {
	s = strings.TrimPrefix(s, "#")
	if len(s) != 6 {
		return or
	}
	var c [3]float64
	for i := range 6 {
		v := strings.IndexByte("0123456789abcdef", s[i]|0x20)
		if v < 0 {
			return or
		}
		c[i/2] = c[i/2]*16 + float64(v)
	}
	return c
}
