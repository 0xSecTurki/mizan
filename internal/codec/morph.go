package codec

import (
	"errors"
	"math/bits"
)

const (
	maxPrefixes = 16
	maxSuffixes = 32
	maxPatterns = 128
	maxRoots    = 8192
	maxStem     = 15

	slotBase = 0x40
)

var errBadLexicon = errors.New("morph: invalid lexicon")

var (
	taMarbuta  = letterIndex('ة')
	ta         = letterIndex('ت')
	alifMaqsur = letterIndex('ى')
	ya         = letterIndex('ي')
)

type analysis struct {
	Prefix  uint8
	Pattern uint8
	Suffix  uint8
	Root    uint16
}

type lexicon struct {
	Prefixes [][]uint8
	Suffixes [][]uint8
	Patterns [][]uint8
	Roots3   [][3]uint8
	Roots4   [][4]uint8

	slots    []uint8
	compat   [maxStem + 1][maxStem][numLetters + 1]patternSet
	byLen    [maxStem + 1]patternSet
	rootKeys []uint32
	rootVals []uint16
}

func newLexicon(prefixes, suffixes, patterns [][]uint8, roots3 [][3]uint8, roots4 [][4]uint8) (*lexicon, error) {
	if len(prefixes) == 0 || len(prefixes) > maxPrefixes || len(prefixes[0]) != 0 ||
		len(suffixes) == 0 || len(suffixes) > maxSuffixes || len(suffixes[0]) != 0 ||
		len(patterns) > maxPatterns || len(roots3)+len(roots4) > maxRoots {
		return nil, errBadLexicon
	}
	lx := &lexicon{
		Prefixes: prefixes, Suffixes: suffixes, Patterns: patterns,
		Roots3: roots3, Roots4: roots4,
		slots: make([]uint8, len(patterns)),
	}
	for _, s := range append(prefixes[:len(prefixes):len(prefixes)], suffixes...) {
		if !morphValidLetters(s) {
			return nil, errBadLexicon
		}
	}
	for i, t := range patterns {
		if len(t) == 0 || len(t) > maxStem {
			return nil, errBadLexicon
		}
		n := uint8(0)
		for p, b := range t {
			if b >= slotBase {
				if b-slotBase != n {
					return nil, errBadLexicon
				}
				n++
			} else if !morphValidLetters([]uint8{b}) {
				return nil, errBadLexicon
			}
			for l := 1; l <= numLetters; l++ {
				if b >= slotBase || int(b) == l {
					lx.compat[len(t)][p][l].add(i)
				}
			}
		}
		if n != 3 && n != 4 {
			return nil, errBadLexicon
		}
		lx.slots[i] = n
		lx.byLen[len(t)].add(i)
	}
	size := 64
	for size < 4*(len(roots3)+len(roots4)) {
		size *= 2
	}
	lx.rootKeys, lx.rootVals = make([]uint32, size), make([]uint16, size)
	for i, r := range roots3 {
		if !morphValidLetters(r[:]) {
			return nil, errBadLexicon
		}
		lx.insertRoot(rootKey(r[:]), uint16(i))
	}
	for i, r := range roots4 {
		if !morphValidLetters(r[:]) {
			return nil, errBadLexicon
		}
		lx.insertRoot(rootKey(r[:]), uint16(i))
	}
	return lx, nil
}

func morphValidLetters(s []uint8) bool {
	for _, l := range s {
		if l == 0 || int(l) > numLetters {
			return false
		}
	}
	return true
}

func (lx *lexicon) Slots(m uint8) int { return int(lx.slots[m]) }

func (lx *lexicon) RootCount(n int) int {
	if n == 4 {
		return len(lx.Roots4)
	}
	return len(lx.Roots3)
}

func (lx *lexicon) Valid(a analysis) bool {
	return int(a.Prefix) < len(lx.Prefixes) && int(a.Suffix) < len(lx.Suffixes) &&
		int(a.Pattern) < len(lx.Patterns) && int(a.Root) < lx.RootCount(lx.Slots(a.Pattern))
}

func (lx *lexicon) Generate(dst []uint8, a analysis) []uint8 {
	dst = append(dst, lx.Prefixes[a.Prefix]...)
	var root []uint8
	if lx.slots[a.Pattern] == 4 {
		root = lx.Roots4[a.Root][:]
	} else {
		root = lx.Roots3[a.Root][:]
	}
	for _, b := range lx.Patterns[a.Pattern] {
		if b >= slotBase {
			b = root[b-slotBase]
		}
		dst = append(dst, b)
	}
	if suffix := lx.Suffixes[a.Suffix]; len(suffix) > 0 {
		dst[len(dst)-1] = beforeSuffix(dst[len(dst)-1])
		dst = append(dst, suffix...)
	}
	return dst
}

func (lx *lexicon) AppendUTF8(dst []byte, a analysis) []byte {
	dst = appendLetters(dst, lx.Prefixes[a.Prefix])
	var root []uint8
	if lx.slots[a.Pattern] == 4 {
		root = lx.Roots4[a.Root][:]
	} else {
		root = lx.Roots3[a.Root][:]
	}
	t := lx.Patterns[a.Pattern]
	suffix := lx.Suffixes[a.Suffix]
	for i, b := range t {
		if b >= slotBase {
			b = root[b-slotBase]
		}
		if i == len(t)-1 && len(suffix) > 0 {
			b = beforeSuffix(b)
		}
		dst = appendLetter(dst, b)
	}
	return appendLetters(dst, suffix)
}

func beforeSuffix(l uint8) uint8 {
	switch l {
	case taMarbuta:
		return ta
	case alifMaqsur:
		return ya
	}
	return l
}

func (lx *lexicon) Analyze(dst []analysis, word []uint8) []analysis {
	if len(word) < 2 {
		return dst
	}
	var suffixes [maxSuffixes]uint8
	ns := 0
	for s, suffix := range lx.Suffixes {
		if len(suffix) < len(word) && hasSuffix(word, suffix) {
			suffixes[ns] = uint8(s)
			ns++
		}
	}
	var stem [maxStem]uint8
	for p, prefix := range lx.Prefixes {
		if !hasPrefix(word, prefix) {
			continue
		}
		rest := word[len(prefix):]
		for _, s := range suffixes[:ns] {
			n := len(rest) - len(lx.Suffixes[s])
			if n < 2 || n > maxStem {
				continue
			}
			copy(stem[:], rest[:n])
			a := analysis{Prefix: uint8(p), Suffix: s}
			last := stem[n-1]
			if s != 0 && (last == taMarbuta || last == alifMaqsur) {
				continue
			}
			dst = lx.matchStem(dst, a, stem[:n])
			if s != 0 && (last == ta || last == ya) {
				stem[n-1] = taMarbuta
				if last == ya {
					stem[n-1] = alifMaqsur
				}
				dst = lx.matchStem(dst, a, stem[:n])
			}
		}
	}
	return dst
}

func (lx *lexicon) matchStem(dst []analysis, a analysis, stem []uint8) []analysis {
	set := lx.byLen[len(stem)]
	for p, l := range stem {
		set.and(&lx.compat[len(stem)][p][l])
	}
	var root [4]uint8
	for w, word := range set {
		for ; word != 0; word &= word - 1 {
			m := w*64 + bits.TrailingZeros64(word)
			for i, b := range lx.Patterns[m] {
				if b >= slotBase {
					root[b-slotBase] = stem[i]
				}
			}
			if r, ok := lx.lookupRoot(rootKey(root[:lx.slots[m]])); ok {
				a.Pattern, a.Root = uint8(m), r
				dst = append(dst, a)
			}
		}
	}
	return dst
}

type patternSet [maxPatterns / 64]uint64

func (s *patternSet) add(i int)         { s[i/64] |= 1 << (i % 64) }
func (s *patternSet) and(o *patternSet) { s[0] &= o[0]; s[1] &= o[1] }

func rootKey(r []uint8) uint32 {
	k := uint32(len(r)) << 24
	for i, l := range r {
		k |= uint32(l) << (6 * uint(i))
	}
	return k
}

func (lx *lexicon) insertRoot(k uint32, v uint16) {
	mask := uint32(len(lx.rootKeys) - 1)
	i := k * 0x9E3779B1 >> 7 & mask
	for lx.rootKeys[i] != 0 && lx.rootKeys[i] != k {
		i = (i + 1) & mask
	}
	if lx.rootKeys[i] == 0 {
		lx.rootKeys[i], lx.rootVals[i] = k, v
	}
}

func (lx *lexicon) lookupRoot(k uint32) (uint16, bool) {
	mask := uint32(len(lx.rootKeys) - 1)
	for i := k * 0x9E3779B1 >> 7 & mask; ; i = (i + 1) & mask {
		switch lx.rootKeys[i] {
		case k:
			return lx.rootVals[i], true
		case 0:
			return 0, false
		}
	}
}

func hasPrefix(s, p []uint8) bool {
	return len(p) <= len(s) && string(s[:len(p)]) == string(p)
}

func hasSuffix(s, p []uint8) bool {
	return len(p) <= len(s) && string(s[len(s)-len(p):]) == string(p)
}
