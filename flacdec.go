package main

// Reads FLAC.

import (
	"bufio"
	"errors"
	"io"
	"math/bits"
	"os"
)

type bitReader struct {
	r   *bufio.Reader
	acc uint64
	n   uint
	crc uint16
	err error
}

func (b *bitReader) fill() {
	c, err := b.r.ReadByte()
	if err != nil {
		if b.err == nil {
			b.err = err
		}
		c = 0
	}
	b.crc = b.crc<<8 ^ crc16[byte(b.crc>>8)^c]
	b.acc = b.acc<<8 | uint64(c)
	b.n += 8
}

func (b *bitReader) get(n uint) uint64 { // up to 48 bits
	for b.n < n {
		b.fill()
	}
	b.n -= n
	return b.acc >> b.n & (1<<n - 1)
}

func (b *bitReader) signed(n uint) int64 {
	if n == 0 {
		return 0
	}
	return int64(b.get(n)<<(64-n)) >> (64 - n)
}

func (b *bitReader) unary() (z uint32) {
	for {
		if b.n == 0 {
			b.fill()
		}
		left := b.acc & (1<<b.n - 1)
		if left != 0 {
			k := b.n - uint(bits.Len64(left))
			b.n -= k + 1
			return z + uint32(k)
		}
		z += uint32(b.n)
		b.n = 0
		if b.err != nil {
			return
		}
	}
}

type flacFile struct {
	f              *os.File
	b              bitReader
	rate, ch, bits int
	rest           []int32
	c              [8][]int64
	out            []int32
}

var errFLAC = errors.New("The file is damaged.")

func openFLAC(p string) (audio, error) {
	f, err := os.Open(p)
	if err != nil {
		return nil, err
	}
	d := &flacFile{f: f, b: bitReader{r: bufio.NewReaderSize(f, 1<<17)}}
	if err := d.start(); err != nil {
		f.Close()
		return nil, err
	}
	return d, nil
}

func (d *flacFile) start() error {
	h := make([]byte, 10)
	if b, _ := d.b.r.Peek(3); string(b) == "ID3" { // it isn't meant to be there, but some programs add it
		io.ReadFull(d.b.r, h)
		d.b.r.Discard(int(h[6]&127)<<21 | int(h[7]&127)<<14 | int(h[8]&127)<<7 | int(h[9]&127))
	}
	if _, err := io.ReadFull(d.b.r, h[:4]); err != nil || string(h[:4]) != "fLaC" {
		return errFLAC
	}
	for last := false; !last; {
		if _, err := io.ReadFull(d.b.r, h[:4]); err != nil {
			return errFLAC
		}
		last = h[0]&0x80 != 0
		n := int(h[1])<<16 | int(h[2])<<8 | int(h[3])
		if h[0]&127 == 0 && n >= 34 {
			b := make([]byte, n)
			if _, err := io.ReadFull(d.b.r, b); err != nil {
				return errFLAC
			}
			d.rate, d.ch, d.bits = int(b[10])<<12|int(b[11])<<4|int(b[12])>>4, int(b[12]>>1&7)+1, (int(b[12]&1)<<4|int(b[13]>>4))+1
		} else if _, err := d.b.r.Discard(n); err != nil {
			return errFLAC
		}
	}
	if d.rate == 0 || d.bits > 32 || d.bits < 4 {
		return errFLAC
	}
	return nil
}

func (d *flacFile) format() (int, int, int) { return d.rate, d.ch, min(24, max(16, d.bits)) }
func (d *flacFile) Close() error            { return d.f.Close() }

func (d *flacFile) read(out []int32) (int, error) {
	for len(d.rest) == 0 {
		if err := d.frame(); err != nil {
			return 0, err
		}
	}
	n := copy(out[:len(out)/d.ch*d.ch], d.rest)
	d.rest = d.rest[n:]
	return n, nil
}

func (d *flacFile) frame() error {
	b := &d.b
	if x, err := b.r.Peek(2); err != nil || x[0] != 0xFF || x[1]&0xFE != 0xF8 {
		if err != nil && len(x) == 0 || len(x) >= 1 && x[0] != 0xFF {
			return io.EOF // the end, or something another program put after it
		}
		return errFLAC
	}
	b.crc, b.n = 0, 0
	b.get(16)
	size, rate, mode, depth := b.get(4), b.get(4), b.get(4), b.get(3)
	b.get(1)
	for k := bits.LeadingZeros8(^uint8(b.get(8))); k > 1; k-- { // the frame's number; the order in the file is enough
		b.get(8)
	}
	n := 0
	switch {
	case size == 1:
		n = 192
	case size >= 2 && size <= 5:
		n = 576 << (size - 2)
	case size == 6:
		n = int(b.get(8)) + 1
	case size == 7:
		n = int(b.get(16)) + 1
	case size >= 8:
		n = 256 << (size - 8)
	}
	if rate == 12 {
		b.get(8)
	} else if rate == 13 || rate == 14 {
		b.get(16)
	}
	b.get(8)
	ch, bps := int(mode)+1, uint(d.bits)
	if mode >= 8 {
		ch = 2
	}
	if s := [8]uint{0, 8, 12, 0, 16, 20, 24, 32}[depth]; s != 0 && s != bps {
		return errFLAC
	}
	if n == 0 || ch != d.ch || mode > 10 {
		return errFLAC
	}
	for c := range ch {
		if cap(d.c[c]) < n {
			d.c[c] = make([]int64, n)
		}
		d.c[c] = d.c[c][:n]
		k := bps
		if mode == 8 && c == 1 || mode == 9 && c == 0 || mode == 10 && c == 1 {
			k++
		}
		if !d.channel(d.c[c], k) || b.err != nil {
			return errFLAC
		}
	}
	b.n = 0 // up to a whole byte
	want := b.crc
	if b.get(16) != uint64(want) || b.err != nil {
		return errFLAC
	}
	x, y := d.c[0], d.c[1]
	switch mode {
	case 8:
		for i := range x {
			y[i] = x[i] - y[i]
		}
	case 9:
		for i := range x {
			x[i] += y[i]
		}
	case 10:
		for i := range x {
			m := x[i]<<1 | y[i]&1
			x[i], y[i] = (m+y[i])>>1, (m-y[i])>>1
		}
	}
	d.out = d.out[:0]
	up, down := max(0, 16-d.bits), max(0, d.bits-24) // always given as 16 to 24 bits
	for i := range n {
		for c := range ch {
			d.out = append(d.out, int32(d.c[c][i]<<up>>down))
		}
	}
	d.rest = d.out
	return nil
}

func (d *flacFile) channel(s []int64, bps uint) bool {
	b := &d.b
	b.get(1)
	kind, wasted := int(b.get(6)), uint(0)
	if b.get(1) == 1 {
		wasted = uint(b.unary()) + 1
		if wasted >= bps {
			return false
		}
		bps -= wasted
	}
	switch {
	case kind == 0:
		v := b.signed(bps)
		for i := range s {
			s[i] = v
		}
	case kind == 1:
		for i := range s {
			s[i] = b.signed(bps)
		}
	case kind >= 8 && kind <= 12, kind >= 32:
		o, shift := kind-8, uint(0)
		var coef [32]int64
		if kind >= 32 {
			o = kind - 31
		}
		if o > len(s) {
			return false
		}
		for i := range o {
			s[i] = b.signed(bps)
		}
		if kind >= 32 {
			q := uint(b.get(4)) + 1
			shift = uint(b.get(5))
			if q == 16 || shift > 15 {
				return false
			}
			for i := range o {
				coef[i] = b.signed(q)
			}
		} else {
			copy(coef[:], [][]int64{{}, {1}, {2, -1}, {3, -3, 1}, {4, -6, 4, -1}}[o])
		}
		if !d.residual(s, o) {
			return false
		}
		cs := coef[:o]
		for i := o; i < len(s); i++ {
			var p int64
			h := s[i-o : i]
			for k, c := range cs {
				p += c * h[o-1-k]
			}
			s[i] += p >> shift
		}
	default:
		return false
	}
	if wasted > 0 {
		for i := range s {
			s[i] <<= wasted
		}
	}
	return true
}

func (d *flacFile) residual(s []int64, order int) bool {
	b := &d.b
	size := uint(4)
	switch b.get(2) {
	case 0:
	case 1:
		size = 5
	default:
		return false
	}
	part := uint(b.get(4))
	each := len(s) >> part
	if each<<part != len(s) || each < order {
		return false
	}
	i := order
	for p := range 1 << part {
		k := uint(b.get(size))
		end := (p + 1) * each
		if k == 1<<size-1 { // plain numbers
			w := uint(b.get(5))
			for ; i < end; i++ {
				s[i] = b.signed(w)
			}
			continue
		}
		for ; i < end; i++ {
			u := uint64(b.unary())<<k | b.get(k)
			s[i] = int64(u>>1) ^ -int64(u&1)
		}
		if b.err != nil {
			return false
		}
	}
	return true
}
