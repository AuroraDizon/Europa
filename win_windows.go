package main

// Everything Europa asks of Windows itself: its window, its taskbar button, choosing folders, and starting
// with Windows.

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const onWindows = true

var (
	user32  = windows.NewLazySystemDLL("user32.dll")
	shell32 = windows.NewLazySystemDLL("shell32.dll")
	ole32   = windows.NewLazySystemDLL("ole32.dll")

	pEnumWindows    = user32.NewProc("EnumWindows")
	pIsVisible      = user32.NewProc("IsWindowVisible")
	pGetClassName   = user32.NewProc("GetClassNameW")
	pGetWindowText  = user32.NewProc("GetWindowTextW")
	pIsIconic       = user32.NewProc("IsIconic")
	pIsZoomed       = user32.NewProc("IsZoomed")
	pShowWindow     = user32.NewProc("ShowWindow")
	pSetForeground  = user32.NewProc("SetForegroundWindow")
	pSendMessage    = user32.NewProc("SendMessageTimeoutW")
	pPostMessage    = user32.NewProc("PostMessageW")
	pLoadImage      = user32.NewProc("LoadImageW")
	pGetDpi         = user32.NewProc("GetDpiForWindow")
	pSendInput      = user32.NewProc("SendInput")
	pGetWindowRect  = user32.NewProc("GetWindowRect")
	pSetWindowPos   = user32.NewProc("SetWindowPos")
	pMonitorAt      = user32.NewProc("MonitorFromRect")
	pMonitorOf      = user32.NewProc("MonitorFromWindow")
	pMonitorInfo    = user32.NewProc("GetMonitorInfoW")
	pDpiAware       = user32.NewProc("SetProcessDpiAwarenessContext")
	pChangeNotify   = shell32.NewProc("SHChangeNotify")
	pPropertyStore  = shell32.NewProc("SHGetPropertyStoreForWindow")
	pItemFromName   = shell32.NewProc("SHCreateItemFromParsingName")
	pCoInitializeEx = ole32.NewProc("CoInitializeEx")
	pCoUninitialize = ole32.NewProc("CoUninitialize")
	pCoCreate       = ole32.NewProc("CoCreateInstance")
	pCoTaskMemFree  = ole32.NewProc("CoTaskMemFree")
)

type guid struct {
	a    uint32
	b, c uint16
	d    [8]byte
}

var (
	clsidShellLink   = guid{0x00021401, 0, 0, [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	iidShellLink     = guid{0x000214F9, 0, 0, [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	iidPersistFile   = guid{0x0000010B, 0, 0, [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	iidShellItem     = guid{0x43826D1E, 0xE718, 0x42EE, [8]byte{0xBC, 0x55, 0xA1, 0xE2, 0x61, 0xC3, 0x7B, 0xFE}}
	clsidOpenDialog  = guid{0xDC1C5A9C, 0xE88A, 0x4DDE, [8]byte{0xA5, 0xA1, 0x60, 0xF8, 0x2A, 0x20, 0xAE, 0xF7}}
	iidOpenDialog    = guid{0xD57C7288, 0xD4AD, 0x4768, [8]byte{0xBE, 0x02, 0x9D, 0x96, 0x95, 0x32, 0xD9, 0x60}}
	iidPropertyStore = guid{0x886d8eeb, 0x8cf2, 0x4446, [8]byte{0x8d, 0x02, 0xcd, 0xba, 0x1d, 0xbd, 0xcf, 0x99}}
	fmtAppUserModel  = guid{0x9F4C2855, 0x9F79, 0x4B39, [8]byte{0xA8, 0xD0, 0xE1, 0xD4, 0x2D, 0xE1, 0xD5, 0xF3}}
)

// com is an object of Windows'; call uses its nth function.
type com struct{ vtbl *[64]uintptr }

//
//go:uintptrescapes
func (c *com) call(n int, args ...uintptr) bool { return c.result(n, args...) >= 0 }

//
//go:uintptrescapes
func (c *com) result(n int, args ...uintptr) int32 {
	r, _, _ := syscall.SyscallN(c.vtbl[n], append([]uintptr{uintptr(unsafe.Pointer(c))}, args...)...)
	return int32(r)
}
func (c *com) release() { c.call(2) }

// onShell runs fn on a thread that Windows' shell objects can be used on.
func onShell(fn func()) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if r, _, _ := pCoInitializeEx.Call(0, 2); int32(r) >= 0 {
		defer pCoUninitialize.Call()
	}
	fn()
}

func wide(s string) *uint16 {
	p, err := windows.UTF16PtrFromString(s)
	if err != nil {
		p, _ = windows.UTF16PtrFromString("")
	}
	return p
}

func quiet(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
}

func musicFolder() string {
	d, _ := windows.KnownFolderPath(windows.FOLDERID_Music, 0)
	return d
}

func pickFolder(title, now string) (dir string, err error) {
	onShell(func() {
		var d, item *com
		if r, _, _ := pCoCreate.Call(ptr(&clsidOpenDialog), 0, 1, ptr(&iidOpenDialog), ptr(&d)); int32(r) < 0 || d == nil {
			err = errors.New("no chooser")
			return
		}
		defer d.release()
		var opts uint32
		d.call(10, ptr(&opts))
		d.call(9, uintptr(opts|0x20|0x40)) // folders, and only real ones
		d.call(17, ptr(wide(title)))
		if now == "" {
			now = musicFolder()
		}
		var start *com
		if r, _, _ := pItemFromName.Call(ptr(wide(now)), 0, ptr(&iidShellItem), ptr(&start)); int32(r) >= 0 && start != nil {
			d.call(12, ptr(start))
			start.release()
		}
		if !d.call(3, findWindow()) || !d.call(20, ptr(&item)) || item == nil {
			return // cancelled
		}
		defer item.release()
		var name *uint16
		if item.call(5, 0x80058000, ptr(&name)) && name != nil {
			dir = windows.UTF16PtrToString(name)
			pCoTaskMemFree.Call(ptr(name))
		}
	})
	return
}

func showInFolder(p string) {
	c := exec.Command("explorer.exe")
	c.SysProcAttr = &syscall.SysProcAttr{CmdLine: `explorer.exe /select,"` + p + `"`}
	c.Start()
}

func openWeb(u string) {
	onShell(func() { windows.ShellExecute(0, wide("open"), wide(u), nil, nil, windows.SW_SHOWNORMAL) })
}

const runKey = `Software\Microsoft\Windows\CurrentVersion\Run`

func autostart() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	v, _, err := k.GetStringValue("Europa")
	return err == nil && v != ""
}

func setAutostart(on bool) error {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if !on {
		if err := k.DeleteValue("Europa"); err != nil && err != registry.ErrNotExist {
			return err
		}
		return nil
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	return k.SetStringValue("Europa", `"`+exe+`" --server`)
}

// ---- the window

func browsers() (out []browser) {
	for _, b := range []browser{{"brave", "Brave", `BraveSoftware\Brave-Browser\Application\brave.exe`}, {"edge", "Microsoft Edge", `Microsoft\Edge\Application\msedge.exe`}, {"chrome", "Google Chrome", `Google\Chrome\Application\chrome.exe`}} {
		for _, base := range []string{os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)"), os.Getenv("LOCALAPPDATA")} {
			if p := filepath.Join(base, b.path); base != "" && there(p) {
				out = append(out, browser{b.ID, b.Name, p})
				break
			}
		}
	}
	return
}

func there(p string) bool { _, err := os.Stat(p); return err == nil }

// openWindow uses Brave, Edge or Chrome without its toolbars, with a profile of its own.
func openWindow(address, profile, pref string) error {
	os.Unsetenv("__COMPAT_LAYER") // Explorer sets it, and Edge then starts itself over
	for _, b := range browserOrder(pref) {
		cmd := exec.Command(b.path, "--app="+address, "--user-data-dir="+profileOf(profile, b), "--no-first-run", "--no-default-browser-check", "--window-size=1180,800",
			"--disable-sync", "--autoplay-policy=no-user-gesture-required", "--disable-extensions", "--disable-default-apps", "--no-pings", "--disable-breakpad", "--disable-component-update", "--disable-background-networking", "--disable-domain-reliability", "--disable-component-extensions-with-background-pages", "--disable-background-mode",
			"--disable-features=SpareRendererForSitePerProcess,MediaRouter,Translate,OptimizationHints,AutofillServerCommunication,msEdgeShopping,msUndersideButton,EdgeCollections,msEdgeSidebarV2")
		if cmd.Start() == nil {
			go cmd.Wait()
			return nil
		}
	}
	return errors.New("no browser")
}

// openInBrave opens a page in your own Brave, or else in the usual browser.
func openInBrave(u string) {
	if b := browserOrder("brave"); len(b) > 0 && b[0].ID == "brave" {
		if c := exec.Command(b[0].path, u); c.Start() == nil {
			go c.Wait()
			return
		}
	}
	openWeb(u)
}

func showError(msg string) { windows.MessageBox(0, wide(msg), wide("Europa"), windows.MB_ICONERROR) }

// One shared callback: Windows only allows a program so many of them.
var found chan uintptr
var enumCB = syscall.NewCallback(func(h, _ uintptr) uintptr {
	if v, _, _ := pIsVisible.Call(h); v != 0 {
		b := make([]uint16, 256)
		pGetClassName.Call(h, ptr(&b[0]), 256)
		if windows.UTF16ToString(b) == "Chrome_WidgetWin_1" {
			n, _, _ := pGetWindowText.Call(h, ptr(&b[0]), 256)
			if windows.UTF16ToString(b[:n]) == "Europa" {
				select {
				case found <- h:
				default:
				}
				return 0
			}
		}
	}
	return 1
})
var enumOne = make(chan struct{}, 1)

func findWindow() uintptr {
	enumOne <- struct{}{}
	defer func() { <-enumOne }()
	found = make(chan uintptr, 1)
	pEnumWindows.Call(enumCB, 0)
	select {
	case h := <-found:
		return h
	default:
		return 0
	}
}

// raiseWindow brings the window to the front. Windows only lets the program that had the last input do
// that, so Europa first sends a mouse movement of nothing.
func raiseWindow() {
	h := findWindow()
	if h == 0 {
		return
	}
	if r, _, _ := pIsIconic.Call(h); r != 0 {
		pShowWindow.Call(h, 9)
	}
	var nothing [40]byte
	pSendInput.Call(1, ptr(&nothing[0]), unsafe.Sizeof(nothing))
	pSetForeground.Call(h)
}

func prepare() { // sizes in real pixels, on every screen
	if pDpiAware.Find() == nil {
		pDpiAware.Call(^uintptr(3))
	}
}

// watchWindow gives the window its own taskbar button and icon; otherwise Windows would count it as Edge.
// It also puts it where it was last time.
func watchWindow(a *App) {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	go func() {
		runtime.LockOSThread()
		pCoInitializeEx.Call(0, 2)
		if a.dir == ownFolder() { // a copy that's being tried out leaves the shortcuts alone
			fixPins(exe)
		}
		var now uintptr
		var last, kept winRect
		kept = load[winRect](a.dir, "window")
		times, tagged := 0, false
		for i := 0; ; i++ {
			if h := findWindow(); h != 0 {
				if h != now {
					now, times, tagged = h, 0, false
				}
				giveIcon(h, !tagged, i%20 == 0)
				if !tagged {
					tagged = brand(h, exe)
				}
				small, _, _ := pIsIconic.Call(h)
				big, _, _ := pIsZoomed.Call(h)
				if r, ok := rectOf(h); ok && small == 0 && big == 0 {
					times++
					switch {
					case times == 1:
						if !kept.inView() {
							kept = middle(h)
						}
						kept.put(h)
					case times == 2: // another screen's scale makes the browser resize itself: once more
						if r != kept {
							kept.put(h)
						}
					case times > 3 && r == last && r != kept:
						kept = r
						save(a.dir, "window", kept)
					}
					last = r
				}
			}
			time.Sleep(250 * time.Millisecond)
		}
	}()
}

func ownFolder() string {
	c, _ := os.UserConfigDir()
	return filepath.Join(c, "Europa")
}

type winRect struct{ L, T, R, B int32 }

func rectOf(h uintptr) (r winRect, ok bool) {
	n, _, _ := pGetWindowRect.Call(h, ptr(&r))
	return r, n != 0
}
func (r winRect) put(h uintptr) {
	pSetWindowPos.Call(h, 0, uintptr(r.L), uintptr(r.T), uintptr(r.R-r.L), uintptr(r.B-r.T), 0x4|0x10)
}

// inView says whether the window's top edge, to drag it by, is on a screen that's there.
func (r winRect) inView() bool {
	w := r.R - r.L
	t := winRect{r.L + w/4, r.T + 4, r.L + w*3/4, r.T + 24}
	m, _, _ := pMonitorAt.Call(ptr(&t), 0)
	return m != 0 && w > 100 && r.B-r.T > 100
}

func middle(h uintptr) winRect {
	m, _, _ := pMonitorOf.Call(h, 2)
	info := struct {
		size           uint32
		monitor, inner winRect
		flags          uint32
	}{size: 40}
	pMonitorInfo.Call(m, ptr(&info))
	k := scale(h)
	in := info.inner
	w, t := min(1180*k/96, in.R-in.L), min(800*k/96, in.B-in.T)
	l, u := in.L+(in.R-in.L-w)/2, in.T+(in.B-in.T-t)/2
	return winRect{l, u, l + w, u + t}
}

func scale(h uintptr) int32 {
	if pGetDpi.Find() == nil {
		if d, _, _ := pGetDpi.Call(h); d != 0 {
			return int32(d)
		}
	}
	return 96
}

var icons = map[int]uintptr{}

// giveIcon puts Europa's own icon on the window and taskbar button; the browser may put its own back later.
func giveIcon(h uintptr, first, unsure bool) {
	const getIcon, setIcon = 0x7F, 0x80
	for which, size := range []int{16, 32} {
		size = size * int(scale(h)) / 96
		icon := icons[size]
		if icon == 0 {
			var self windows.Handle
			windows.GetModuleHandleEx(0, nil, &self)
			if icon, _, _ = pLoadImage.Call(uintptr(self), 1, 1, uintptr(size), uintptr(size), 0); icon == 0 {
				return
			}
			icons[size] = icon
		}
		var now uintptr
		ok, _, _ := pSendMessage.Call(h, getIcon, uintptr(which), 0, 0, 200, ptr(&now))
		if first || ok == 0 && unsure || ok != 0 && uint32(now) != uint32(icon) {
			pPostMessage.Call(h, setIcon, uintptr(which), icon)
		}
	}
}

func brand(h uintptr, exe string) bool {
	type propKey struct {
		set guid
		id  uint32
	}
	type propVariant struct {
		vt         uint16
		r1, r2, r3 uint16
		val, pad   uintptr
	}
	var obj *com
	if r, _, _ := pPropertyStore.Call(h, ptr(&iidPropertyStore), ptr(&obj)); r != 0 || obj == nil {
		return false
	}
	defer obj.release()
	set := func(id uint32, s string) {
		p := wide(s)
		k, v := propKey{fmtAppUserModel, id}, propVariant{vt: 31, val: ptr(p)}
		obj.call(6, ptr(&k), ptr(&v))
		runtime.KeepAlive(p)
	}
	set(2, `"`+exe+`"`) // the name, command and icon first: Windows reads them when the ID changes
	set(4, "Europa")
	set(3, iconPlace(exe)+",0")
	set(5, taskbarID)
	return true
}

// about gives the name and version a program says it has.
func about(path string) (name, version string) {
	size, err := windows.GetFileVersionInfoSize(path, nil)
	if err != nil || size == 0 {
		return "", ""
	}
	b := make([]byte, size)
	if windows.GetFileVersionInfo(path, 0, size, unsafe.Pointer(&b[0])) != nil {
		return "", ""
	}
	get := func(what string) string {
		var p *uint16
		var n uint32
		if windows.VerQueryValue(unsafe.Pointer(&b[0]), `\StringFileInfo\040904B0\`+what, unsafe.Pointer(&p), &n) != nil || n == 0 {
			return ""
		}
		return windows.UTF16ToString(unsafe.Slice(p, n))
	}
	name, version = get("ProductName"), get("ProductVersion")
	runtime.KeepAlive(b)
	return
}

type link struct {
	path, args, icon string
	index            int32
}

func readLink(file string) (l link, ok bool) {
	var sl, pf *com
	if r, _, _ := pCoCreate.Call(ptr(&clsidShellLink), 0, 1, ptr(&iidShellLink), ptr(&sl)); int32(r) < 0 || sl == nil {
		return
	}
	defer sl.release()
	if !sl.call(0, ptr(&iidPersistFile), ptr(&pf)) || pf == nil {
		return
	}
	defer pf.release()
	if !pf.call(5, ptr(wide(file)), 0) {
		return
	}
	b := make([]uint16, 4096)
	text := func(n int, third unsafe.Pointer) string {
		b[0] = 0
		if !sl.call(n, ptr(&b[0]), uintptr(len(b)), uintptr(third), 0) {
			return ""
		}
		s := windows.UTF16ToString(b)
		if x, err := registry.ExpandString(s); err == nil {
			s = x
		}
		return s
	}
	l.path, l.args, l.icon = text(3, nil), text(10, nil), text(16, unsafe.Pointer(&l.index))
	return l, true
}

// restart starts the new version, and waits until it runs.
func restart(ok string, args []string) error {
	exe, err := ownPath()
	if err != nil {
		return err
	}
	return takeOver(exe, ok, append(args, "-updated", ok), 60*time.Second)
}

func accountName() string { return os.Getenv("USERNAME") }
