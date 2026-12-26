package main

// CDs on Linux: read straight from the drive, and burned with wodim, cdrskin or cdrecord.

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"
)

func drives() (out []driveInfo) {
	all, _ := filepath.Glob("/sys/block/sr*")
	for _, d := range all {
		n := filepath.Base(d)
		about := func(f string) string {
			b, _ := os.ReadFile(filepath.Join(d, "device", f))
			return strings.TrimSpace(string(b))
		}
		name := strings.TrimSpace(about("vendor") + " " + about("model"))
		if name == "" {
			name = "CD drive"
		}
		out = append(out, driveInfo{"/dev/" + n, name + " (" + n + ")"})
	}
	return
}

var isDrive = regexp.MustCompile(`^/dev/sr\d+$`)

type linuxCD struct{ f *os.File }

func openDrive(id string) (cdDrive, error) {
	if !isDrive.MatchString(id) {
		return nil, errors.New("Choose a CD drive.")
	}
	f, err := os.OpenFile(id, os.O_RDONLY|unix.O_NONBLOCK, 0)
	if errors.Is(err, os.ErrPermission) {
		return nil, errors.New("Your account isn't allowed to use the CD drive. Add it to the group “cdrom”, then sign in again.")
	}
	if err != nil {
		return nil, errors.New("The CD drive couldn't be opened. " + err.Error())
	}
	return &linuxCD{f}, nil
}
func (c *linuxCD) Close() error { return c.f.Close() }

func (c *linuxCD) ctl(req uintptr, p unsafe.Pointer) error {
	if _, _, e := unix.Syscall(unix.SYS_IOCTL, c.f.Fd(), req, uintptr(p)); e != 0 {
		return e
	}
	return nil
}

func (c *linuxCD) toc() (t toc, err error) {
	var h [2]byte
	if c.ctl(0x5305, unsafe.Pointer(&h)) != nil { // CDROMREADTOCHDR
		return t, errors.New("There's no CD in the drive, or it can't be read.")
	}
	type entry struct {
		track, kind, format, _ byte
		addr                   int32
		mode, _, _, _          byte
	}
	for n := int(h[0]); n <= int(h[1])+1; n++ {
		e := entry{track: byte(n), format: 1} // sectors
		if n > int(h[1]) {
			e.track = 0xAA // the end
		}
		if err := c.ctl(0x5306, unsafe.Pointer(&e)); err != nil { // CDROMREADTOCENTRY
			return t, errors.New("The CD's list of songs couldn't be read.")
		}
		if e.track == 0xAA {
			t.End = int(e.addr)
		} else {
			t.Tracks = append(t.Tracks, cdTrack{No: n, Start: int(e.addr), Data: e.kind>>4&4 != 0})
		}
	}
	t.settle()
	return t, nil
}

func (c *linuxCD) read(at, n int, b []byte) error {
	a := struct {
		addr   int32
		format byte
		n      int32
		buf    *byte
	}{int32(at), 1, int32(n), &b[0]}
	return c.ctl(0x530e, unsafe.Pointer(&a)) // CDROMREADAUDIO
}

func burnTool() string {
	for _, n := range []string{"wodim", "cdrskin", "cdrecord"} {
		if p, err := exec.LookPath(n); err == nil {
			return p
		}
	}
	return ""
}

var errNoTool = errors.New("Burning needs a small program. On Debian or Ubuntu, install it with: sudo apt install wodim")

func inDrive(id string) (b blank) {
	c, err := openDrive(id)
	if err != nil {
		b.Problem = err.Error()
		return
	}
	defer c.Close()
	l := c.(*linuxCD)
	if r, _, _ := unix.Syscall(unix.SYS_IOCTL, l.f.Fd(), 0x5326, 0x7fffffff); r != 4 { // CDROM_DRIVE_STATUS
		b.Problem = "Put an empty CD in the drive."
		return
	}
	b.Disc = true
	tool := burnTool()
	if tool == "" {
		b.Problem = errNoTool.Error()
		return
	}
	out, _ := exec.Command(tool, "-atip", "dev="+id).CombinedOutput()
	b.Rewritable = bytes.Contains(out, []byte("Is erasable"))
	if m := regexp.MustCompile(`ATIP start of lead out:\s*(\d+)`).FindSubmatch(out); m != nil {
		n, _ := strconv.Atoi(string(m[1]))
		b.Seconds = n / 75
	}
	if _, err := l.toc(); err == nil {
		b.Problem = "This CD isn't empty."
		return
	}
	b.Blank = true
	return
}

func eraseDisc(id string) error {
	tool := burnTool()
	if tool == "" {
		return errNoTool
	}
	if !isDrive.MatchString(id) {
		return errors.New("Choose a CD drive.")
	}
	if out, err := exec.Command(tool, "dev="+id, "blank=fast").CombinedOutput(); err != nil {
		return errors.New("The CD couldn't be emptied. " + lastLine(out))
	}
	return nil
}

func lastLine(b []byte) string {
	l := strings.Split(strings.TrimSpace(string(b)), "\n")
	return strings.TrimSpace(l[len(l)-1])
}

func eject(id string) error {
	c, err := openDrive(id)
	if err != nil {
		return err
	}
	defer c.Close()
	if _, _, e := unix.Syscall(unix.SYS_IOCTL, c.(*linuxCD).f.Fd(), 0x5309, 0); e != 0 { // CDROMEJECT
		return errors.New("The drive didn't open.")
	}
	return nil
}

var writing = regexp.MustCompile(`Track (\d+):\s+(\d+) of\s+(\d+) MB`)

func burnDisc(id string, files []string, step func(string, int, float64), stop func() bool) error {
	tool := burnTool()
	if tool == "" {
		return errNoTool
	}
	cmd := exec.Command(tool, append([]string{"-v", "dev=" + id, "-dao", "-audio", "-pad"}, files...)...)
	r, w, err := os.Pipe()
	if err != nil {
		return err
	}
	cmd.Stdout, cmd.Stderr = w, w
	step("Starting the drive", 1, -1)
	err = cmd.Start()
	w.Close()
	defer r.Close()
	if err != nil {
		return err
	}
	over := make(chan bool)
	defer close(over)
	go func() {
		for {
			select {
			case <-over:
				return
			case <-time.After(300 * time.Millisecond):
				if stop() {
					cmd.Process.Signal(os.Interrupt)
					return
				}
			}
		}
	}()
	s := bufio.NewScanner(r)
	s.Split(func(b []byte, end bool) (int, []byte, error) { // progress is written over the same line
		if i := bytes.IndexAny(b, "\r\n"); i >= 0 {
			return i + 1, b[:i], nil
		}
		if end && len(b) > 0 {
			return len(b), b, nil
		}
		return 0, nil, nil
	})
	last := ""
	for s.Scan() {
		line := strings.TrimSpace(s.Text())
		if m := writing.FindStringSubmatch(line); m != nil {
			n, _ := strconv.Atoi(m[1])
			a, _ := strconv.ParseFloat(m[2], 64)
			b, _ := strconv.ParseFloat(m[3], 64)
			step("Burning", n, a/max(1, b))
		} else if strings.HasPrefix(line, "Fixating") {
			step("Finishing the CD", len(files), -1)
		} else if line != "" {
			last = line
		}
	}
	if err := cmd.Wait(); err != nil {
		if stop() {
			return errStopped
		}
		return fmt.Errorf("The CD couldn't be burned. %s", last)
	}
	return nil
}
