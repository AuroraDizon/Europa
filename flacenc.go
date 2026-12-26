package main

// Writes FLAC: sound made about half as big without losing anything. Copied CDs are kept this way.

import (
	"crypto/md5"
	"encoding/binary"
	"io"
	"math"
	"math/bits"
	"slices"
	"sync"
)

type bitWriter struct {
	b   []byte
	acc uint64
	n   uint // bits waiting in acc
}

func (w *bitWriter) put(v uint64, n uint) {
	for n > 32 {
		w.put(v>>32&(1<<(n-32)-1), n-32)
		n = 32
	}
	w.acc = w.acc<<n | v&(1<<n-1)
	for w.n += n; w.n >= 8; {
		w.n -= 8
		w.b = append(w.b, byte(w.acc>>w.n))
	}
}
func (w *bitWriter) zeros(n uint32) {
	for ; n > 32; n -= 32 {
		w.put(0, 32)
	}
	w.put(0, uint(n))
}
func (w *bitWriter) align() {
	if w.n > 0 {
		w.put(0, 8-w.n)
	}
}

var crc8, crc16 = func() (a [256]byte, b [256]uint16) {
	for i := range 256 {
		x, y := byte(i), uint16(i)<<8
		for range 8 {
			if x&0x80 != 0 {
				x = x<<1 ^ 7
			} else {
				x <<= 1
			}
			if y&0x8000 != 0 {
				y = y<<1 ^ 0x8005
			} else {
				y <<= 1
			}
		}
		a[i], b[i] = x, y
	}
	return
}()

const flacBlock = 4096

// writeFLAC writes all of a. tags are "NAME=value"; pic is a cover (JPEG or PNG). each is told how many
// moments are done, and can stop it.
func writeFLAC(w io.WriteSeeker, a audio, tags []string, pic []byte, each func(int64) error) error {
	rate, ch, bps := a.format()
	info := func(least, most uint32, total uint64, sum []byte) []byte {
		b := bitWriter{}
		b.put(flacBlock, 16)
		b.put(flacBlock, 16)
		b.put(uint64(least), 24)
		b.put(uint64(most), 24)
		b.put(uint64(rate), 20)
		b.put(uint64(ch-1), 3)
		b.put(uint64(bps-1), 5)
		b.put(total, 36)
		return append(b.b, sum...)
	}
	head := []byte("fLaC")
	block := func(kind byte, b []byte, last bool) {
		if last {
			kind |= 0x80
		}
		head = append(head, kind, byte(len(b)>>16), byte(len(b)>>8), byte(len(b)))
		head = append(head, b...)
	}
	if len(pic) > 16<<20-100 {
		pic = nil // more than a FLAC file can hold
	}
	block(0, info(0, 0, 0, make([]byte, 16)), false)
	le, be := binary.LittleEndian, binary.BigEndian
	const points = 300 // places to jump to; filled in at the end, when the length is known
	table := make([]byte, points*18)
	empty := func(from int) {
		for i := from; i < points; i++ {
			copy(table[i*18:], "\xFF\xFF\xFF\xFF\xFF\xFF\xFF\xFF\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00")
		}
	}
	empty(0)
	tableAt := int64(len(head) + 4)
	block(3, table, false)
	vc := le.AppendUint32(nil, uint32(len("Europa")))
	vc = append(vc, "Europa"...)
	vc = le.AppendUint32(vc, uint32(len(tags)))
	for _, t := range tags {
		vc = append(le.AppendUint32(vc, uint32(len(t))), t...)
	}
	block(4, vc, pic == nil)
	if pic != nil {
		kind := pictureKind(pic)
		p := be.AppendUint32(nil, 3)
		p = append(be.AppendUint32(p, uint32(len(kind))), kind...)
		p = append(p, make([]byte, 20)...) // no description, and the size left for the reader to find
		p = append(be.AppendUint32(p, uint32(len(pic))), pic...)
		block(6, p, true)
	}
	if _, err := w.Write(head); err != nil {
		return err
	}

	sum := md5.New()
	width := (bps + 7) / 8
	in := make([]int32, flacBlock*ch)
	var raw []byte
	var total uint64
	least, most := uint32(math.MaxUint32), uint32(0)
	type frame struct {
		sample, at uint64
		n          uint16
	}
	var frames []frame
	var at uint64
	for number, end := uint64(0), false; !end; number++ {
		n := 0
		for n < len(in) {
			k, err := a.read(in[n:])
			n += k
			if err == io.EOF {
				end = true
				break
			}
			if err != nil {
				return err
			}
		}
		if n == 0 {
			break
		}
		raw = raw[:0]
		for _, v := range in[:n] {
			for k := range width {
				raw = append(raw, byte(v>>(8*k)))
			}
		}
		sum.Write(raw)
		c := make([][]int32, ch)
		for k := range c {
			c[k] = make([]int32, n/ch)
			for i := range c[k] {
				c[k][i] = in[i*ch+k]
			}
		}
		f := flacFrame(c, bps, rate, number)
		if _, err := w.Write(f); err != nil {
			return err
		}
		frames = append(frames, frame{total, at, uint16(n / ch)})
		at += uint64(len(f))
		least, most = min(least, uint32(len(f))), max(most, uint32(len(f)))
		total += uint64(n / ch)
		if each != nil {
			if err := each(int64(total)); err != nil {
				return err
			}
		}
	}
	if total == 0 {
		return io.ErrUnexpectedEOF
	}
	if _, err := w.Seek(8, io.SeekStart); err != nil {
		return err
	}
	if _, err := w.Write(info(least, most, total, sum.Sum(nil))); err != nil {
		return err
	}
	k := min(points, len(frames))
	for i := range k {
		f := frames[i*len(frames)/k]
		be.PutUint64(table[i*18:], f.sample)
		be.PutUint64(table[i*18+8:], f.at)
		be.PutUint16(table[i*18+16:], f.n)
	}
	if _, err := w.Seek(tableAt, io.SeekStart); err != nil {
		return err
	}
	if _, err := w.Write(table); err != nil {
		return err
	}
	_, err := w.Seek(0, io.SeekEnd)
	return err
}

func pictureKind(b []byte) string {
	if len(b) > 4 && string(b[1:4]) == "PNG" {
		return "image/png"
	}
	return "image/jpeg"
}

func flacFrame(c [][]int32, bps, rate int, number uint64) []byte {
	n := len(c[0])
	mode := uint64(len(c) - 1)
	subs := make([]*bitWriter, len(c))
	if len(c) == 2 { // two channels are often alike: their middle and difference may be smaller
		mid, side := make([]int32, n), make([]int32, n)
		for i := range mid {
			mid[i], side[i] = (c[0][i]+c[1][i])>>1, c[0][i]-c[1][i]
		}
		var l, r, m, s *bitWriter
		var wg sync.WaitGroup // side by side, since a song that's converted is waited for
		wg.Go(func() { l = subframe(c[0], bps) })
		wg.Go(func() { r = subframe(c[1], bps) })
		wg.Go(func() { m = subframe(mid, bps) })
		s = subframe(side, bps+1)
		wg.Wait()
		size := func(w *bitWriter) int { return len(w.b)*8 + int(w.n) }
		best := size(l) + size(r)
		subs[0], subs[1] = l, r
		for _, o := range []struct {
			mode uint64
			a, b *bitWriter
		}{{8, l, s}, {9, s, r}, {10, m, s}} {
			if k := size(o.a) + size(o.b); k < best {
				best, mode, subs[0], subs[1] = k, o.mode, o.a, o.b
			}
		}
	} else {
		for k := range c {
			subs[k] = subframe(c[k], bps)
		}
	}
	w := &bitWriter{}
	w.put(0xFFF8, 16)
	size := uint64(12) // 4096
	if n != flacBlock {
		size = 7 // written out below
	}
	// The rate and depth are in the file's start too, but browsers get stuck at the end when they're not here.
	code := uint64(slices.Index([]int{0, 88200, 176400, 192000, 8000, 16000, 22050, 24000, 32000, 44100, 48000, 96000}, rate))
	if code > 11 { // not found
		if code = 0; rate < 1<<16 {
			code = 13
		} else if rate%10 == 0 && rate/10 < 1<<16 {
			code = 14
		}
	}
	w.put(size<<4|code, 8)
	w.put(mode<<4|map[int]uint64{16: 4, 20: 5, 24: 6}[bps]<<1, 8)
	// the frame's number, written like a letter in UTF-8
	if number < 0x80 {
		w.put(number, 8)
	} else {
		k := (bits.Len64(number) - 2) / 5 // bytes that follow
		w.put(0xFF<<(7-uint(k))&0xFF|number>>(6*uint(k)), 8)
		for k--; k >= 0; k-- {
			w.put(0x80|number>>(6*uint(k))&0x3F, 8)
		}
	}
	if size == 7 {
		w.put(uint64(n-1), 16)
	}
	if code == 13 {
		w.put(uint64(rate), 16)
	} else if code == 14 {
		w.put(uint64(rate/10), 16)
	}
	var x byte
	for _, b := range w.b {
		x = crc8[x^b]
	}
	w.put(uint64(x), 8)
	for _, s := range subs {
		for _, b := range s.b {
			w.put(uint64(b), 8)
		}
		if s.n > 0 {
			w.put(s.acc&(1<<s.n-1), s.n)
		}
	}
	w.align()
	var y uint16
	for _, b := range w.b {
		y = y<<8 ^ crc16[byte(y>>8)^b]
	}
	w.put(uint64(y), 16)
	return w.b
}

// subframe writes one channel in the smallest way it finds.
func subframe(s []int32, bps int) *bitWriter {
	w := &bitWriter{b: make([]byte, 0, len(s)*2)}
	if !slices.ContainsFunc(s, func(v int32) bool { return v != s[0] }) {
		w.put(0, 8)
		w.put(uint64(uint32(s[0]))&(1<<bps-1), uint(bps))
		return w
	}
	type plan struct {
		order  int
		coef   []int64
		shift  uint
		res    []int32
		params []uint
		part   uint
		size   int
	}
	best := plan{order: -1, size: 8 + len(s)*bps}
	try := func(p plan, extra int) {
		if p.res == nil {
			return
		}
		p.part, p.params, p.size = rice(p.res, p.order, len(s))
		if p.size += 8 + p.order*bps + extra; p.size < best.size {
			best = p
		}
	}
	for o, c := range [][]int64{{}, {1}, {2, -1}, {3, -3, 1}, {4, -6, 4, -1}} {
		if o < len(s) {
			try(plan{order: o, res: residual(s, c, 0)}, 0)
		}
	}
	if len(s) > 64 {
		for _, l := range predictors(s) {
			o := len(l)
			q, shift, ok := quantize(l)
			if ok {
				try(plan{order: o, coef: q, shift: shift, res: residual(s, q, shift)}, 9+o*14)
			}
		}
	}
	sample := func(v int32) { w.put(uint64(uint32(v))&(1<<bps-1), uint(bps)) }
	if best.order < 0 {
		w.put(1<<1, 8)
		for _, v := range s {
			sample(v)
		}
		return w
	}
	if best.coef == nil {
		w.put(uint64(8+best.order)<<1, 8)
	} else {
		w.put(uint64(32+best.order-1)<<1, 8)
	}
	for _, v := range s[:best.order] {
		sample(v)
	}
	if best.coef != nil {
		w.put(14-1, 4)
		w.put(uint64(best.shift), 5)
		for _, c := range best.coef {
			w.put(uint64(c)&(1<<14-1), 14)
		}
	}
	w.put(1, 2) // Rice codes with 5-bit parameters
	w.put(uint64(best.part), 4)
	i, each := 0, len(s)>>best.part
	for p, k := range best.params {
		w.put(uint64(k), 5)
		end := (p+1)*each - best.order
		for ; i < end; i++ {
			v := best.res[i]
			u := uint32(v<<1) ^ uint32(v>>31)
			w.zeros(u >> k)
			w.put(1<<k|uint64(u)&(1<<k-1), k+1)
		}
	}
	return w
}

func residual(s []int32, c []int64, shift uint) []int32 {
	o := len(c)
	out := make([]int32, len(s)-o)
	for i := range out {
		var p int64
		for k, q := range c {
			p += q * int64(s[i+o-1-k])
		}
		d := int64(s[i+o]) - p>>shift
		if d > 1<<30-1 || d < -1<<30 {
			return nil
		}
		out[i] = int32(d)
	}
	return out
}

// rice finds how to split the block, and the best parameter for each part.
func rice(res []int32, order, n int) (part uint, params []uint, size int) {
	const deepest = 6
	top := uint(0)
	for top < deepest && n%(2<<top) == 0 && n>>(top+1) > order {
		top++
	}
	sums := make([]uint64, 1<<top)
	each := n >> top
	for i, v := range res {
		sums[(i+order)/each] += uint64(uint32(v<<1) ^ uint32(v>>31))
	}
	size = math.MaxInt
	for p := int(top); p >= 0; p-- {
		total, ks := 6, make([]uint, len(sums))
		for i, s := range sums {
			m := uint64(n >> p)
			if i == 0 {
				m -= uint64(order)
			}
			best := uint64(math.MaxUint64)
			k0 := 0
			if s > m && m > 0 {
				k0 = bits.Len64(s/m) - 1
			}
			for k := max(0, k0-1); k <= min(30, k0+1); k++ {
				if c := m*uint64(k+1) + s>>uint(k); c < best { // a close guess at the real size
					best, ks[i] = c, uint(k)
				}
			}
			total += int(best) + 5
		}
		if total < size {
			size, part, params = total, uint(p), ks
		}
		half := make([]uint64, len(sums)/2)
		for i := range half {
			half[i] = sums[2*i] + sums[2*i+1]
		}
		sums = half
	}
	return
}

// predictors works out how each moment follows from the ones before it, for a few lengths of memory.
func predictors(s []int32) [][]float64 {
	const most = 12
	n := len(s)
	x := make([]float64, n)
	for i, v := range s { // fade in and out (a Tukey window)
		w, e := 1., float64(n)/4
		if d := float64(min(i, n-1-i)); d < e {
			w = .5 - .5*math.Cos(math.Pi*d/e)
		}
		x[i] = float64(v) * w
	}
	var r [most + 1]float64
	for l := range r {
		for i := l; i < n; i++ {
			r[l] += x[i] * x[i-l]
		}
	}
	if r[0] == 0 {
		return nil
	}
	var out [][]float64
	a, e := []float64{}, r[0]*(1+1e-9)
	for i := 1; i <= most; i++ { // Levinson and Durbin's way
		k := r[i]
		for j, c := range a {
			k -= c * r[i-1-j]
		}
		k /= e
		b := make([]float64, i)
		for j := range a {
			b[j] = a[j] - k*a[i-2-j]
		}
		b[i-1] = k
		a = b
		if e *= 1 - k*k; e <= 0 {
			break
		}
		if i == 4 || i == 8 || i == 10 || i == 12 {
			out = append(out, a)
		}
	}
	return out
}

func quantize(c []float64) (q []int64, shift uint, ok bool) {
	top := 0.
	for _, v := range c {
		top = max(top, math.Abs(v))
	}
	if top == 0 || math.IsNaN(top) || math.IsInf(top, 0) {
		return
	}
	_, e := math.Frexp(top)
	sh := 13 - e
	if sh < 0 {
		return
	}
	sh = min(sh, 15)
	left := 0.
	for _, v := range c {
		left += v * float64(int(1)<<sh)
		r := max(-8192, min(8191, math.Round(left)))
		left -= r
		q = append(q, int64(r))
	}
	return q, uint(sh), true
}
