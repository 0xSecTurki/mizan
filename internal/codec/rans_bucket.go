package codec

import "math/bits"

type binarizer struct {
	Direct uint8
	Sub    uint8
}

func (b binarizer) Symbols(limit uint64) int {
	d := uint(b.Direct)
	if limit <= 1<<d {
		return int(limit)
	}
	k := uint(bits.Len64(limit - 1))
	return 1<<d + int(k-d)<<b.Sub
}

func (b binarizer) Split(v uint32) (sym int, extra uint32, n uint) {
	d, sub := uint(b.Direct), uint(b.Sub)
	if v < 1<<d {
		return int(v), 0, 0
	}
	k := uint(bits.Len32(v)) - 1
	n = k - sub
	m := v >> n & (1<<sub - 1)
	return 1<<d + int(k-d)<<sub + int(m), v & (1<<n - 1), n
}

func (b binarizer) Base(sym int) (base uint32, n uint) {
	d, sub := uint(b.Direct), uint(b.Sub)
	if sym < 1<<d {
		return uint32(sym), 0
	}
	r := uint(sym - 1<<d)
	n = r>>sub + d - sub
	return (1<<sub | uint32(r&(1<<sub-1))) << n, n
}
