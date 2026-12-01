package codec

import (
	"bytes"
)

const (
	maxHashBits = 16
	maxChain    = 24
)

type matcher struct {
	Out []token

	head  []int32
	chain []int32
	key   []uint64
	cum   []uint64
}

func (mt *matcher) Parse(m *model, tokens []token, text []byte) {
	n := len(tokens)
	mt.Out = mt.Out[:0]
	bits := uint(10)
	for bits < maxHashBits && 1<<bits < 2*n {
		bits++
	}
	if cap(mt.head) < 1<<bits {
		mt.head = make([]int32, 1<<maxHashBits)
	}
	head := mt.head[:1<<bits]
	for i := range head {
		head[i] = -1
	}
	mt.chain = grow(mt.chain, n)
	mt.key = growU64(mt.key, n)
	mt.cum = growU64(mt.cum, n+1)
	for i := range tokens {
		t := &tokens[i]
		mt.key[i] = hashSpan(text[t.Start:t.End])
		mt.cum[i+1] = mt.cum[i] + uint64(t.Cost)
	}

	lenTab := m.Tab(gMatchLen, 0)
	offTabs := [2]*table{m.Tab(gMatchOff, 0), m.Tab(gMatchOff, 1)}
	prev := startPrev
	insert := func(i int) {
		h := mt.key[i] >> (64 - bits)
		mt.chain[i] = head[h]
		head[h] = int32(i)
	}
	for i := 0; i < n; {
		t := &tokens[i]
		bestLen, bestOff := 0, 0
		var bestGain int64
		matchClass := int64(m.ClassCost(prev, classMatch, t.Gap))
		depth := 0
		for j := int(head[mt.key[i]>>(64-bits)]); j >= 0 && depth < maxChain; j = int(mt.chain[j]) {
			depth++
			off := i - j
			if off > maxMatchOff {
				break
			}
			length := mt.matchLen(tokens, text, j, i)
			if length == 0 {
				continue
			}
			ctx := 0
			if length > 1 {
				ctx = 1
			}
			cost := matchClass +
				int64(bucketCost(lenTab, matchLenBin, uint32(length-1), 1, 0)) +
				int64(bucketCost(offTabs[ctx], matchOffBin, uint32(off-1), 1, 0))
			if gain := int64(mt.cum[i+length]-mt.cum[i]) - cost; gain > bestGain {
				bestLen, bestOff, bestGain = length, off, gain
			}
		}
		if bestLen == 0 {
			mt.Out = append(mt.Out, *t)
			prev = m.Next(prev, int(t.Class), int(t.V), int(unpackMorph(t.V).Prefix))
			insert(i)
			i++
			continue
		}
		mt.Out = append(mt.Out, matchToken(t.Gap, uint32(bestOff), uint32(bestLen)))
		prev = m.Next(prev, classMatch, 0, 0)
		for k := 0; k < bestLen; k++ {
			insert(i + k)
		}
		i += bestLen
	}
}

func (mt *matcher) matchLen(tokens []token, text []byte, j, i int) int {
	n := len(tokens)
	limit := min(n-i, maxMatchLen)
	k := 0
	for ; k < limit; k++ {
		a, b := &tokens[j+k], &tokens[i+k]
		if mt.key[j+k] != mt.key[i+k] || (k > 0 && a.Gap != b.Gap) ||
			!bytes.Equal(text[a.Start:a.End], text[b.Start:b.End]) {
			break
		}
	}
	return k
}

func hashSpan(b []byte) uint64 {
	h := uint64(14695981039346656037)
	for _, c := range b {
		h ^= uint64(c)
		h *= 1099511628211
	}
	return h * 0x9E3779B97F4A7C15
}

func grow(s []int32, n int) []int32 {
	if cap(s) < n {
		return make([]int32, n)
	}
	return s[:n]
}

func growU64(s []uint64, n int) []uint64 {
	if cap(s) < n {
		return make([]uint64, n)
	}
	s = s[:n]
	if n > 0 {
		s[0] = 0
	}
	return s
}
