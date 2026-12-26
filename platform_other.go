//go:build !windows

package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

const onWindows = false

func prepare()         {}
func watchWindow(*App) {}
func raiseWindow()     {}
func autostart() bool  { return false }
func setAutostart(bool) error {
	return errors.New("On Linux, see “Running Europa as a server” in the read me.")
}
func quiet(*exec.Cmd)                       {}
func showError(s string)                    { fmt.Fprintln(os.Stderr, s) }
func openSystemAudio(string) (audio, error) { return nil, errors.New("none") }
func showInFolder(p string)                 { exec.Command("xdg-open", filepath.Dir(p)).Start() }

func openWeb(u string) { exec.Command("xdg-open", u).Start() }

func musicFolder() string {
	if b, err := exec.Command("xdg-user-dir", "MUSIC").Output(); err == nil {
		if d := strings.TrimSpace(string(b)); d != "" {
			return d
		}
	}
	h, _ := os.UserHomeDir()
	return filepath.Join(h, "Music")
}

func browsers() (out []browser) {
	for _, b := range []browser{{"brave", "Brave", "brave-browser brave"}, {"chrome", "Google Chrome", "google-chrome google-chrome-stable"}, {"chromium", "Chromium", "chromium chromium-browser"}, {"edge", "Microsoft Edge", "microsoft-edge microsoft-edge-stable"}, {"vivaldi", "Vivaldi", "vivaldi"}} {
		for _, n := range strings.Fields(b.path) {
			if p, err := exec.LookPath(n); err == nil {
				out = append(out, browser{b.ID, b.Name, p})
				break
			}
		}
	}
	return
}

// openWindow uses a Chromium kind of browser without its toolbars, or else the usual browser.
func openWindow(address, profile, pref string) error {
	for _, b := range browserOrder(pref) {
		dir := profileOf(profile, b)
		if x, err := filepath.EvalSymlinks(b.path); err == nil && (strings.HasPrefix(b.path, "/snap/") || filepath.Base(x) == "snap") {
			h, _ := os.UserHomeDir() // a snap may only write in its own folder
			dir = filepath.Join(h, "snap", filepath.Base(b.path), "common", "europa-window")
		}
		cmd := exec.Command(b.path, "--app="+address, "--user-data-dir="+dir, "--no-first-run", "--no-default-browser-check", "--disable-sync",
			"--autoplay-policy=no-user-gesture-required", "--disable-extensions", "--class=europa", "--window-size=1180,800")
		if cmd.Start() == nil {
			go cmd.Wait()
			return nil
		}
	}
	if p, err := exec.LookPath("xdg-open"); err == nil {
		return exec.Command(p, address).Start()
	}
	return errors.New("no browser")
}

func openInBrave(u string) {
	if b := browserOrder("brave"); len(b) > 0 && b[0].ID == "brave" {
		if c := exec.Command(b[0].path, u); c.Start() == nil {
			go c.Wait()
			return
		}
	}
	openWeb(u)
}

func pickFolder(title, now string) (string, error) {
	var cmd *exec.Cmd
	if p, err := exec.LookPath("zenity"); err == nil {
		cmd = exec.Command(p, "--file-selection", "--directory", "--title="+title, "--filename="+now+"/")
	} else if p, err := exec.LookPath("kdialog"); err == nil {
		if now == "" {
			now, _ = os.UserHomeDir()
		}
		cmd = exec.Command(p, "--title", title, "--getexistingdirectory", now)
	} else {
		return "", errors.New("no chooser")
	}
	b, err := cmd.Output()
	if _, ok := err.(*exec.ExitError); err != nil && !ok {
		return "", err
	}
	return strings.TrimSpace(string(b)), nil
}

func writeMP3(w io.Writer, a audio) error {
	var cmd *exec.Cmd
	if p, err := exec.LookPath("lame"); err == nil {
		cmd = exec.Command(p, "--quiet", "-r", "-s", "44.1", "--bitwidth", "16", "-m", "j", "-V", "0", "-", "-")
	} else if p, err := exec.LookPath("ffmpeg"); err == nil {
		cmd = exec.Command(p, "-v", "error", "-f", "s16le", "-ar", "44100", "-ac", "2", "-i", "-", "-id3v2_version", "0", "-c:a", "libmp3lame", "-q:a", "0", "-f", "mp3", "-")
	} else {
		return errors.New("Making MP3s needs a small program. On Debian or Ubuntu, install it with: sudo apt install lame. FLAC works without it.")
	}
	cmd.Stdout = w
	in, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	_, err = toCD(in, a, func() bool { return false })
	in.Close()
	if e := cmd.Wait(); err == nil {
		err = e
	}
	return err
}

func popOut(*App, popState) {}

// restart becomes the new version, keeping its place with whatever started it (such as systemd).
func restart(ok string, args []string) error {
	exe, err := ownPath()
	if err != nil {
		return err
	}
	if err := swapFiles(exe); err != nil {
		return err
	}
	err = syscall.Exec(exe, append([]string{exe}, append(args, "-updated", ok)...), os.Environ())
	os.Rename(exe+".old", exe)
	return err
}

func accountName() string { return os.Getenv("USER") }
