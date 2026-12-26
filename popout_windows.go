package main

// A small player on top of other windows, for when Europa isn't in front. It can be dragged anywhere, and
// stays there. The sound comes from Europa's window; the buttons are passed on to it.

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"runtime"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/image/draw"
	"golang.org/x/sys/windows"
)

const popW, popH = 428, 100

var (
	gdi32 = windows.NewLazySystemDLL("gdi32.dll")

	pRegisterClass  = user32.NewProc("RegisterClassExW")
	pCreateWindow   = user32.NewProc("CreateWindowExW")
	pDefWindowProc  = user32.NewProc("DefWindowProcW")
	pGetMessage     = user32.NewProc("GetMessageW")
	pDispatch       = user32.NewProc("DispatchMessageW")
	pSetTimer       = user32.NewProc("SetTimer")
	pLoadCursor     = user32.NewProc("LoadCursorW")
	pGetCursorPos   = user32.NewProc("GetCursorPos")
	pUpdateLayered  = user32.NewProc("UpdateLayeredWindow")
	pGetForeground  = user32.NewProc("GetForegroundWindow")
	pDrawText       = user32.NewProc("DrawTextW")
	pCreateDC       = gdi32.NewProc("CreateCompatibleDC")
	pCreateDIB      = gdi32.NewProc("CreateDIBSection")
	pCreateFont     = gdi32.NewProc("CreateFontW")
	pSelectObject   = gdi32.NewProc("SelectObject")
	pDeleteObject   = gdi32.NewProc("DeleteObject")
	pDeleteDC       = gdi32.NewProc("DeleteDC")
	pSetTextColor   = gdi32.NewProc("SetTextColor")
	pSetBkMode      = gdi32.NewProc("SetBkMode")
	pGdiFlush       = gdi32.NewProc("GdiFlush")
	pScreenToClient = user32.NewProc("ScreenToClient")
)

type popout struct {
	app  *App
	once sync.Once

	mu    sync.Mutex
	state popState
	at    time.Time // when state.Pos was true
	pic   image.Image
	key   string // which picture that is

	// only the window's own thread uses these
	h       uintptr
	showing bool
	hidden  bool // with its ✕, until Europa has been in front again
	hover   int
	place   winRect
	scaled  *image.RGBA
	scaledK string
}

var pop popout

func popOut(a *App, s popState) {
	pop.mu.Lock()
	pop.app = a
	pop.state, pop.at = s, time.Now()
	key := s.Song + "|" + s.Video
	fresh := s.On && key != pop.key
	pop.mu.Unlock()
	if !s.On {
		return // it notices by itself
	}
	pop.once.Do(func() { go pop.run() })
	if fresh {
		go func() {
			m := a.popPicture(s)
			pop.mu.Lock()
			pop.pic, pop.key = m, key
			pop.mu.Unlock()
		}()
	}
}

func (p *popout) run() {
	runtime.LockOSThread()
	p.hover = -1
	p.place = load[winRect](p.app.dir, "popout")
	name := wide("EuropaPopout")
	var self windows.Handle
	windows.GetModuleHandleEx(0, nil, &self)
	arrow, _, _ := pLoadCursor.Call(0, 32512)
	class := struct {
		size, style                        uint32
		proc                               uintptr
		extra1, extra2                     int32
		instance, icon, cursor, background uintptr
		menu, name                         *uint16
		small                              uintptr
	}{proc: syscall.NewCallback(p.proc), instance: uintptr(self), cursor: arrow, name: name}
	class.size = uint32(unsafe.Sizeof(class))
	pRegisterClass.Call(ptr(&class))
	const layered, topmost, tool, noActivate, popup = 0x80000, 0x8, 0x80, 0x08000000, 0x80000000
	p.h, _, _ = pCreateWindow.Call(layered|topmost|tool|noActivate, ptr(name), ptr(wide("Europa, small player")), popup, 0, 0, popW, popH, 0, 0, uintptr(self), 0)
	if p.h == 0 {
		return
	}
	pSetTimer.Call(p.h, 1, 200, 0)
	var m struct {
		hwnd   uintptr
		msg    uint32
		wp, lp uintptr
		time   uint32
		x, y   int32
		_      uint32
	}
	for {
		if r, _, _ := pGetMessage.Call(ptr(&m), 0, 0, 0); int32(r) <= 0 {
			return
		}
		pDispatch.Call(ptr(&m))
	}
}

// the buttons: previous, play, next, and the little ✕
var popKeys = [4][3]float64{{306, 50, 16}, {347, 50, 20}, {388, 50, 16}, {412, 14, 8}}

// keysFor gives the buttons for what's on; radio only has the middle one, further to the right.
func keysFor(live bool) [4][3]float64 {
	k := popKeys
	if live {
		k[0], k[2] = [3]float64{-99, -99, 0}, [3]float64{-99, -99, 0}
		k[1][0] = 376
	}
	return k
}

func (p *popout) hit(x, y float64) int {
	p.mu.Lock()
	live := p.state.Live
	p.mu.Unlock()
	for i, k := range keysFor(live) {
		if math.Hypot(x-k[0], y-k[1]) <= k[2]+3 {
			return i
		}
	}
	return -1
}

func (p *popout) under() int { // which button the mouse is on
	var at point
	pGetCursorPos.Call(ptr(&at))
	return p.onScreen(at)
}

type point struct{ x, y int32 }

func pointOf(lp uintptr) point { return point{int32(int16(lp)), int32(int16(lp >> 16))} }

func (p *popout) onScreen(at point) int {
	pScreenToClient.Call(p.h, ptr(&at))
	return p.inside(at)
}

func (p *popout) inside(at point) int {
	s := float64(scale(p.h)) / 96
	return p.hit(float64(at.x)/s, float64(at.y)/s)
}

func (p *popout) proc(h, msg, wp, lp uintptr) uintptr {
	switch msg {
	case 0x84: // WM_NCHITTEST: the buttons can be pressed, the rest moves it
		if p.onScreen(pointOf(lp)) >= 0 {
			return 1
		}
		return 2
	case 0x200: // WM_MOUSEMOVE
		if k := p.inside(pointOf(lp)); k != p.hover {
			p.hover = k
			p.paint()
		}
		return 0
	case 0x201: // WM_LBUTTONDOWN
		k := p.inside(pointOf(lp))
		if k == 3 {
			p.hidden = true
			p.look()
			return 0
		}
		if k >= 0 {
			p.app.tell("do", [3]string{"prev", "play", "next"}[k])
			if k == 1 { // shown at once
				p.mu.Lock()
				p.state.Pos, p.at = p.now(), time.Now()
				p.state.Playing = !p.state.Playing
				p.mu.Unlock()
			}
			p.paint()
		}
		return 0
	case 0xA3: // WM_NCLBUTTONDBLCLK: back to Europa
		raiseWindow()
		return 0
	case 0x232: // WM_EXITSIZEMOVE
		if r, ok := rectOf(h); ok {
			p.place = r
			save(p.app.dir, "popout", r)
		}
		return 0
	case 0x2E0: // WM_DPICHANGED: another screen
		p.paint()
		return 0
	case 0x113: // WM_TIMER
		p.look()
		return 0
	}
	r, _, _ := pDefWindowProc.Call(h, msg, wp, lp)
	return r
}

// now is how far the song is; p.mu is held.
func (p *popout) now() float64 {
	t := p.state.Pos
	if p.state.Playing {
		t += time.Since(p.at).Seconds()
	}
	if p.state.Len > 0 {
		t = min(t, p.state.Len)
	}
	return t
}

// look decides whether it's to be seen, and draws it.
func (p *popout) look() {
	front, _, _ := pGetForeground.Call()
	own := findWindow()
	p.mu.Lock()
	s := p.state
	p.mu.Unlock()
	if front == own && own != 0 {
		p.hidden = false
	}
	// one that was paused before Europa went to the back doesn't need to be seen
	show := s.On && s.Title != "" && !p.hidden && own != 0 && front != own && p.app.hasWindow() && (s.Playing || p.showing)
	if show != p.showing {
		if p.showing = show; !show {
			pShowWindow.Call(p.h, 0)
			return
		}
		p.put()
		p.paint()
		pShowWindow.Call(p.h, 4)                                       // without taking the keyboard
		pSetWindowPos.Call(p.h, ^uintptr(0), 0, 0, 0, 0, 0x1|0x2|0x10) // above everything
	}
	if show {
		p.hover = p.under()
		p.paint()
	}
}

// put places it where it was, or at first in the lower right corner.
func (p *popout) put() {
	r := p.place
	if m, _, _ := pMonitorAt.Call(ptr(&r), 0); m == 0 || r.R-r.L < 50 {
		m, _, _ := pMonitorOf.Call(findWindow(), 2)
		info := struct {
			size           uint32
			monitor, inner winRect
			flags          uint32
		}{size: 40}
		pMonitorInfo.Call(m, ptr(&info))
		k := scale(findWindow())
		r.L, r.T = info.inner.R-(popW+18)*k/96, info.inner.B-(popH+18)*k/96
	}
	pSetWindowPos.Call(p.h, 0, uintptr(r.L), uintptr(r.T), 0, 0, 0x1|0x4|0x10)
}

type canvas struct {
	w, h int
	s    float64 // pixels for each unit
	c    [][3]float64
	a    []float64
}

// over lays a color on every dot that shape says is covered. shape gives the distance to its edge, in units.
func (v *canvas) over(x0, y0, x1, y1 float64, col func(x, y float64) ([3]float64, float64), shape func(x, y float64) float64, solid bool) {
	for j := max(0, int(y0*v.s)-1); j < min(v.h, int(y1*v.s)+2); j++ {
		for i := max(0, int(x0*v.s)-1); i < min(v.w, int(x1*v.s)+2); i++ {
			x, y := (float64(i)+.5)/v.s, (float64(j)+.5)/v.s
			k := min(1, max(0, .5-shape(x, y)*v.s))
			if k == 0 {
				continue
			}
			c, a := col(x, y)
			k *= a
			q := j*v.w + i
			for n := range 3 {
				v.c[q][n] += (c[n] - v.c[q][n]) * k
			}
			if solid {
				v.a[q] = max(v.a[q], k)
			}
		}
	}
}

func disc(cx, cy, r float64) func(x, y float64) float64 {
	return func(x, y float64) float64 { return math.Hypot(x-cx, y-cy) - r }
}

// poly is the inside of a shape with straight edges that bulges nowhere, its corners given clockwise.
func poly(pts ...[2]float64) func(x, y float64) float64 {
	return func(x, y float64) float64 {
		d := -1e9
		for i, a := range pts {
			b := pts[(i+1)%len(pts)]
			ex, ey := b[0]-a[0], b[1]-a[1]
			d = max(d, ((x-a[0])*ey-(y-a[1])*ex)/math.Hypot(ex, ey))
		}
		return d
	}
}

func blend(a, b [3]float64, k float64) (c [3]float64) {
	for i := range c {
		c[i] = a[i] + (b[i]-a[i])*k
	}
	return
}

// drawPop paints everything but the words.
func drawPop(st popState, now float64, pic *image.RGBA, hover int, s float64) *canvas {
	v := &canvas{w: int(popW*s + .5), h: int(popH*s + .5), s: s}
	v.c, v.a = make([][3]float64, v.w*v.h), make([]float64, v.w*v.h)
	ice, deep, white := hexColor(st.Ice, [3]float64{166, 220, 255}), hexColor(st.Deep, [3]float64{61, 34, 128}), [3]float64{255, 255, 255}
	night := [3]float64{9, 9, 24}
	flat := func(c [3]float64, a float64) func(x, y float64) ([3]float64, float64) {
		return func(float64, float64) ([3]float64, float64) { return c, a }
	}
	card := func(in float64) func(x, y float64) float64 {
		return func(x, y float64) float64 {
			const r = 26.
			dx, dy := math.Abs(x-popW/2)-(popW/2-in-r), math.Abs(y-popH/2)-(popH/2-in-r)
			return math.Hypot(max(dx, 0), max(dy, 0)) + min(max(dx, dy), 0) - r
		}
	}
	edge := blend(deep, ice, .45)
	v.over(0, 0, popW, popH, func(x, y float64) ([3]float64, float64) { return blend(edge, white, .5*max(0, 1-y/30)), 1 }, card(.5), true)
	v.over(0, 0, popW, popH, func(x, y float64) ([3]float64, float64) {
		glow := math.Exp(-(math.Pow((x-50)/95, 2) + math.Pow((y-50)/70, 2)))
		return blend(blend(night, deep, .42-.26*x/popW), ice, .10*glow), 1
	}, card(1.7), true)
	// the picture, with the song running round it
	const cx, cy, r = 50., 50., 33.
	v.over(0, 0, 100, 100, func(x, y float64) ([3]float64, float64) {
		b := pic.Bounds()
		px, py := int((x-cx+r)/(2*r)*float64(b.Dx())), int((y-cy+r)/(2*r)*float64(b.Dy()))
		c := pic.RGBAAt(min(b.Dx()-1, max(0, px)), min(b.Dy()-1, max(0, py)))
		k := .55 * math.Pow(math.Hypot(x-cx, y-cy)/r, 8) // darker at the edge, like a globe
		return blend([3]float64{float64(c.R), float64(c.G), float64(c.B)}, night, k), 1
	}, disc(cx, cy, r), false)
	ring := func(x, y float64) float64 { return math.Abs(math.Hypot(x-cx, y-cy)-38.5) - 1.6 }
	v.over(0, 0, 100, 100, flat(blend(deep, ice, .5), .38), ring, false)
	part := 0.
	if st.Len > 0 {
		part = min(1, max(0, now/st.Len))
	}
	turn := part * 2 * math.Pi
	v.over(0, 0, 100, 100, func(x, y float64) ([3]float64, float64) {
		t := math.Atan2(x-cx, cy-y)
		if t < 0 {
			t += 2 * math.Pi
		}
		if t > turn {
			return ice, 0
		}
		return blend(blend(deep, ice, .55), ice, t/(turn+1e-9)), 1
	}, ring, false)
	if part > 0 {
		v.over(0, 0, 100, 100, flat(blend(ice, white, .6), 1), disc(cx+38.5*math.Sin(turn), cy-38.5*math.Cos(turn), 3.8), false)
	}
	keys := keysFor(st.Live)
	for i, k := range keys[:3] {
		if k[2] == 0 {
			continue
		}
		light := .16
		if i == hover {
			light = .34
		}
		v.over(k[0]-k[2]-2, k[1]-k[2]-2, k[0]+k[2]+2, k[1]+k[2]+2, flat(blend(deep, ice, .7), .75), disc(k[0], k[1], k[2]), false)
		v.over(k[0]-k[2], k[1]-k[2], k[0]+k[2], k[1]+k[2], func(x, y float64) ([3]float64, float64) {
			return blend(blend(night, deep, .75), white, light*(1-(y-k[1]+k[2])/(2*k[2]))), 1
		}, disc(k[0], k[1], k[2]-1.2), false)
	}
	ink := flat([3]float64{238, 245, 255}, 1)
	shape := func(cx, cy float64, pts ...[2]float64) {
		for i := range pts {
			pts[i][0] += cx
			pts[i][1] += cy
		}
		v.over(cx-12, cy-12, cx+12, cy+12, ink, poly(pts...), false)
	}
	bar := func(cx, cy, x, w, h float64) {
		shape(cx, cy, [2]float64{x, -h}, [2]float64{x + w, -h}, [2]float64{x + w, h}, [2]float64{x, h})
	}
	a, b, c := keys[0], keys[1], keys[2]
	shape(a[0], a[1], [2]float64{5.5, -6}, [2]float64{5.5, 6}, [2]float64{-3.5, 0})
	bar(a[0], a[1], -6, 2, 6)
	if st.Playing {
		bar(b[0], b[1], -6, 4, 7.5)
		bar(b[0], b[1], 2, 4, 7.5)
	} else {
		shape(b[0], b[1], [2]float64{-5, -8}, [2]float64{8, 0}, [2]float64{-5, 8})
	}
	shape(c[0], c[1], [2]float64{-5.5, -6}, [2]float64{3.5, 0}, [2]float64{-5.5, 6})
	bar(c[0], c[1], 4, 2, 6)
	x := keys[3]
	faint := .45
	if hover == 3 {
		faint = 1
	}
	v.over(x[0]-5, x[1]-5, x[0]+5, x[1]+5, flat([3]float64{220, 230, 255}, faint), func(px, py float64) float64 {
		dx, dy := px-x[0], py-x[1]
		return max(min(math.Abs(dx-dy), math.Abs(dx+dy))/math.Sqrt2-.7, max(math.Abs(dx), math.Abs(dy))-3.4)
	}, false)
	return v
}

func (p *popout) paint() {
	p.mu.Lock()
	st, now, pic, key := p.state, p.now(), p.pic, p.key
	p.mu.Unlock()
	s := float64(scale(p.h)) / 96
	if d := int(66*s + .5); pic != nil && (p.scaled == nil || p.scaledK != key || p.scaled.Bounds().Dx() != d) { // the middle of the picture, in the right size
		b := pic.Bounds()
		n := min(b.Dx(), b.Dy())
		o := image.Pt(b.Min.X+(b.Dx()-n)/2, b.Min.Y+(b.Dy()-n)/2)
		m := image.NewRGBA(image.Rect(0, 0, d, d))
		draw.Draw(m, m.Bounds(), image.NewUniform(color.RGBA{9, 9, 24, 255}), image.Point{}, draw.Src)
		draw.CatmullRom.Scale(m, m.Bounds(), pic, image.Rect(o.X, o.Y, o.X+n, o.Y+n), draw.Over, nil)
		p.scaled, p.scaledK = m, key
	}
	if p.scaled == nil {
		p.scaled = image.NewRGBA(image.Rect(0, 0, 1, 1))
	}
	v := drawPop(st, now, p.scaled, p.hover, s)

	info := struct {
		size          uint32
		w, h          int32
		planes, bits  uint16
		comp, sizeImg uint32
		x, y          int32
		used, needed  uint32
	}{size: 40, w: int32(v.w), h: int32(-v.h), planes: 1, bits: 32}
	dc, _, _ := pCreateDC.Call(0)
	defer pDeleteDC.Call(dc)
	var bits *byte
	bmp, _, _ := pCreateDIB.Call(dc, ptr(&info), 0, ptr(&bits), 0, 0)
	if bmp == 0 || bits == nil {
		return
	}
	defer pDeleteObject.Call(bmp)
	old, _, _ := pSelectObject.Call(dc, bmp)
	defer pSelectObject.Call(dc, old)
	px := unsafe.Slice(bits, v.w*v.h*4)
	for i, c := range v.c {
		px[i*4], px[i*4+1], px[i*4+2] = byte(c[2]+.5), byte(c[1]+.5), byte(c[0]+.5)
	}
	pSetBkMode.Call(dc, 1)
	right := 282.
	if st.Live {
		right = 346
	}
	say := func(text string, size float64, weight uintptr, col uint32, top, bottom float64) {
		f, _, _ := pCreateFont.Call(uintptr(int32(-size*s)), 0, 0, 0, weight, 0, 0, 0, 1, 0, 0, 4, 0, ptr(wide("Segoe UI")))
		was, _, _ := pSelectObject.Call(dc, f)
		pSetTextColor.Call(dc, uintptr(col))
		r := winRect{int32(100 * s), int32(top * s), int32(right * s), int32(bottom * s)}
		pDrawText.Call(dc, ptr(wide(text)), ^uintptr(0), ptr(&r), 0x20|0x4|0x8000|0x800) // one line, with … at the end
		pSelectObject.Call(dc, was)
		pDeleteObject.Call(f)
	}
	who := st.Who
	if st.Len > 0 {
		who = clock(now) + "  ·  " + who
	}
	say(st.Title, 15.5, 600, 0xFFF5EE, 24, 50)
	say(who, 12.5, 400, 0xDCC0B4, 50, 72)
	pGdiFlush.Call()
	for i, a := range v.a { // the corners are see-through, and colors are to be dimmed by that beforehand
		for n := range 3 {
			px[i*4+n] = byte(float64(px[i*4+n])*a + .5)
		}
		px[i*4+3] = byte(a*255 + .5)
	}
	size, from, how := struct{ w, h int32 }{int32(v.w), int32(v.h)}, struct{ x, y int32 }{}, uint32(1<<24|255<<16)
	pUpdateLayered.Call(p.h, 0, 0, ptr(&size), dc, ptr(&from), 0, ptr(&how), 2)
}

func clock(t float64) string {
	n := int(t)
	if n >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", n/3600, n/60%60, n%60)
	}
	return fmt.Sprintf("%d:%02d", n/60, n%60)
}
