package main

// CDs on Windows: read straight from the drive, and burned with the burner that's part of Windows (IMAPI).

import (
	"errors"
	"fmt"
	"os"
	"regexp"
	"runtime"
	"strings"
	"unsafe"

	"github.com/go-ole/go-ole"
	"golang.org/x/sys/windows"
)

func drives() (out []driveInfo) {
	mask, _ := windows.GetLogicalDrives()
	for i := range 26 {
		d := string(rune('A'+i)) + ":"
		if mask&(1<<i) != 0 && windows.GetDriveType(wide(d+`\`)) == windows.DRIVE_CDROM {
			out = append(out, driveInfo{d, "CD drive " + d})
		}
	}
	return
}

var isDrive = regexp.MustCompile(`^[A-Z]:$`)

type windowsCD struct{ h windows.Handle }

func openDrive(id string) (cdDrive, error) {
	if !isDrive.MatchString(id) {
		return nil, errors.New("Choose a CD drive.")
	}
	h, err := windows.CreateFile(wide(`\\.\`+id), windows.GENERIC_READ, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		return nil, errors.New("The CD drive couldn't be opened. " + err.Error())
	}
	return &windowsCD{h}, nil
}

func (c *windowsCD) Close() error { return windows.CloseHandle(c.h) }

func (c *windowsCD) toc() (t toc, err error) {
	b := make([]byte, 804) // CDROM_TOC: length, first, last, then up to 100 times 8 bytes
	var n uint32
	if windows.DeviceIoControl(c.h, 0x24000, nil, 0, &b[0], uint32(len(b)), &n, nil) != nil || n < 12 {
		return t, errors.New("There's no CD in the drive, or it can't be read.")
	}
	return parseTOC(b[:n])
}

func parseTOC(b []byte) (t toc, err error) {
	for i := 4; i+8 <= len(b); i += 8 {
		at := (int(b[i+5])*60+int(b[i+6]))*75 + int(b[i+7]) - 150
		if b[i+2] == 0xAA {
			t.End = at
			break
		}
		t.Tracks = append(t.Tracks, cdTrack{No: int(b[i+2]), Start: at, Data: b[i+1]&4 != 0})
	}
	if len(t.Tracks) == 0 || t.End == 0 {
		return t, errors.New("The CD's list of songs couldn't be read.")
	}
	t.settle()
	return t, nil
}

func (c *windowsCD) read(at, n int, b []byte) error {
	ask := struct { // RAW_READ_INFO
		offset int64
		count  uint32
		mode   uint32
	}{int64(at) * 2048, uint32(n), 2} // CDDA
	var got uint32
	err := windows.DeviceIoControl(c.h, 0x2403E, (*byte)(unsafe.Pointer(&ask)), 16, &b[0], uint32(n*cdSector), &got, nil)
	if err == nil && int(got) != n*cdSector {
		err = errors.New("short read")
	}
	return err
}

func eject(id string) error {
	c, err := openDrive(id)
	if err != nil {
		return err
	}
	defer c.Close()
	var n uint32
	if windows.DeviceIoControl(c.(*windowsCD).h, 0x2D4808, nil, 0, nil, 0, &n, nil) != nil {
		return errors.New("The drive didn't open.")
	}
	return nil
}

// ---- burning

type imapi struct{ objs []*ole.IDispatch }

func (m *imapi) make(name string) (*ole.IDispatch, error) {
	id, err := ole.CLSIDFromProgID(name)
	if err != nil {
		return nil, errors.New("This Windows has no CD burner built in.")
	}
	u, err := ole.CreateInstance(id, ole.IID_IDispatch)
	if err != nil {
		return nil, plainly(err)
	}
	d := (*ole.IDispatch)(unsafe.Pointer(u))
	m.objs = append(m.objs, d)
	return d, nil
}

func (m *imapi) close() {
	for _, d := range m.objs {
		d.Release()
	}
}

func use(d *ole.IDispatch, kind int16, name string, args ...any) (*ole.VARIANT, error) {
	ids, err := d.GetIDsOfName([]string{name})
	if err != nil {
		return nil, fmt.Errorf("Windows' CD burner doesn't know “%s”.", name)
	}
	v, err := d.Invoke(ids[0], kind, args...)
	return v, plainly(err)
}
func get(d *ole.IDispatch, name string, args ...any) (any, error) {
	v, err := use(d, ole.DISPATCH_PROPERTYGET, name, args...)
	if err != nil {
		return nil, err
	}
	return v.Value(), nil
}

func number(v any) int {
	switch n := v.(type) {
	case int32:
		return int(n)
	case uint32:
		return int(n)
	case int64:
		return int(n)
	case int16:
		return int(n)
	}
	return 0
}

// plainly turns the burner's most common problems into words.
func plainly(err error) error {
	var e *ole.OleError
	if err == nil || !errors.As(err, &e) {
		return err
	}
	code := uint32(e.Code())
	if code == 0x80020009 {
		if x, ok := e.SubError().(ole.EXCEPINFO); ok && x.SCODE() != 0 {
			code = x.SCODE()
		}
	}
	switch code {
	case 0xC0AA0202:
		return errors.New("Put an empty CD in the drive.")
	case 0xC0AA0203, 0xC0AA0204:
		return errors.New("This disc can't be used. It needs an empty CD-R or CD-RW.")
	case 0xC0AA0205, 0xC0AA0206, 0xC0AA0207:
		return errors.New("The drive isn't ready yet. Wait a moment and try again.")
	case 0xC0AA0002:
		return errStopped
	case 0xC0AA0210, 0x80070020:
		return errors.New("Another program is using the CD drive. Close it and try again.")
	}
	return fmt.Errorf("Windows' CD burner says: %s (%08X)", strings.TrimSpace(e.Error()), code)
}

// withRecorder finds the burner for a drive letter.
func withRecorder(id string, fn func(m *imapi, rec *ole.IDispatch) error) error {
	if !isDrive.MatchString(id) {
		return errors.New("Choose a CD drive.")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if ole.CoInitializeEx(0, ole.COINIT_APARTMENTTHREADED) == nil {
		defer ole.CoUninitialize()
	}
	m := &imapi{}
	defer m.close()
	master, err := m.make("IMAPI2.MsftDiscMaster2")
	if err != nil {
		return err
	}
	n, err := get(master, "Count")
	if err != nil {
		return err
	}
	for i := range number(n) {
		name, err := get(master, "Item", int32(i))
		if err != nil {
			continue
		}
		rec, err := m.make("IMAPI2.MsftDiscRecorder2")
		if err != nil {
			return err
		}
		if _, err := use(rec, ole.DISPATCH_METHOD, "InitializeDiscRecorder", name); err != nil {
			continue
		}
		v, err := use(rec, ole.DISPATCH_PROPERTYGET, "VolumePathNames")
		if err != nil {
			continue
		}
		if a := v.ToArray(); a != nil {
			for _, p := range a.ToValueArray() {
				if s, ok := p.(string); ok && strings.HasPrefix(strings.ToUpper(s), id) {
					return fn(m, rec)
				}
			}
		}
	}
	return errors.New("This drive can only read CDs, not burn them.")
}

func (m *imapi) writer(rec *ole.IDispatch, kind string) (*ole.IDispatch, error) {
	f, err := m.make(kind)
	if err != nil {
		return nil, err
	}
	if _, err := use(f, ole.DISPATCH_PROPERTYPUT, "Recorder", rec); err != nil {
		return nil, err
	}
	if _, err := use(f, ole.DISPATCH_PROPERTYPUT, "ClientName", "Europa"); err != nil {
		return nil, err
	}
	return f, nil
}

func inDrive(id string) (b blank) {
	if err := withRecorder(id, func(m *imapi, rec *ole.IDispatch) error {
		f, err := m.writer(rec, "IMAPI2.MsftDiscFormat2TrackAtOnce")
		if err != nil {
			return err
		}
		kind, err := get(f, "CurrentPhysicalMediaType")
		if err != nil {
			return errors.New("Put an empty CD in the drive.")
		}
		b.Disc, b.Rewritable = true, number(kind) == 3 // CD-RW
		if k := number(kind); k != 2 && k != 3 {
			return errors.New("This disc can't hold a music CD. It needs an empty CD-R or CD-RW.")
		}
		if v, _ := get(f, "MediaPhysicallyBlank"); v != true {
			return errors.New("This CD isn't empty.")
		}
		b.Blank = true
		if n, err := get(f, "TotalSectorsOnMedia"); err == nil {
			b.Seconds = number(n) / 75
		}
		return nil
	}); err != nil {
		b.Problem = err.Error()
	}
	return
}

func eraseDisc(id string) error {
	return withRecorder(id, func(m *imapi, rec *ole.IDispatch) error {
		f, err := m.writer(rec, "IMAPI2.MsftDiscFormat2Erase")
		if err != nil {
			return err
		}
		if _, err := use(f, ole.DISPATCH_PROPERTYPUT, "FullErase", false); err != nil {
			return err
		}
		_, err = use(f, ole.DISPATCH_METHOD, "EraseMedia")
		return err
	})
}

var pStreamOnFile = windows.NewLazySystemDLL("shlwapi.dll").NewProc("SHCreateStreamOnFileEx")

// openStream hands Windows a file of plain sound.
func openStream(p string) (*ole.IUnknown, error) {
	var s *ole.IUnknown
	if r, _, _ := pStreamOnFile.Call(ptr(wide(p)), 0x20, 0, 0, 0, ptr(&s)); int32(r) < 0 || s == nil {
		return nil, errors.New("A song that was made ready couldn't be opened again.")
	}
	return s, nil
}

func burnDisc(id string, files []string, step func(string, int, float64), stop func() bool) error {
	return withRecorder(id, func(m *imapi, rec *ole.IDispatch) error {
		f, err := m.writer(rec, "IMAPI2.MsftDiscFormat2TrackAtOnce")
		if err != nil {
			return err
		}
		step("Starting the drive", 1, -1)
		if _, err := use(f, ole.DISPATCH_METHOD, "PrepareMedia"); err != nil {
			return err
		}
		var bad error
		for i, p := range files {
			if stop() {
				bad = errStopped
				break
			}
			step("Burning", i+1, -1)
			if err := cutHeader(p); err != nil {
				bad = err
				break
			}
			s, err := openStream(p)
			if err != nil {
				bad = err
				break
			}
			_, bad = use(f, ole.DISPATCH_METHOD, "AddAudioTrack", s)
			s.Release()
			if bad != nil {
				break
			}
		}
		step("Finishing the CD", len(files), -1)
		if _, err := use(f, ole.DISPATCH_METHOD, "ReleaseMedia"); bad == nil {
			bad = err
		}
		return bad
	})
}

// cutHeader leaves only the sound of a WAV file made by burn: Windows' burner wants nothing else.
func cutHeader(p string) error {
	b, err := os.ReadFile(p)
	if err != nil {
		return err
	}
	return os.WriteFile(p, b[44:], 0o600)
}
