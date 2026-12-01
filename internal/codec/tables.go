package codec

import (
	_ "embed"
	"encoding/binary"
	"errors"
	"sort"
	"sync"
)

var errBadTables = errors.New("tables: malformed model")

var magic = [4]byte{'M', 'Z', 'T', '1'}

type groupData struct {
	Contexts int
	Symbols  int
	Freq     []uint16
}

type data struct {
	Prefixes [][]uint8
	Suffixes [][]uint8
	Patterns [][]uint8
	Roots3   [][3]uint8
	Roots4   [][4]uint8
	BPE      [][]uint8
	Bigrams  [][2][]uint8
	Punct    []rune
	Clusters [][]uint8
	Groups   map[string]groupData
}

//go:embed tables.bin
var embedded []byte

var (
	embeddedTablesOnce sync.Once
	embeddedTables     *data
	embeddedTablesErr  error
)

func defaultTables() (*data, error) {
	embeddedTablesOnce.Do(func() { embeddedTables, embeddedTablesErr = parse(embedded) })
	return embeddedTables, embeddedTablesErr
}

func TablesSize() int { return len(embedded) }

func (d *data) MarshalBinary() ([]byte, error) {
	var w writer
	w.buf = append(w.buf, magic[:]...)
	names := make([]string, 0, len(d.Groups))
	for name := range d.Groups {
		names = append(names, name)
	}
	sort.Strings(names)
	w.uvarint(uint64(9 + len(names)))
	w.section("prefix", func(w *writer) { w.strings(d.Prefixes) })
	w.section("suffix", func(w *writer) { w.strings(d.Suffixes) })
	w.section("pattern", func(w *writer) { w.strings(d.Patterns) })
	w.section("root3", func(w *writer) {
		w.uvarint(uint64(len(d.Roots3)))
		for _, r := range d.Roots3 {
			w.buf = append(w.buf, r[:]...)
		}
	})
	w.section("root4", func(w *writer) {
		w.uvarint(uint64(len(d.Roots4)))
		for _, r := range d.Roots4 {
			w.buf = append(w.buf, r[:]...)
		}
	})
	w.section("bpe", func(w *writer) { w.strings(d.BPE) })
	w.section("bigram", func(w *writer) {
		w.uvarint(uint64(len(d.Bigrams)))
		for _, b := range d.Bigrams {
			w.bytes(b[0])
			w.bytes(b[1])
		}
	})
	w.section("punct", func(w *writer) {
		w.uvarint(uint64(len(d.Punct)))
		for _, r := range d.Punct {
			w.uvarint(uint64(r))
		}
	})
	w.section("cluster", func(w *writer) { w.strings(d.Clusters) })
	for _, name := range names {
		g := d.Groups[name]
		if g.Contexts*g.Symbols != len(g.Freq) {
			return nil, errBadTables
		}
		w.section("freq:"+name, func(w *writer) {
			w.uvarint(uint64(g.Contexts))
			w.uvarint(uint64(g.Symbols))
			for _, f := range g.Freq {
				w.uvarint(uint64(f))
			}
		})
	}
	return w.buf, nil
}

func parse(b []byte) (*data, error) {
	if len(b) < len(magic) || [4]byte(b[:4]) != magic {
		return nil, errBadTables
	}
	r := reader{buf: b[4:]}
	d := &data{Groups: map[string]groupData{}}
	count := r.uvarint()
	for i := uint64(0); i < count && !r.bad; i++ {
		name := string(r.bytes())
		body := reader{buf: r.bytes()}
		switch name {
		case "prefix":
			d.Prefixes = body.strings()
		case "suffix":
			d.Suffixes = body.strings()
		case "pattern":
			d.Patterns = body.strings()
		case "root3":
			n := body.count(3)
			d.Roots3 = make([][3]uint8, n)
			for j := range d.Roots3 {
				copy(d.Roots3[j][:], body.take(3))
			}
		case "root4":
			n := body.count(4)
			d.Roots4 = make([][4]uint8, n)
			for j := range d.Roots4 {
				copy(d.Roots4[j][:], body.take(4))
			}
		case "bpe":
			d.BPE = body.strings()
		case "bigram":
			n := body.count(2)
			d.Bigrams = make([][2][]uint8, n)
			for j := range d.Bigrams {
				d.Bigrams[j] = [2][]uint8{body.bytes(), body.bytes()}
			}
		case "punct":
			n := body.count(1)
			d.Punct = make([]rune, n)
			for j := range d.Punct {
				v := body.uvarint()
				if v > 0x10FFFF {
					return nil, errBadTables
				}
				d.Punct[j] = rune(v)
			}
		case "cluster":
			d.Clusters = body.strings()
		default:
			if len(name) <= 5 || name[:5] != "freq:" {
				continue
			}
			g := groupData{Contexts: int(body.uvarint()), Symbols: int(body.uvarint())}
			n := g.Contexts * g.Symbols
			if g.Contexts <= 0 || g.Symbols <= 0 || n > len(body.buf) {
				return nil, errBadTables
			}
			g.Freq = make([]uint16, n)
			for j := range g.Freq {
				v := body.uvarint()
				if v > 1<<16-1 {
					return nil, errBadTables
				}
				g.Freq[j] = uint16(v)
			}
			d.Groups[name[5:]] = g
		}
		if body.bad || len(body.buf) != 0 {
			return nil, errBadTables
		}
	}
	if r.bad || len(r.buf) != 0 {
		return nil, errBadTables
	}
	return d, nil
}

type writer struct{ buf []byte }

func (w *writer) uvarint(v uint64) { w.buf = binary.AppendUvarint(w.buf, v) }

func (w *writer) bytes(b []byte) {
	w.uvarint(uint64(len(b)))
	w.buf = append(w.buf, b...)
}

func (w *writer) strings(list [][]uint8) {
	w.uvarint(uint64(len(list)))
	for _, s := range list {
		w.bytes(s)
	}
}

func (w *writer) section(name string, body func(*writer)) {
	var inner writer
	body(&inner)
	w.bytes([]byte(name))
	w.bytes(inner.buf)
}

type reader struct {
	buf []byte
	bad bool
}

func (r *reader) uvarint() uint64 {
	v, n := binary.Uvarint(r.buf)
	if n <= 0 {
		r.bad = true
		r.buf = nil
		return 0
	}
	r.buf = r.buf[n:]
	return v
}

func (r *reader) take(n int) []byte {
	if n > len(r.buf) {
		r.bad = true
		r.buf = nil
		return make([]byte, n)
	}
	b := r.buf[:n:n]
	r.buf = r.buf[n:]
	return b
}

func (r *reader) bytes() []byte { return r.take(int(r.count(1))) }

func (r *reader) count(minSize int) int {
	v := r.uvarint()
	if v > uint64(len(r.buf)/minSize) {
		r.bad = true
		r.buf = nil
		return 0
	}
	return int(v)
}

func (r *reader) strings() [][]uint8 {
	n := r.count(1)
	out := make([][]uint8, n)
	for i := range out {
		out[i] = r.bytes()
	}
	return out
}
