package codec

import (
	"errors"
	"math"
)

const (
	probBits   = 12
	probScale  = 1 << probBits
	maxSymbols = 256

	costScale = 256

	hintShift = 4
)

var errBadTable = errors.New("rans: invalid frequency table")

type table struct {
	cum  []uint16
	hint [probScale >> hintShift]uint8
}

func newTable(freq []uint16) (table, error) {
	var t table
	n := len(freq)
	if n == 0 || n > maxSymbols {
		return t, errBadTable
	}
	t.cum = make([]uint16, n+1)
	sum := 0
	for i, f := range freq {
		if f == 0 {
			return table{}, errBadTable
		}
		t.cum[i] = uint16(sum)
		sum += int(f)
	}
	if sum != probScale {
		return table{}, errBadTable
	}
	t.cum[n] = probScale
	s := 0
	for i := range t.hint {
		for int(t.cum[s+1]) <= i<<hintShift {
			s++
		}
		t.hint[i] = uint8(s)
	}
	return t, nil
}

func (t *table) Len() int          { return len(t.cum) - 1 }
func (t *table) Freq(s int) uint32 { return uint32(t.cum[s+1] - t.cum[s]) }
func (t *table) Cost(s int) uint32 { return costTable[t.Freq(s)] }
func (t *table) CostBits(s int) float64 {
	return probBits - math.Log2(float64(t.Freq(s)))
}

var costTable = func() (c [probScale + 1]uint32) {
	for f := 1; f <= probScale; f++ {
		c[f] = uint32(math.Round(costScale * (probBits - math.Log2(float64(f)))))
	}
	return c
}()

var uniform = func() (u [9]table) {
	for k := 1; k <= 8; k++ {
		freq := make([]uint16, 1<<k)
		for i := range freq {
			freq[i] = probScale >> k
		}
		u[k], _ = newTable(freq)
	}
	return u
}()

func uniformTable(k int) *table { return &uniform[k] }

func pack(tabs []table) {
	n := 0
	for i := range tabs {
		n += len(tabs[i].cum)
	}
	slab := make([]uint16, 0, n)
	for i := range tabs {
		start := len(slab)
		slab = append(slab, tabs[i].cum...)
		tabs[i].cum = slab[start:len(slab):len(slab)]
	}
}
