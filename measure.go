package main

// How long a song is, from the start (or end) of its file, without playing it.

import (
	"bytes"
	"encoding/binary"
	"io"
	"math"
	"os"
)

func measure(f io.ReadSeeker, size int64, ext string) (seconds float64, rate int) {
	head := make([]byte, 64)
	at := func(off int64, b []byte) bool {
		if _, err := f.Seek(off, io.SeekStart); err != nil {
			return false
		}
		_, err := io.ReadFull(f, b)
		return err == nil
	}
	if !at(0, head) {
		return
	}
	start := int64(0)
	if string(head[:3]) == "ID3" {
		start = 10 + int64(head[6]&127)<<21 + int64(head[7]&127)<<14 + int64(head[8]&127)<<7 + int64(head[9]&127)
		if !at(start, head) {
			return
		}
	}
	be, le := binary.BigEndian, binary.LittleEndian
	switch {
	case string(head[:4]) == "fLaC":
		b := head[8:]
		rate = int(b[10])<<12 | int(b[11])<<4 | int(b[12])>>4
		n := uint64(b[13]&15)<<32 | uint64(be.Uint32(b[14:]))
		if rate > 0 {
			seconds = float64(n) / float64(rate)
		}
	case string(head[:4]) == "RIFF" && string(head[8:12]) == "WAVE":
		w, err := parseWAV(f, size)
		if err == nil {
			return float64(w.size) / float64(w.rate*w.ch*w.width), w.rate
		}
	case string(head[:4]) == "FORM":
		w, err := parseAIFF(f)
		if err == nil {
			return float64(w.size) / float64(w.rate*w.ch*w.width), w.rate
		}
	case string(head[4:8]) == "ftyp":
		return mp4Length(f, size)
	case string(head[:4]) == "wvpk":
		if k := le.Uint32(head[24:]) >> 23 & 15; k < 15 {
			rate = []int{6000, 8000, 9600, 11025, 12000, 16000, 22050, 24000, 32000, 44100, 48000, 64000, 88200, 96000, 192000}[k]
			if n := le.Uint32(head[12:]); n != 1<<32-1 {
				seconds = float64(n) / float64(rate)
			}
		}
	case string(head[:4]) == "OggS":
		first := make([]byte, 512)
		if !at(0, first) {
			return
		}
		skip := uint64(0)
		if i := bytes.Index(first, []byte("OpusHead")); i > 0 {
			rate, skip = 48000, uint64(le.Uint16(first[i+10:]))
		} else if i := bytes.Index(first, []byte("\x01vorbis")); i > 0 {
			rate = int(le.Uint32(first[i+12:]))
		}
		n := min(size, 70000)
		end := make([]byte, n)
		if rate == 0 || !at(size-n, end) {
			return
		}
		if i := bytes.LastIndex(end, []byte("OggS")); i >= 0 && i+14 <= len(end) {
			if g := le.Uint64(end[i+6:]); g > skip && g < 1<<50 {
				seconds = float64(g-skip) / float64(rate)
			}
		}
	case ext == ".mp3":
		return mp3Length(f, start, size)
	case ext == ".aac":
		return
	case ext == ".wma":
		// the file header has the play time in 100 ns steps, and how much of it is waiting at the start
		b := make([]byte, 4096)
		f.Seek(0, io.SeekStart)
		k, _ := io.ReadFull(f, b)
		guid := []byte{0xA1, 0xDC, 0xAB, 0x8C, 0x47, 0xA9, 0xCF, 0x11, 0x8E, 0xE4, 0x00, 0xC0, 0x0C, 0x20, 0x53, 0x65}
		if i := bytes.Index(b[:k], guid); i >= 0 && i+88 < k {
			seconds = float64(le.Uint64(b[i+64:]))/1e7 - float64(le.Uint64(b[i+80:]))/1e3
		}
	}
	if math.IsNaN(seconds) || seconds < 0 || seconds > 1e6 {
		seconds = 0
	}
	return
}

func mp3Length(f io.ReadSeeker, start, size int64) (float64, int) {
	b := make([]byte, 64<<10)
	f.Seek(start, io.SeekStart)
	n, _ := io.ReadFull(f, b)
	b = b[:n]
	bitrates := [2][16]int{{0, 32, 40, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320, 0}, {0, 8, 16, 24, 32, 40, 48, 56, 64, 80, 96, 112, 128, 144, 160, 0}}
	frame := func(i int) (length, rate, samples, kbps, side int) {
		if i+4 > len(b) || b[i] != 0xFF || b[i+1]&0xE0 != 0xE0 || b[i+1]>>1&3 != 1 {
			return
		}
		ver, r, k := b[i+1]>>3&3, int(b[i+2]>>2&3), int(b[i+2]>>4)
		if ver == 1 || r == 3 {
			return
		}
		rate, samples = []int{44100, 48000, 32000}[r], 1152
		kbps, side = bitrates[0][k], 32
		mono := b[i+3]>>6 == 3
		if mono {
			side = 17
		}
		if ver != 3 {
			samples, kbps = 576, bitrates[1][k]
			if rate /= 2; ver == 0 {
				rate /= 2
			}
			if side = 17; mono {
				side = 9
			}
		}
		if kbps == 0 {
			return
		}
		length = samples/8*kbps*1000/rate + int(b[i+2]>>1&1)
		return
	}
	for i := 0; i+4 < len(b); i++ {
		l, rate, samples, kbps, side := frame(i)
		if l == 0 {
			continue
		}
		if l2, r2, _, _, _ := frame(i + l); i+l+4 < len(b) && (l2 == 0 || r2 != rate) {
			continue // it only looked like the start of one
		}
		if x := i + 4 + side; x+12 <= len(b) && (string(b[x:x+4]) == "Xing" || string(b[x:x+4]) == "Info") && b[x+7]&1 != 0 {
			return float64(binary.BigEndian.Uint32(b[x+8:])) * float64(samples) / float64(rate), rate
		}
		if x := i + 36; x+18 <= len(b) && string(b[x:x+4]) == "VBRI" {
			return float64(binary.BigEndian.Uint32(b[x+14:])) * float64(samples) / float64(rate), rate
		}
		return float64(size-start-int64(i)) * 8 / float64(kbps*1000), rate
	}
	return 0, 0
}

// atom finds a part of an MP4 file by its path, and gives where its content starts and ends.
func atom(f io.ReadSeeker, from, to int64, path ...string) (int64, int64, bool) {
	h := make([]byte, 16)
	for from+8 <= to {
		f.Seek(from, io.SeekStart)
		if _, err := io.ReadFull(f, h[:8]); err != nil {
			break
		}
		n, start := int64(binary.BigEndian.Uint32(h)), from+8
		if n == 1 {
			if _, err := io.ReadFull(f, h[8:]); err != nil {
				break
			}
			n, start = int64(binary.BigEndian.Uint64(h[8:])), from+16
		} else if n == 0 {
			n = to - from
		}
		if n < 8 {
			break
		}
		if string(h[4:8]) == path[0] {
			if len(path) == 1 {
				return start, from + n, true
			}
			if path[0] == "stsd" {
				start += 8
			}
			return atom(f, start, from+n, path[1:]...)
		}
		from += n
	}
	return 0, 0, false
}

func mp4Length(f io.ReadSeeker, size int64) (float64, int) {
	a, _, ok := atom(f, 0, size, "moov", "mvhd")
	if !ok {
		return 0, 0
	}
	b := make([]byte, 32)
	f.Seek(a, io.SeekStart)
	if _, err := io.ReadFull(f, b); err != nil {
		return 0, 0
	}
	scale, n := float64(binary.BigEndian.Uint32(b[12:])), float64(binary.BigEndian.Uint32(b[16:]))
	if b[0] == 1 {
		scale, n = float64(binary.BigEndian.Uint32(b[20:])), float64(binary.BigEndian.Uint64(b[24:]))
	}
	if scale == 0 {
		return 0, 0
	}
	return n / scale, 0
}

// isALAC says whether an .m4a holds Apple Lossless, which browsers don't play.
func isALAC(p string) bool {
	f, err := os.Open(p)
	if err != nil {
		return false
	}
	defer f.Close()
	b := make([]byte, 12)
	i, err := f.Stat()
	if _, e := io.ReadFull(f, b); e != nil || err != nil || string(b[4:8]) != "ftyp" {
		return false
	}
	_, _, ok := atom(f, 0, i.Size(), "moov", "trak", "mdia", "minf", "stbl", "stsd", "alac")
	return ok
}
