package main

import (
	"runtime"
	"testing"

	"github.com/go-ole/go-ole"
)

// This can run without a CD drive: it asks Windows' burner whether it knows each thing Europa uses.
func TestBurnerNames(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	ole.CoInitializeEx(0, ole.COINIT_APARTMENTTHREADED)
	defer ole.CoUninitialize()
	m := &imapi{}
	defer m.close()
	for kind, names := range map[string][]string{
		"IMAPI2.MsftDiscMaster2":            {"Count", "Item"},
		"IMAPI2.MsftDiscRecorder2":          {"InitializeDiscRecorder", "VolumePathNames"},
		"IMAPI2.MsftDiscFormat2TrackAtOnce": {"Recorder", "ClientName", "CurrentPhysicalMediaType", "MediaPhysicallyBlank", "TotalSectorsOnMedia", "PrepareMedia", "AddAudioTrack", "ReleaseMedia"},
		"IMAPI2.MsftDiscFormat2Erase":       {"Recorder", "ClientName", "FullErase", "EraseMedia"},
	} {
		d, err := m.make(kind)
		if err != nil {
			t.Fatal(kind, err)
		}
		for _, n := range names {
			if _, err := d.GetIDsOfName([]string{n}); err != nil {
				t.Error(kind, n, err)
			}
		}
	}
	t.Log(drives(), inDrive("D:"))
}

func TestTOC(t *testing.T) {
	b := []byte{0, 26, 1, 2, 0, 0x10, 1, 0, 0, 0, 2, 0, 0, 0x10, 2, 0, 0, 3, 24, 63, 0, 0x10, 0xAA, 0, 0, 7, 0, 0}
	x, err := parseTOC(b)
	if err != nil || len(x.Tracks) != 2 || x.Tracks[0].Start != 0 || x.Tracks[1].Start != 15213 || x.End != 31350 || x.Tracks[1].Len != 31350-15213 {
		t.Error(x, err)
	}
}
