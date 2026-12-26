package main

// Reading songs as plain sound, for making CDs and for the kinds that players can't play themselves.

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"unicode/utf16"
)

// audio is sound as whole numbers: all channels of one moment, then the next.
type audio interface {
	format() (rate, ch, bits int)
	read(buf []int32) (int, error) // how many numbers, always whole moments
	Close() error
}

func openAudio(p string) (audio, error) {
	ext := strings.ToLower(filepath.Ext(p))
	var err error
	var a audio
	switch ext {
	case ".wav", ".aif", ".aiff":
		a, err = openPCM(p)
	case ".flac":
		a, err = openFLAC(p)
	default:
		err = errors.New("other")
	}
	if err == nil {
		return a, nil
	}
	if a, err = openSystemAudio(p); err == nil { // what Windows can read
		return a, nil
	}
	if ff, e := exec.LookPath("ffmpeg"); e == nil {
		return openFFmpeg(ff, p)
	}
	if onWindows {
		return nil, fmt.Errorf("Windows can't read this kind of file (%s). It works if ffmpeg is installed.", strings.TrimPrefix(ext, "."))
	}
	return nil, fmt.Errorf("Europa needs ffmpeg for this kind of file (%s). Install it with your system's package manager.", strings.TrimPrefix(ext, "."))
}

// ---- WAV and AIFF

type pcmFile struct {
	f                *os.File
	r                io.Reader
	rate, ch, width  int
	bits             int
	size, start      int64
	big, float, byte bool // byte: 8 bits without a sign
	buf              []byte
}

func openPCM(p string) (audio, error) {
	f, err := os.Open(p)
	if err != nil {
		return nil, err
	}
	i, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, err
	}
	w, err := parseWAV(f, i.Size())
	if err != nil {
		w, err = parseAIFF(f)
	}
	if err != nil {
		f.Close()
		return nil, err
	}
	w.f, w.r = f, io.NewSectionReader(f, w.start, w.size)
	return w, nil
}

var errNotPCM = errors.New("not plain sound")

func parseWAV(f io.ReadSeeker, size int64) (*pcmFile, error) {
	h := make([]byte, 40)
	f.Seek(0, io.SeekStart)
	if _, err := io.ReadFull(f, h[:12]); err != nil || string(h[:4]) != "RIFF" || string(h[8:12]) != "WAVE" {
		return nil, errNotPCM
	}
	w, le := &pcmFile{}, binary.LittleEndian
	for at := int64(12); ; {
		f.Seek(at, io.SeekStart)
		if _, err := io.ReadFull(f, h[:8]); err != nil {
			return nil, errNotPCM
		}
		id, n := string(h[:4]), int64(le.Uint32(h[4:]))
		if id == "fmt " {
			k, _ := io.ReadFull(f, h[:min(40, n)])
			if k < 16 {
				return nil, errNotPCM
			}
			kind := le.Uint16(h)
			if kind == 0xFFFE && k >= 26 {
				kind = le.Uint16(h[24:])
			}
			w.ch, w.rate, w.bits = int(le.Uint16(h[2:])), int(le.Uint32(h[4:])), int(le.Uint16(h[14:]))
			w.width, w.float = (w.bits+7)/8, kind == 3
			w.byte = w.width == 1
			if kind != 1 && kind != 3 {
				return nil, errNotPCM
			}
		}
		if id == "data" {
			w.start, w.size = at+8, min(n, size-at-8) // a file that was cut short, or is still being written
			return w, w.check()
		}
		at += 8 + n + n&1
	}
}

func parseAIFF(f io.ReadSeeker) (*pcmFile, error) {
	h := make([]byte, 26)
	f.Seek(0, io.SeekStart)
	if _, err := io.ReadFull(f, h[:12]); err != nil || string(h[:4]) != "FORM" || string(h[8:11]) != "AIF" {
		return nil, errNotPCM
	}
	w, be := &pcmFile{big: true}, binary.BigEndian
	for at := int64(12); ; {
		f.Seek(at, io.SeekStart)
		if _, err := io.ReadFull(f, h[:8]); err != nil {
			break
		}
		id, n := string(h[:4]), int64(be.Uint32(h[4:]))
		switch id {
		case "COMM":
			k, _ := io.ReadFull(f, h[:min(22, n)])
			if k < 18 {
				return nil, errNotPCM
			}
			w.ch, w.bits = int(be.Uint16(h)), int(be.Uint16(h[6:]))
			w.rate = int(math.Ldexp(float64(be.Uint64(h[10:])), int(be.Uint16(h[8:])&0x7FFF)-16383-63) + .5) // an 80-bit number
			w.width = (w.bits + 7) / 8
			if k >= 22 {
				switch string(h[18:22]) {
				case "NONE", "twos":
				case "sowt":
					w.big = false
				case "fl32", "FL32":
					w.float, w.bits, w.width = true, 32, 4
				default:
					return nil, errNotPCM
				}
			}
		case "SSND":
			w.start, w.size = at+16, n-8
		}
		at += 8 + n + n&1
	}
	return w, w.check()
}

func (w *pcmFile) check() error {
	if w.ch < 1 || w.ch > 8 || w.rate < 4000 || w.rate > 1<<20 || w.width < 1 || w.width > 4 || w.float && w.width != 4 || w.size <= 0 || w.start == 0 {
		return errNotPCM
	}
	w.size -= w.size % int64(w.ch*w.width)
	return nil
}

func (w *pcmFile) format() (int, int, int) { return w.rate, w.ch, min(24, max(16, w.bits)) }
func (w *pcmFile) Close() error            { return w.f.Close() }

func (w *pcmFile) read(out []int32) (int, error) {
	n := len(out) / w.ch * w.ch * w.width
	if len(w.buf) < n {
		w.buf = make([]byte, n)
	}
	k, err := io.ReadFull(w.r, w.buf[:n])
	k -= k % (w.ch * w.width)
	if k == 0 {
		if err == io.ErrUnexpectedEOF || err == nil {
			err = io.EOF
		}
		return 0, err
	}
	_, _, bits := w.format()
	return unpack(w.buf[:k], out, w.width, bits, w.big, w.float, w.byte), nil
}

// unpack turns bytes into numbers of the wanted size (16 to 24 bits).
func unpack(b []byte, out []int32, width, bits int, big, float, unsigned bool) int {
	n := len(b) / width
	for i := range n {
		x := b[i*width : i*width+width]
		var v uint32 // the number at the top of 32 bits
		for k := range width {
			if big {
				v |= uint32(x[k]) << (24 - 8*k)
			} else {
				v |= uint32(x[k]) << (32 - 8*(width-k))
			}
		}
		if unsigned {
			v ^= 1 << 31
		}
		if float {
			f := float64(math.Float32frombits(v)) * float64(int(1)<<(bits-1))
			out[i] = int32(max(-float64(int(1)<<(bits-1)), min(float64(int(1)<<(bits-1)-1), math.Round(f))))
			continue
		}
		out[i] = int32(v) >> (32 - bits)
	}
	return n
}

// ---- everything else, through ffmpeg

type ffmpeg struct {
	pcmFile
	cmd *exec.Cmd
	out io.ReadCloser
}

func openFFmpeg(ff, p string) (audio, error) {
	cmd := exec.Command(ff, "-v", "error", "-nostdin", "-i", p, "-map", "0:a:0", "-f", "s24le", "-ac", "2", "-ar", "44100", "-")
	quiet(cmd)
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return &ffmpeg{pcmFile{r: out, rate: 44100, ch: 2, width: 3, bits: 24}, cmd, out}, nil
}
func (f *ffmpeg) Close() error { f.out.Close(); f.cmd.Process.Kill(); f.cmd.Wait(); return nil }

// ---- to the one format a CD can hold: 44,100 moments a second, stereo, 16 bits

const (
	cdRate   = 44100
	cdSector = 2352 // bytes: 1/75 second
)

// toCD writes a song as CD sound and gives back how many bytes that was.
func toCD(w io.Writer, a audio, stop func() bool) (int64, error) {
	rate, ch, bits := a.format()
	full := float64(int64(1) << (bits - 1))
	rs := newResampler(rate, cdRate)
	in := make([]int32, 8192/ch*ch)
	var total int64
	var bytes []byte
	exact := rate == cdRate && bits == 16
	put := func(x [][2]float64) error {
		bytes = bytes[:0]
		for _, s := range x {
			for _, v := range s {
				v *= 32768
				if !exact { // a trace of noise, so that rounding can't be heard as distortion
					v += rand.Float64() - rand.Float64()
				}
				bytes = binary.LittleEndian.AppendUint16(bytes, uint16(int16(max(-32768, min(32767, math.Round(v))))))
			}
		}
		n, err := w.Write(bytes)
		total += int64(n)
		return err
	}
	for {
		if stop() {
			return total, errStopped
		}
		n, err := a.read(in)
		x := make([][2]float64, n/ch)
		for i := range x {
			s := in[i*ch : i*ch+ch]
			l := float64(s[0]) / full
			r := l
			if ch > 1 {
				r = float64(s[1]) / full
			}
			if ch >= 5 { // surround: the middle one goes to both sides, the back ones a little softer
				c := float64(s[2]) / full
				bl, br := float64(s[ch-2])/full, float64(s[ch-1])/full
				l, r = (l+.707*c+.707*bl)/2.414, (r+.707*c+.707*br)/2.414
			}
			x[i] = [2]float64{l, r}
		}
		if e := put(rs.push(x)); e != nil {
			return total, e
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return total, err
		}
	}
	return total, put(rs.end())
}

// resampler changes how many moments there are in a second, with a windowed sinc filter.
type resampler struct {
	from, to int // without their common divisor
	half     int
	table    [][]float64 // one filter for each place between two moments
	hold     [][2]float64
	pos      int // of the next result, in steps of 1/to, from the start of hold
	same     bool
}

func newResampler(from, to int) *resampler {
	a, b := from, to
	for b != 0 {
		a, b = b, a%b
	}
	r := &resampler{from: from / a, to: to / a, same: from == to}
	if r.same {
		return r
	}
	cut := min(1, float64(to)/float64(from)) * .97
	r.half = int(math.Ceil(48 / cut))
	bessel := func(x float64) float64 {
		s, t := 1., 1.
		for k := 1.; k < 40; k++ {
			t *= (x / 2 / k) * (x / 2 / k)
			s += t
		}
		return s
	}
	const beta = 10
	r.table = make([][]float64, r.to)
	for p := range r.table {
		t, sum := make([]float64, 2*r.half), 0.
		for i := range t {
			d := float64(i-r.half+1) - float64(p)/float64(r.to)
			w := d / float64(r.half)
			if w <= -1 || w >= 1 {
				continue
			}
			v := cut
			if d != 0 {
				v = math.Sin(math.Pi*d*cut) / (math.Pi * d)
			}
			t[i] = v * bessel(beta*math.Sqrt(1-w*w)) / bessel(beta)
			sum += t[i]
		}
		for i := range t {
			t[i] /= sum
		}
		r.table[p] = t
	}
	r.hold = make([][2]float64, r.half-1) // silence before the start
	return r
}

func (r *resampler) push(x [][2]float64) [][2]float64 {
	if r.same {
		return x
	}
	r.hold = append(r.hold, x...)
	var out [][2]float64
	for {
		i := r.pos / r.to
		if i+2*r.half > len(r.hold) {
			break
		}
		t := r.table[r.pos%r.to]
		var s [2]float64
		for k, h := range r.hold[i : i+2*r.half] {
			s[0] += h[0] * t[k]
			s[1] += h[1] * t[k]
		}
		out = append(out, s)
		r.pos += r.from
	}
	if i := r.pos / r.to; i > 0 {
		i = min(i, len(r.hold))
		r.hold = append(r.hold[:0], r.hold[i:]...)
		r.pos -= i * r.to
	}
	return out
}

func (r *resampler) end() [][2]float64 {
	if r.same {
		return nil
	}
	return r.push(make([][2]float64, r.half))
}

var errStopped = errors.New("Stopped.")

// wavHeader is for CD sound of n bytes.
func wavHeader(n int64) []byte {
	b := append([]byte("RIFF"), binary.LittleEndian.AppendUint32(nil, uint32(36+n))...)
	b = append(b, "WAVEfmt \x10\x00\x00\x00\x01\x00\x02\x00"...)
	b = binary.LittleEndian.AppendUint32(b, cdRate)
	b = binary.LittleEndian.AppendUint32(b, cdRate*4)
	b = append(b, "\x04\x00\x10\x00data"...)
	return binary.LittleEndian.AppendUint32(b, uint32(n))
}

func utf16s(s string) []uint16 { return utf16.Encode([]rune(s)) }
