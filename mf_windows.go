package main

// Windows' own decoders (Media Foundation), for the kinds of files Europa doesn't read itself, and its MP3
// encoder.

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	mfplat      = windows.NewLazySystemDLL("mfplat.dll")
	mfreadwrite = windows.NewLazySystemDLL("mfreadwrite.dll")

	pMFStartup    = mfplat.NewProc("MFStartup")
	pMFMediaType  = mfplat.NewProc("MFCreateMediaType")
	pMFSample     = mfplat.NewProc("MFCreateSample")
	pMFBuffer     = mfplat.NewProc("MFCreateMemoryBuffer")
	pSourceReader = mfreadwrite.NewProc("MFCreateSourceReaderFromURL")
	pSinkWriter   = mfreadwrite.NewProc("MFCreateSinkWriterFromURL")

	mfMajorType = guid{0x48eba18e, 0xf8c9, 0x4687, [8]byte{0xbf, 0x11, 0x0a, 0x74, 0xc9, 0xf9, 0x6a, 0x8f}}
	mfSubtype   = guid{0xf7e34c9a, 0x42e8, 0x4714, [8]byte{0xb7, 0x4b, 0xcb, 0x29, 0xd7, 0x2c, 0x35, 0xe5}}
	mfChannels  = guid{0x37e48bf5, 0x645e, 0x4c5b, [8]byte{0x89, 0xde, 0xad, 0xa9, 0xe2, 0x9b, 0x69, 0x6a}}
	mfRate      = guid{0x5faeeae7, 0x0290, 0x4c31, [8]byte{0x9e, 0x8a, 0xc5, 0x34, 0xf6, 0x8d, 0x9d, 0xba}}
	mfBits      = guid{0xf2deb57f, 0x40fa, 0x4764, [8]byte{0xaa, 0x33, 0xed, 0x4f, 0x2d, 0x1f, 0xf6, 0x69}}
	mfAlign     = guid{0x322de230, 0x9eeb, 0x43bd, [8]byte{0xab, 0x7a, 0xff, 0x41, 0x22, 0x51, 0x54, 0x1d}}
	mfPerSecond = guid{0x1aab75c8, 0xcfef, 0x451c, [8]byte{0xab, 0x95, 0xac, 0x03, 0x4b, 0x8e, 0x17, 0x31}}
	mfAudio     = guid{0x73647561, 0x0000, 0x0010, [8]byte{0x80, 0x00, 0x00, 0xaa, 0x00, 0x38, 0x9b, 0x71}}
	mfPCM       = guid{1, 0x0000, 0x0010, [8]byte{0x80, 0x00, 0x00, 0xaa, 0x00, 0x38, 0x9b, 0x71}}
	mfMP3       = guid{0x55, 0x0000, 0x0010, [8]byte{0x80, 0x00, 0x00, 0xaa, 0x00, 0x38, 0x9b, 0x71}}
)

var (
	heldAt atomic.Uint32
	held   [512]atomic.Pointer[byte]
)

// ptr gives the address of something to Windows. It's also written down for a while, so that Go neither
// moves nor clears it away during the call.
func ptr[T any](p *T) uintptr {
	held[heldAt.Add(1)%512].Store((*byte)(unsafe.Pointer(p)))
	return uintptr(unsafe.Pointer(p))
}

func mfBegin() error {
	pCoInitializeEx.Call(0, 0)
	if pMFStartup.Find() != nil {
		return errors.New("This Windows has no media features installed.")
	}
	if r, _, _ := pMFStartup.Call(0x20070, 1); int32(r) < 0 {
		return errors.New("Windows' media features didn't start.")
	}
	return nil
}

func pcmType(sub *guid, rate, ch, bits int) *com {
	var t *com
	pMFMediaType.Call(ptr(&t))
	t.call(24, ptr(&mfMajorType), ptr(&mfAudio)) // SetGUID
	t.call(24, ptr(&mfSubtype), ptr(sub))
	if rate != 0 {
		t.call(21, ptr(&mfChannels), uintptr(ch)) // SetUINT32
		t.call(21, ptr(&mfRate), uintptr(rate))
	}
	if bits != 0 {
		t.call(21, ptr(&mfBits), uintptr(bits))
		t.call(21, ptr(&mfAlign), uintptr(ch*bits/8))
		t.call(21, ptr(&mfPerSecond), uintptr(rate*ch*bits/8))
	}
	return t
}

type mfAudioFile struct {
	r              *com
	rate, ch, bits int
	rest           []byte
	end            bool
}

const firstAudio = 0xFFFFFFFD

func openSystemAudio(p string) (audio, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := mfBegin(); err != nil {
		return nil, err
	}
	bad := errors.New("Windows can't read this file.")
	f := &mfAudioFile{}
	if r, _, _ := pSourceReader.Call(ptr(wide(p)), 0, ptr(&f.r)); int32(r) < 0 || f.r == nil {
		return nil, bad
	}
	want := pcmType(&mfPCM, 0, 0, 0)
	defer want.release()
	f.r.call(4, 0xFFFFFFFE, 0) // SetStreamSelection: none of them,
	f.r.call(4, firstAudio, 1) // but the first with sound
	var now *com
	if !f.r.call(7, firstAudio, 0, ptr(want)) || !f.r.call(6, firstAudio, ptr(&now)) || now == nil {
		f.r.release()
		return nil, bad
	}
	defer now.release()
	num := func(k *guid) int { var v uint32; now.call(7, ptr(k), ptr(&v)); return int(v) }
	f.rate, f.ch, f.bits = num(&mfRate), num(&mfChannels), num(&mfBits)
	if f.rate == 0 || f.ch == 0 || f.bits < 16 || f.bits > 32 {
		f.r.release()
		return nil, bad
	}
	return f, nil
}

func (f *mfAudioFile) format() (int, int, int) { return f.rate, f.ch, min(24, f.bits) }
func (f *mfAudioFile) Close() error            { f.r.release(); return nil }

func (f *mfAudioFile) read(out []int32) (int, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	pCoInitializeEx.Call(0, 0)
	for len(f.rest) == 0 {
		if f.end {
			return 0, io.EOF
		}
		var flags uint32
		var sample, buf *com
		if !f.r.call(9, firstAudio, 0, 0, ptr(&flags), 0, ptr(&sample)) || flags&1 != 0 {
			return 0, errors.New("The file is damaged.")
		}
		f.end = flags&2 != 0
		if sample == nil {
			continue
		}
		if sample.call(41, ptr(&buf)) && buf != nil { // ConvertToContiguousBuffer
			var p *byte
			var n uint32
			if buf.call(3, ptr(&p), 0, ptr(&n)) {
				f.rest = bytes.Clone(unsafe.Slice(p, n))
				buf.call(4)
			}
			buf.release()
		}
		sample.release()
	}
	w := f.bits / 8
	n := min(len(out)/f.ch*f.ch, len(f.rest)/w)
	unpack(f.rest[:n*w], out, w, min(24, f.bits), false, false, false)
	if f.rest = f.rest[n*w:]; len(f.rest) < w*f.ch {
		f.rest = nil
	}
	return n, nil
}

// writeMP3 makes the best MP3 there is: 320 kbps.
func writeMP3(w io.Writer, a audio) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := mfBegin(); err != nil {
		return err
	}
	dir, err := os.MkdirTemp("", "europa-mp3-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	p := filepath.Join(dir, "song.mp3")
	bad := errors.New("Windows couldn't make an MP3. Choose FLAC instead.")
	var sink *com
	if r, _, _ := pSinkWriter.Call(ptr(wide(p)), 0, 0, ptr(&sink)); int32(r) < 0 || sink == nil {
		return bad
	}
	made := pcmType(&mfMP3, cdRate, 2, 0)
	made.call(21, ptr(&mfPerSecond), 320000/8)
	plain := pcmType(&mfPCM, cdRate, 2, 16)
	var stream uint32
	ok := sink.call(3, ptr(made), ptr(&stream)) && sink.call(4, uintptr(stream), ptr(plain), 0) && sink.call(5)
	made.release()
	plain.release()
	if !ok {
		sink.release()
		return bad
	}
	var at int64
	_, err = toCD(writerFunc(func(b []byte) (int, error) {
		if len(b) == 0 {
			return 0, nil
		}
		var buf, sample *com
		var to *byte
		pMFBuffer.Call(uintptr(len(b)), ptr(&buf))
		pMFSample.Call(ptr(&sample))
		if buf == nil || sample == nil {
			return 0, bad
		}
		defer buf.release()
		defer sample.release()
		if !buf.call(3, ptr(&to), 0, 0) {
			return 0, bad
		}
		copy(unsafe.Slice(to, len(b)), b)
		buf.call(4)
		buf.call(6, uintptr(len(b)))
		sample.call(42, ptr(buf))
		n := int64(len(b) / 4)
		start, end := at*1e7/cdRate, (at+n)*1e7/cdRate
		at += n
		sample.call(36, uintptr(start))
		sample.call(38, uintptr(end-start))
		if !sink.call(6, uintptr(stream), ptr(sample)) {
			return 0, bad
		}
		return len(b), nil
	}), a, func() bool { return false })
	if err == nil && !sink.call(11) { // Finalize
		err = bad
	}
	sink.release()
	if err != nil {
		return err
	}
	f, err := os.Open(p)
	if err != nil {
		return bad
	}
	defer f.Close()
	_, err = io.Copy(w, f)
	return err
}

type writerFunc func([]byte) (int, error)

func (f writerFunc) Write(b []byte) (int, error) { return f(b) }
