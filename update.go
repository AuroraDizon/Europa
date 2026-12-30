package main

// Automatic updates. Each release on GitHub carries Europa-update.json (its version and the SHA-256 of each
// program) and Europa-update.json.sig, signed with the project's private update key (tools/signrelease).
// Europa only installs what that key signed. A fork puts its own project name and public key here.
//
// The new program is downloaded beside this one and checked. It takes this one's place when Europa's window
// is closed, or straight away if that's asked for. When Europa runs without a window, it waits until nobody
// has listened for a while.

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

const (
	project    = "Nox-Requiem/Europa" // where problems are reported
	updateList = "Europa-update.json"
	updateKey  = "kjFjAzqBVt5sEHWWtut/UJLGLl1YMJbL3pJaaKbTKxc="
)

var releasesAPI = "https://api.github.com"

// projects are the places on GitHub where releases may be: the organization, and the one Europa started at.
// The first that has a release is used. What's in it still has to be signed with the update key.
var projects = []string{"Nox-Requiem/Europa", "AuroraDizon/Europa"}

// fromUs says whether a download belongs to one of those. GitHub sends the old address on to the new one after a move.
func fromUs(url string) bool {
	for _, p := range projects {
		if strings.HasPrefix(url, "https://github.com/"+p+"/releases/download/") {
			return true
		}
	}
	return !strings.HasPrefix(releasesAPI, "https://api.github.com") // a test's own server
}

// ownAsset is this program's name in a release.
var ownAsset = map[string]string{"windows/amd64": "Europa.exe", "linux/amd64": "europa-linux", "linux/arm64": "europa-arm64"}[runtime.GOOS+"/"+runtime.GOARCH]

type updateState struct {
	Version string `json:"version,omitempty"` // of the newest release
	Newer   bool   `json:"newer"`             // than this program
	Stage   string `json:"stage,omitempty"`   // getting, or ready
	Percent int    `json:"percent,omitempty"`
	Error   string `json:"error,omitempty"`
	App     bool   `json:"app"` // the release has the Android app
}

type Updates struct {
	app   *App
	mu    sync.Mutex
	st    updateState
	urls  map[string]string // of the release's files
	sums  map[string]string // the signed SHA-256 of each
	now   chan struct{}     // someone asked for it straight away
	heard time.Time         // when a device last fetched something
	look1 sync.Mutex
}

func openUpdates(a *App) *Updates {
	return &Updates{app: a, now: make(chan struct{}, 1), heard: time.Now()}
}

func (u *Updates) state() updateState { u.mu.Lock(); defer u.mu.Unlock(); return u.st }

func (u *Updates) change(fn func(*updateState)) {
	u.mu.Lock()
	fn(&u.st)
	s := u.st
	u.mu.Unlock()
	u.app.tell("update", s)
}

func (u *Updates) wanted() bool {
	u.app.mu.Lock()
	defer u.app.mu.Unlock()
	var v struct {
		No bool `json:"noUpdates"`
	}
	json.Unmarshal(u.app.prefs, &v)
	return !v.No
}

func (u *Updates) watch() {
	time.Sleep(8 * time.Second)
	for {
		if u.wanted() {
			if u.look() == nil && u.state().Newer {
				u.get()
			}
		}
		select {
		case <-u.app.quit:
			return
		case <-time.After(6 * time.Hour):
		}
	}
}

var errNoRelease = errors.New("There's no release to be seen yet.")

func fetch(ctx context.Context, url string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Europa/"+appVersion)
	r, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, errors.New("GitHub couldn't be reached.")
	}
	if r.StatusCode != 200 {
		r.Body.Close()
		if r.StatusCode == 404 {
			return nil, errNoRelease
		}
		return nil, fmt.Errorf("GitHub answered %d.", r.StatusCode)
	}
	return r, nil
}

func fetchSmall(url string) ([]byte, error) {
	ctx, stop := context.WithTimeout(context.Background(), 20*time.Second)
	defer stop()
	r, err := fetch(ctx, url)
	if err != nil {
		return nil, err
	}
	defer r.Body.Close()
	return io.ReadAll(io.LimitReader(r.Body, 1<<20))
}

// look finds the newest release and reads its signed list.
func (u *Updates) look() error {
	u.look1.Lock()
	defer u.look1.Unlock()
	var b []byte
	var err error
	for _, p := range projects {
		if b, err = fetchSmall(releasesAPI + "/repos/" + p + "/releases/latest"); err != errNoRelease {
			break
		}
	}
	if err != nil {
		return err
	}
	var rel struct {
		Tag    string `json:"tag_name"`
		Assets []struct {
			Name string `json:"name"`
			URL  string `json:"browser_download_url"`
		} `json:"assets"`
	}
	if json.Unmarshal(b, &rel) != nil {
		return errors.New("GitHub's answer couldn't be read.")
	}
	urls := map[string]string{}
	for _, x := range rel.Assets {
		if fromUs(x.URL) {
			urls[x.Name] = x.URL
		}
	}
	if urls[updateList] == "" || urls[updateList+".sig"] == "" {
		return errNoRelease // one from before automatic updates
	}
	list, err := fetchSmall(urls[updateList])
	if err != nil {
		return err
	}
	sig, err := fetchSmall(urls[updateList+".sig"])
	if err != nil {
		return err
	}
	v := strings.TrimPrefix(rel.Tag, "v")
	sums, err := checkList(list, sig, updatePublic, v)
	if err != nil {
		return err
	}
	failed, _ := os.ReadFile(filepath.Join(u.app.dir, "update-failed"))
	u.change(func(s *updateState) {
		u.urls, u.sums = urls, sums
		if s.Version != v {
			*s = updateState{Version: v}
		}
		s.Newer = newer(v, appVersion) && string(failed) != v && ownAsset != "" && sums[ownAsset] != "" && urls[ownAsset] != ""
		s.App = sums["Europa.apk"] != "" && urls["Europa.apk"] != ""
	})
	return nil
}

var updatePublic = updateKey

// checkList reads the release's signed list and gives each file's SHA-256.
func checkList(list, sig []byte, key, version string) (map[string]string, error) {
	pub, err := base64.StdEncoding.DecodeString(key)
	s, err2 := base64.StdEncoding.DecodeString(strings.TrimSpace(string(sig)))
	if err != nil || err2 != nil || len(pub) != ed25519.PublicKeySize || !ed25519.Verify(pub, list, s) {
		return nil, errors.New("The update's signature doesn't match, so it won't be installed.")
	}
	var m struct {
		App, Version string
		Files        map[string]string
	}
	if json.Unmarshal(list, &m) != nil || m.App != "europa" || m.Version != version {
		return nil, errors.New("The update's list doesn't match its release, so it won't be installed.")
	}
	return m.Files, nil
}

func ownPath() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if e, err := filepath.EvalSymlinks(exe); err == nil {
		exe = e
	}
	return exe, nil
}

// get downloads the new program beside this one, and checks it.
func (u *Updates) get() {
	u.mu.Lock()
	if !u.st.Newer || u.st.Stage != "" {
		u.mu.Unlock()
		return
	}
	u.st.Stage, u.st.Error, u.st.Percent = "getting", "", 0
	u.mu.Unlock()
	u.change(func(*updateState) {})
	exe, err := ownPath()
	if err == nil {
		err = u.download(ownAsset, exe+".new", func(p int) { u.change(func(s *updateState) { s.Percent = p }) })
	}
	u.change(func(s *updateState) {
		if s.Stage = "ready"; err != nil {
			s.Stage, s.Error = "", err.Error()
		}
	})
}

func (u *Updates) download(name, to string, tell func(int)) error {
	u.mu.Lock()
	from, want := u.urls[name], u.sums[name]
	u.mu.Unlock()
	f, err := os.OpenFile(to, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
	if err != nil {
		return errors.New("Europa can't change the folder it's in (" + filepath.Dir(to) + "). Move it to a folder of your own.")
	}
	ctx, stop := context.WithTimeout(context.Background(), 30*time.Minute)
	defer stop()
	r, err := fetch(ctx, from)
	if err == nil {
		h, got, last := sha256.New(), int64(0), -1
		_, err = io.Copy(io.MultiWriter(f, h, writes(func(n int) {
			got += int64(n)
			if p := int(got * 100 / max(r.ContentLength, 1)); r.ContentLength > 0 && p/5 != last/5 {
				last = p
				tell(p)
			}
		})), io.LimitReader(r.Body, 300<<20))
		r.Body.Close()
		if err != nil {
			err = errors.New("The download stopped part way. It's tried again later.")
		} else if hex.EncodeToString(h.Sum(nil)) != want {
			err = errors.New("The downloaded file isn't the one that was signed, so it wasn't installed.")
		}
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		os.Remove(to)
	}
	return err
}

type writes func(int)

func (w writes) Write(b []byte) (int, error) { w(len(b)); return len(b), nil }

// quietNow says that a Europa without a window can be replaced: nobody has listened for a while.
func (u *Updates) quietNow() bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.st.Stage == "ready" && time.Since(u.heard) > 15*time.Minute && !u.app.hasWindow() && !u.app.disc.working()
}

func (u *Updates) used() { u.mu.Lock(); u.heard = time.Now(); u.mu.Unlock() }

// swapFiles puts the new program in the old one's place.
func swapFiles(exe string) error {
	old := exe + ".old"
	os.Remove(old)
	if err := os.Rename(exe, old); err != nil {
		return err
	}
	if err := os.Rename(exe+".new", exe); err != nil {
		os.Rename(old, exe)
		return err
	}
	return nil
}

// takeOver starts the new program. ok is the file it writes once it runs; if it doesn't, the old one is
// put back.
func takeOver(exe, ok string, args []string, wait time.Duration) error {
	os.Remove(ok)
	if err := swapFiles(exe); err != nil {
		return err
	}
	c := exec.Command(exe, args...)
	err := c.Start()
	if err == nil {
		gone := make(chan bool)
		go func() { c.Wait(); close(gone) }()
		end := time.After(wait)
		for err == nil {
			select {
			case <-gone:
				err = errors.New("it closed again")
			case <-end:
				c.Process.Kill()
				<-gone
				err = errors.New("it didn't open")
			case <-time.After(300 * time.Millisecond):
				if _, e := os.Stat(ok); e == nil {
					os.Remove(ok)
					return nil
				}
			}
		}
	}
	os.Remove(exe + ".failed")
	os.Rename(exe, exe+".failed")
	os.Rename(exe+".old", exe)
	return err
}

func (u *Updates) api(w http.ResponseWriter, r *http.Request, what string, window bool) bool {
	switch r.Method + " " + what {
	case "GET update":
		reply(w, 200, u.state())
		return true
	case "GET update/app": // for phones: the signed app, through the computer they know
		u.mu.Lock()
		s := u.st
		sum := u.sums["Europa.apk"]
		u.mu.Unlock()
		if !s.App || len(sum) < 16 {
			fail(w, 404, "There's no new app.")
			return true
		}
		p := filepath.Join(u.app.dir, "app-"+sum[:16]+".apk")
		if _, err := os.Stat(p); err != nil {
			if err := u.download("Europa.apk", p+".new", func(int) {}); err != nil {
				done(w, err)
				return true
			}
			os.Rename(p+".new", p)
		}
		w.Header().Set("Content-Type", "application/vnd.android.package-archive")
		http.ServeFile(w, r, p)
		return true
	}
	if !window {
		return false
	}
	switch r.Method + " " + what {
	case "POST update/look":
		err := u.look()
		if err != nil && err != errNoRelease {
			done(w, err)
			return true
		}
		if u.state().Newer {
			go u.get()
		}
		reply(w, 200, u.state())
	case "POST update/now":
		if u.state().Stage != "ready" {
			fail(w, 409, "The update isn't ready yet.")
			return true
		}
		if u.app.disc.working() {
			fail(w, 409, "A CD is being copied or burned. Wait for it first.")
			return true
		}
		done(w, nil)
		select {
		case u.now <- struct{}{}:
		default:
		}
	default:
		return false
	}
	return true
}

// settle puts a new version that's ready in place as Europa closes, so that the next start is the new one.
func (u *Updates) settle() {
	if u.state().Stage != "ready" {
		return
	}
	if exe, err := ownPath(); err == nil {
		swapFiles(exe)
	}
}

// newer compares versions like 1.10.0 and 1.9.2.
func newer(a, b string) bool {
	x, y := strings.Split(a, "."), strings.Split(b, ".")
	for i := range min(len(x), len(y)) {
		if len(x[i]) != len(y[i]) {
			return len(x[i]) > len(y[i])
		}
		if x[i] != y[i] {
			return x[i] > y[i]
		}
	}
	return len(x) > len(y)
}
