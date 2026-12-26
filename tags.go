package main

// Names of songs in the kinds of files that the tag reader doesn't know: WAV, AIFF, WMA, WavPack and
// Monkey's Audio.

import (
	"bytes"
	"encoding/binary"
	"io"
	"os"
	"strconv"
	"strings"
	"unicode/utf16"

	"github.com/dhowden/tag"
)

type named struct{ title, artist, album, albumArtist, genre, year, no, disc string }

// innerTag finds the ID3 block inside a WAV or AIFF file, as a file of its own; or the plain names WAV has.
func innerTag(f *os.File, size int64) (io.ReadSeeker, named) {
	h := make([]byte, 12)
	var n named
	if _, err := f.ReadAt(h, 0); err != nil {
		return nil, n
	}
	var order binary.ByteOrder = binary.LittleEndian
	if string(h[:4]) == "FORM" {
		order = binary.BigEndian
	} else if string(h[:4]) != "RIFF" {
		return nil, n
	}
	for at := int64(12); at+8 <= size; {
		if _, err := f.ReadAt(h[:8], at); err != nil {
			break
		}
		k := int64(order.Uint32(h[4:]))
		switch strings.ToLower(string(h[:4])) {
		case "id3 ":
			return io.NewSectionReader(f, at+8, k), n
		case "name", "auth": // AIFF's own
			b := make([]byte, min(k, 4096))
			f.ReadAt(b, at+8)
			if v := strings.TrimRight(string(b), "\x00 "); h[0] == 'N' {
				n.title = v
			} else {
				n.artist = v
			}
		case "list":
			b := make([]byte, min(k, 1<<20))
			f.ReadAt(b, at+8)
			if len(b) < 4 || string(b[:4]) != "INFO" {
				break
			}
			for b = b[4:]; len(b) >= 8; {
				id, l := string(b[:4]), int(binary.LittleEndian.Uint32(b[4:]))
				if l < 0 || 8+l > len(b) {
					break
				}
				v := strings.TrimRight(string(b[8:8+l]), "\x00 ")
				if p := map[string]*string{"INAM": &n.title, "IART": &n.artist, "IPRD": &n.album, "IGNR": &n.genre, "ICRD": &n.year, "ITRK": &n.no, "IPRT": &n.no}[id]; p != nil {
					*p = v
				}
				b = b[min(len(b), 8+l+l&1):]
			}
		}
		at += 8 + k + k&1
	}
	return nil, n
}

// wmaTag reads the names in a WMA file.
func wmaTag(f *os.File) (n named) {
	b := make([]byte, 30)
	le := binary.LittleEndian
	if _, err := f.ReadAt(b, 0); err != nil || !bytes.Equal(b[:4], []byte{0x30, 0x26, 0xB2, 0x75}) {
		return
	}
	b = make([]byte, min(le.Uint64(b[16:]), 16<<20))
	k, _ := f.ReadAt(b, 0)
	b = b[:k]
	text := func(x []byte) string {
		var u []uint16
		for i := 0; i+1 < len(x); i += 2 {
			u = append(u, le.Uint16(x[i:]))
		}
		return strings.TrimRight(string(utf16.Decode(u)), "\x00")
	}
	for at := 30; at+24 <= len(b); {
		size := le.Uint64(b[at+16:])
		if size < 24 || size > uint64(len(b)-at) {
			break
		}
		o := b[at+24 : at+int(size)]
		switch le.Uint32(b[at:]) {
		case 0x75B22633: // the plain names
			if len(o) >= 10 {
				l1, l2 := int(le.Uint16(o)), int(le.Uint16(o[2:]))
				if 10+l1+l2 <= len(o) {
					n.title, n.artist = text(o[10:10+l1]), text(o[10+l1:10+l1+l2])
				}
			}
		case 0xD2D0A440: // the rest
			if len(o) < 2 {
				break
			}
			count := int(le.Uint16(o))
			for o = o[2:]; count > 0 && len(o) >= 2; count-- {
				l := int(le.Uint16(o))
				if len(o) < 6+l {
					break
				}
				name, kind, vl := text(o[2:2+l]), le.Uint16(o[2+l:]), int(le.Uint16(o[4+l:]))
				if len(o) < 6+l+vl {
					break
				}
				v := o[6+l : 6+l+vl]
				o = o[6+l+vl:]
				s := ""
				if kind == 0 {
					s = text(v)
				} else if kind == 3 && len(v) == 4 {
					s = strconv.Itoa(int(le.Uint32(v)))
				}
				if p := map[string]*string{"WM/AlbumTitle": &n.album, "WM/AlbumArtist": &n.albumArtist, "WM/Genre": &n.genre, "WM/Year": &n.year, "WM/TrackNumber": &n.no, "WM/PartOfSet": &n.disc}[name]; p != nil && s != "" {
					*p = s
				}
			}
		}
		at += int(size)
	}
	return
}

// apeTag reads the names at the end of a WavPack, Monkey's Audio or Musepack file.
func apeTag(f *os.File, size int64) (n named) {
	h := make([]byte, 32)
	end := size
	for _, back := range []int64{0, 128} { // there may be an older kind of tag after it
		end = size - back
		if _, err := f.ReadAt(h, end-32); err == nil && string(h[:8]) == "APETAGEX" {
			break
		}
	}
	if string(h[:8]) != "APETAGEX" {
		return
	}
	k := int64(binary.LittleEndian.Uint32(h[12:]))
	if k < 32 || k > min(end, 32<<20) {
		return
	}
	b := make([]byte, k-32)
	f.ReadAt(b, end-k)
	for len(b) > 9 {
		l := int(binary.LittleEndian.Uint32(b))
		i := bytes.IndexByte(b[8:], 0)
		if i < 0 || l < 0 || 9+i+l > len(b) {
			break
		}
		if p := map[string]*string{"title": &n.title, "artist": &n.artist, "album": &n.album, "album artist": &n.albumArtist, "albumartist": &n.albumArtist, "genre": &n.genre, "year": &n.year, "date": &n.year, "track": &n.no, "disc": &n.disc}[strings.ToLower(string(b[8:8+i]))]; p != nil {
			*p = string(b[9+i : 9+i+l])
		}
		b = b[9+i+l:]
	}
	return
}

// readTag gives the reader's own answer, or else ours.
func readTag(f *os.File, size int64, ext string) (tag.Metadata, named) {
	var n named
	var from io.ReadSeeker = f
	switch ext {
	case ".wav", ".aif", ".aiff":
		if from, n = innerTag(f, size); from == nil {
			return nil, n
		}
	case ".wma":
		return nil, wmaTag(f)
	case ".wv", ".ape", ".mpc", ".tta":
		if n = apeTag(f, size); n != (named{}) {
			return nil, n
		}
	}
	from.Seek(0, io.SeekStart)
	m, err := tag.ReadFrom(from)
	if err != nil {
		return nil, n
	}
	return m, n
}
