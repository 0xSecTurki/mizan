package codec

import "encoding/binary"

const (
	stateLow  = 1 << 23
	stateHigh = stateLow << 8

	stashBits = 30
	stashMark = 1 << stashBits

	stateBytes = 4
	maxLanes   = 2
)

type ransEncoder struct {
	syms []uint32
	out  []byte
}

func (e *ransEncoder) Reset() { e.syms = e.syms[:0] }

func (e *ransEncoder) Put(t *table, s int) {
	lo := uint32(t.cum[s])
	e.syms = append(e.syms, lo<<16|uint32(t.cum[s+1])-lo)
}

func (e *ransEncoder) Finish(dst []byte, stash uint64, lanes int) []byte {
	var x [maxLanes]uint32
	for l := 0; l < lanes; l++ {
		x[l] = stashMark | uint32(stash>>(stashBits*uint(lanes-1-l)))&(stashMark-1)
	}
	out := e.out[:0]
	for i := len(e.syms) - 1; i >= 0; i-- {
		l := i & (lanes - 1)
		s := x[l]
		freq := e.syms[i] & 0xffff
		for limit := (stateLow >> probBits << 8) * freq; s >= limit; s >>= 8 {
			out = append(out, byte(s))
		}
		x[l] = (s/freq)<<probBits + s%freq + e.syms[i]>>16
	}
	e.out = out
	for l := 0; l < lanes; l++ {
		dst = binary.LittleEndian.AppendUint32(dst, x[l])
	}
	for i := len(out) - 1; i >= 0; i-- {
		dst = append(dst, out[i])
	}
	return dst
}

type ransDecoder struct {
	src  []byte
	pos  int
	x    [maxLanes]uint32
	lane int
	mask int
	bad  bool
}

func (d *ransDecoder) Init(src []byte, lanes int) bool {
	*d = ransDecoder{src: src, pos: lanes * stateBytes, mask: lanes - 1}
	if len(src) < d.pos {
		d.bad = true
		return false
	}
	for l := 0; l < lanes; l++ {
		d.x[l] = binary.LittleEndian.Uint32(src[l*stateBytes:])
		if d.x[l] < stateLow || d.x[l] >= stateHigh {
			d.bad = true
		}
	}
	return !d.bad
}

func (d *ransDecoder) Get(t *table) int {
	l := d.lane & (maxLanes - 1)
	x := d.x[l]
	y := x & (probScale - 1)
	s := int(t.hint[y>>hintShift])
	for uint32(t.cum[s+1]) <= y {
		s++
	}
	lo := uint32(t.cum[s])
	d.x[l] = d.renorm((uint32(t.cum[s+1])-lo)*(x>>probBits) + y - lo)
	d.lane = l ^ d.mask
	return s
}

func (d *ransDecoder) GetByte() byte {
	l := d.lane & (maxLanes - 1)
	x := d.x[l]
	d.x[l] = d.renorm(x>>probBits<<4 + x&15)
	d.lane = l ^ d.mask
	return byte(x >> 4)
}

func (d *ransDecoder) renorm(x uint32) uint32 {
	p := d.pos
	if p+2 > len(d.src) {
		return d.refillTail(x)
	}
	var n uint32
	if x < stateLow {
		n = 1
	}
	if x < stateLow>>8 {
		n = 2
	}
	d.pos = p + int(n)
	return x<<(8*n) | (uint32(d.src[p])<<8|uint32(d.src[p+1]))>>(16-8*n)
}

func (d *ransDecoder) refillTail(x uint32) uint32 {
	for x < stateLow {
		if d.pos >= len(d.src) {
			d.bad = true
			return stateLow
		}
		x = x<<8 | uint32(d.src[d.pos])
		d.pos++
	}
	return x
}

func (d *ransDecoder) Err() bool { return d.bad }
func (d *ransDecoder) Pos() int  { return d.pos }

func (d *ransDecoder) Stash() (uint64, bool) {
	var v uint64
	for l := 0; l <= d.mask; l++ {
		if d.x[l]>>stashBits != 1 {
			return 0, false
		}
		v = v<<stashBits | uint64(d.x[l]&(stashMark-1))
	}
	return v, !d.bad
}
