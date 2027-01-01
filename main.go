// Europa: a music player and music server. It plays the music on this computer in a window of its own,
// copies and burns CDs, and can share the music with your phone and your other computers.
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	qrcode "github.com/skip2/go-qrcode"
)

const appVersion = "1.3.3"

const firstPort = 47961 // the window's; other computers use sharePort

type session struct {
	Port  int    `json:"port"`
	Token string `json:"token"`
}

type list []string

func (l *list) String() string     { return fmt.Sprint(*l) }
func (l *list) Set(s string) error { *l = append(*l, s); return nil }

func main() {
	var music list
	dir := flag.String("data", "", "folder to keep settings in")
	noWindow := flag.Bool("no-window", false, "don't open a window; print its address (for testing)")
	server := flag.Bool("server", false, "only share music, without a window")
	pair := flag.Bool("pair", false, "print a code for someone who may listen to the music here, then stop")
	pairFull := flag.Bool("pair-computer", false, "the same as --pair-own")
	flag.BoolVar(pairFull, "pair-own", false, "print a code for your own phone or computer, which then has everything: name, friends, podcasts, radio, videos and settings, then stop")
	port := flag.Int("port", 0, "port for phones and other computers (47960 unless you choose another)")
	pretend := flag.String("pretend-cd", "", "use a folder of songs as if it were a CD drive (for testing)")
	updated := flag.String("updated", "", "written once this version runs (used by updates)")
	phone := flag.Bool("phone", false, "used by the Android app, which runs this program itself")
	flag.Var(&music, "music", "add this music folder (can be given more than once)")
	flag.Parse()
	*pair = *pair || *pairFull
	ownDir := *dir != ""
	profile := filepath.Join(*dir, "window")
	if !ownDir {
		c, err := os.UserConfigDir()
		if err != nil {
			stopWith("Europa couldn't find where to keep its settings. " + err.Error())
		}
		*dir = filepath.Join(c, "Europa")
		profile = filepath.Join(*dir, "window")
		if c, err := os.UserCacheDir(); err == nil {
			profile = filepath.Join(c, "Europa", "window")
		}
	}
	if err := os.MkdirAll(*dir, 0o700); err != nil {
		stopWith("Europa couldn't make its settings folder. " + err.Error())
	}
	if *phone {
		beginPhone(*dir)
	}
	var files []string
	for _, f := range flag.Args() {
		if p, err := filepath.Abs(f); err == nil {
			files = append(files, p)
		}
	}
	for i, f := range music {
		if p, err := filepath.Abs(f); err == nil {
			music[i] = p
		}
		if s, err := os.Stat(music[i]); err != nil || !s.IsDir() {
			fmt.Fprintf(os.Stderr, "Europa can't find the folder %s. Capital letters matter on Linux.\n", music[i])
		}
	}

	sesFile := filepath.Join(*dir, "session.json")
	if *updated != "" {
		os.Remove(sesFile) // the version before this one has just stopped
	}
	ask := asked{Files: files, Music: music, Pair: *pair, Full: *pairFull, Window: !*noWindow && !*server && !*pair}
	if ans, ok := handOver(sesFile, ask); ok {
		if ans.Error != "" {
			stopWith(ans.Error)
		}
		if ans.Code != "" {
			printCode(ans, *pairFull)
		} else if ans.Raise {
			raiseWindow()
		} else if ans.URL != "" {
			openWindow(ans.URL, profile, ans.Browser)
		} else if *server {
			fmt.Println("Europa is already running.")
		}
		return
	}
	if *pair {
		stopWith("Europa isn't running yet. Start it first (europa --server), then run europa --pair again.")
	}

	prepare()
	a := newApp(*dir, profile)
	a.pretend = *pretend
	a.alwaysOn = *server || *noWindow
	a.lib.addFolders(music)
	var ln net.Listener
	var err error
	for p := firstPort; p < firstPort+20; p++ {
		if ln, err = net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", p)); err == nil {
			a.port = p
			break
		}
	}
	if ln == nil {
		stopWith("Europa couldn't start. " + err.Error())
	}
	b, _ := json.Marshal(session{a.port, a.token})
	os.WriteFile(sesFile, b, 0o600)
	defer func() { // after an update it's the new version's already
		if now, err := os.ReadFile(sesFile); err == nil && bytes.Equal(now, b) {
			os.Remove(sesFile)
		}
	}()
	web := &http.Server{Handler: a, ReadHeaderTimeout: 10 * time.Second}
	go web.Serve(ln)
	waiting := false
	if *port != 0 || *server {
		if err := a.share.set(true, *port); err != nil && *server { // the one before it may still be closing
			waiting = true
			fmt.Fprintln(os.Stderr, err, "It starts as soon as the port is free. Another port can be chosen with --port.")
			go func() {
				for a.share.set(true, *port) != nil {
					time.Sleep(time.Second)
				}
				a.sayShared()
			}()
		} else if err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
	} else {
		a.share.begin()
	}
	a.far.begin()
	a.open(files)
	go a.lib.watch()
	go a.updates.watch()
	if inPhone() {
		go endWithApp(a)
	}

	switch {
	case *noWindow:
		fmt.Println(a.ticket())
	case *server:
		if !waiting {
			a.sayShared()
		}
	default:
		if openWindow(a.ticket(), profile, a.windowBrowser()) != nil {
			os.Remove(sesFile)
			stopWith("Europa couldn't open its window. It needs Brave, Microsoft Edge, Google Chrome or Chromium.")
		}
	}
	watchWindow(a)
	if *updated != "" {
		os.WriteFile(*updated, []byte(appVersion), 0o600)
	}
	if exe, err := ownPath(); err == nil {
		os.Remove(exe + ".old")
	}
	again := func() { // the new version takes over
		windowed := a.hasWindow()
		a.tell("bye", nil)
		time.Sleep(1500 * time.Millisecond)
		close(a.quit)
		web.Close()
		a.share.stop()
		os.Remove(sesFile)
		args := []string{}
		if ownDir {
			args = append(args, "-data", *dir)
		}
		if !windowed {
			args = append(args, "--server")
		}
		if *noWindow {
			args = append(args, "-no-window")
		}
		if err := restart(filepath.Join(*dir, "update-ok"), args); err != nil {
			v := a.updates.state().Version
			os.WriteFile(filepath.Join(*dir, "update-failed"), []byte(v), 0o600) // it isn't tried again
			if exe, e := ownPath(); e == nil {
				exec.Command(exe, args...).Start()
			}
			showError("Europa " + v + " couldn't start (" + err.Error() + "), so the version you had is back.")
		}
	}
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	for !a.idle() {
		select {
		case <-stop:
			a.disc.cancel()
			a.updates.settle()
			return
		case <-a.updates.now:
			again()
			return
		case <-a.quit:
			time.Sleep(300 * time.Millisecond) // the window gets its answer
			a.updates.settle()
			return
		case <-time.After(time.Second):
			if _, err := os.Stat(sesFile); os.IsNotExist(err) { // versions up to 1.1.1 took it away after an update
				os.WriteFile(sesFile, b, 0o600)
			}
			if a.updates.quietNow() {
				again()
				return
			}
		}
	}
	a.updates.settle()
}

func printCode(ans answer, full bool) {
	fmt.Printf("\nCode:     %s   (works once, for ten minutes)\n", ans.Code)
	for _, x := range ans.Places {
		fmt.Printf("Address:  %s   (%s)\n", x.URL, x.About)
	}
	if full {
		fmt.Println("\nOnly for your own devices: whoever uses it can do everything here.")
	}
	for _, x := range ans.Places[:min(2, len(ans.Places))] {
		if q, err := qrcode.New(x.URL+"/#"+ans.Code, qrcode.Low); err == nil {
			fmt.Printf("\nIn the Europa app, press “Scan the code” and point the phone at this (%s):\n%s", x.About, q.ToSmallString(false))
		}
	}
	if full {
		fmt.Println("\nOn a computer: open Settings in Europa, press “Connect to another Europa”, and paste one of these:")
		for _, x := range ans.Places {
			fmt.Printf("  %s/#%s\n", x.URL, ans.Code)
		}
	}
	fmt.Println()
}

func stopWith(msg string) {
	showError(msg)
	os.Exit(1)
}

func (a *App) sayShared() {
	fmt.Printf("Europa %s is sharing music on port %d.\nTo connect your own phone or computer, run: europa --pair-own\nTo let someone else listen, run: europa --pair\n", appVersion, a.share.state().Port)
}
