package codec

import (
	"math/bits"
	"unicode/utf8"
)

type token struct {
	Class uint8
	Gap   bool
	N     uint32
	Off   uint32
	V     uint64
	Start uint32
	End   uint32
	Cost  uint32
}

func packMorph(a analysis) uint64 {
	return uint64(a.Prefix) | uint64(a.Pattern)<<8 | uint64(a.Suffix)<<16 | uint64(a.Root)<<24
}

func unpackMorph(v uint64) analysis {
	return analysis{Prefix: uint8(v), Pattern: uint8(v >> 8), Suffix: uint8(v >> 16), Root: uint16(v >> 24)}
}

func matchToken(gap bool, offset, length uint32) token {
	return token{Class: classMatch, Gap: gap, V: uint64(offset)<<32 | uint64(length)}
}

func (t *token) Match() (offset, length uint32) { return uint32(t.V >> 32), uint32(t.V) }

type tokenizer struct {
	M       *model
	Tokens  []token
	Letters []uint8
	Pieces  []uint16

	units    []unit
	word     []uint8
	word2    []uint8
	key      []byte
	gen      []uint8
	analyses []analysis
	matches  []pieceMatch
	dpCost   []uint32
	dpBack   []uint32
	pieceBuf []uint16
	choice   [2]wordChoice
	cache    *[cacheSize]profile
	scratch  profile
}

type wordChoice struct {
	class  uint8
	cost   uint32
	morph  analysis
	pieces []uint16
}

func newTokenizer(m *model) *tokenizer { return &tokenizer{M: m} }

func (t *tokenizer) Run(base []byte) {
	t.Tokens, t.Letters, t.Pieces = t.Tokens[:0], t.Letters[:0], t.Pieces[:0]
	t.units = segment(t.units[:0], base)
	m := t.M
	prev := startPrev
	for i := 0; i < len(t.units); i++ {
		u := t.units[i]
		tok := token{Gap: u.Gap, Start: u.Start, End: u.End}
		switch u.Kind {
		case unitWord:
			t.word = appendWordLetters(t.word[:0], base[u.Start:u.End])
			c := &t.choice[0]
			t.bestWord(c, prev, u.Gap, t.word)
			if i+1 < len(t.units) && t.units[i+1].Kind == unitWord && t.units[i+1].Gap {
				next := t.units[i+1]
				t.word2 = appendWordLetters(t.word2[:0], base[next.Start:next.End])
				t.key = append(append(append(t.key[:0], t.word...), 0), t.word2...)
				if id, ok := m.BigramIndex(t.key); ok {
					cost := m.ClassCost(prev, classBigram, u.Gap) + m.BigramCost(id)
					c2 := &t.choice[1]
					t.bestWord(c2, m.Next(prev, int(c.class), 0, int(c.morph.Prefix)), true, t.word2)
					if cost < c.cost+c2.cost {
						tok.Class, tok.V, tok.End, tok.Cost = classBigram, uint64(id), next.End, cost
						t.Tokens = append(t.Tokens, tok)
						prev = m.Next(prev, classBigram, 0, 0)
						i++
						continue
					}
				}
			}
			t.commitWord(&tok, c)
		case unitLatin:
			tok.Class = classLatin
			tok.Off, tok.N = uint32(len(t.Letters)), u.End-u.Start
			cost := m.ClassCost(prev, classLatin, u.Gap)
			p := uint8(0)
			for _, c := range base[u.Start:u.End] {
				l := latinIndex(c)
				t.Letters = append(t.Letters, l)
				cost += m.LatinCost(p, l)
				p = l
			}
			tok.Cost = cost + m.LatinCost(p, 0)
		case unitDigits:
			value, count := digitValue(base[u.Start:u.End])
			tok.Class = classNumASCII + u.Sys
			tok.V, tok.N = value, uint32(count)
			tok.Cost = m.ClassCost(prev, int(tok.Class), u.Gap) +
				m.Tab(gDigits, int(u.Sys)).Cost(count-1) + uint32(digitBits[count])*256
		default:
			r, _ := utf8.DecodeRune(base[u.Start:u.End])
			if s, ok := m.PunctIndex(r); ok {
				tok.Class, tok.V = classPunct, uint64(s)
				tok.Cost = m.ClassCost(prev, classPunct, u.Gap) + m.Tab(gPunct, int(prev.ClassCtx)).Cost(int(s))
			} else {
				n := bits.Len32(uint32(r) + 1)
				tok.Class, tok.V = classRaw, uint64(r)
				tok.Cost = m.ClassCost(prev, classRaw, u.Gap) + m.Tab(gRaw, 0).Cost(n-1) + uint32(n-1)*256
			}
		}
		t.Tokens = append(t.Tokens, tok)
		prev = m.Next(prev, int(tok.Class), int(tok.V), int(unpackMorph(tok.V).Prefix))
	}
}

func (t *tokenizer) commitWord(tok *token, c *wordChoice) {
	tok.Class, tok.Cost = c.class, c.cost
	switch c.class {
	case classMorph:
		tok.V = packMorph(c.morph)
	case classBPE:
		tok.Off, tok.N = uint32(len(t.Pieces)), uint32(len(c.pieces))
		t.Pieces = append(t.Pieces, c.pieces...)
	default:
		tok.Off, tok.N = uint32(len(t.Letters)), uint32(len(t.word))
		t.Letters = append(t.Letters, t.word...)
	}
}

func (t *tokenizer) bestWord(c *wordChoice, prev prevContext, gap bool, word []uint8) {
	m := t.M
	p := t.profile(word)
	c.class, c.cost = classChars, m.ClassCost(prev, classChars, gap)+p.charsCost
	if p.nPieces > 0 {
		if cost := m.ClassCost(prev, classBPE, gap) + p.bpeCost; cost < c.cost {
			c.class, c.cost = classBPE, cost
			c.pieces = append(c.pieces[:0], p.pieces[:p.nPieces]...)
		}
	}
	if p.nAnalyses == 0 {
		return
	}
	classCost := m.ClassCost(prev, classMorph, gap)
	for _, a := range p.analyses[:p.nAnalyses] {
		if cost := classCost + m.MorphCost(prev, a); cost < c.cost {
			c.class, c.cost, c.morph = classMorph, cost, a
		}
	}
}

const (
	maxWord     = 32
	maxAnalyses = 8
	cacheSize   = 4096
)

type profile struct {
	n         uint8
	nPieces   uint8
	nAnalyses uint8
	key       [maxWord]uint8
	charsCost uint32
	bpeCost   uint32
	analyses  [maxAnalyses]analysis
	pieces    [maxWord]uint16
}

func (t *tokenizer) profile(word []uint8) *profile {
	if len(word) > maxWord {
		t.fillProfile(&t.scratch, word)
		return &t.scratch
	}
	if t.cache == nil {
		t.cache = new([cacheSize]profile)
	}
	h := uint32(2166136261)
	for _, l := range word {
		h = (h ^ uint32(l)) * 16777619
	}
	p := &t.cache[h%cacheSize]
	if p.n == 0 || string(p.key[:p.n]) != string(word) {
		t.fillProfile(p, word)
	}
	return p
}

var neutral = prevContext{ClassCtx: ctxBPE, Prefix: -1}

func (t *tokenizer) fillProfile(p *profile, word []uint8) {
	m := t.M
	*p = profile{}
	prev := uint8(0)
	for _, l := range word {
		p.charsCost += m.LetterCost(prev, l)
		prev = l
	}
	p.charsCost += m.LetterCost(prev, 0)
	if len(word) > maxWord {
		return
	}
	if cost, ok := t.segment(word); ok {
		t.pieceBuf = t.backtrack(t.pieceBuf[:0], len(word))
		p.bpeCost = cost
		p.nPieces = uint8(copy(p.pieces[:], t.pieceBuf))
	}
	var costs [maxAnalyses]uint32
	t.analyses = m.Lex.Analyze(t.analyses[:0], word)
	for _, a := range t.analyses {
		t.gen = m.Lex.Generate(t.gen[:0], a)
		if string(t.gen) != string(word) {
			continue
		}
		cost := m.MorphCost(neutral, a)
		i := int(p.nAnalyses)
		if i == maxAnalyses {
			if cost >= costs[i-1] {
				continue
			}
			i--
		} else {
			p.nAnalyses++
		}
		for ; i > 0 && costs[i-1] > cost; i-- {
			costs[i], p.analyses[i] = costs[i-1], p.analyses[i-1]
		}
		costs[i], p.analyses[i] = cost, a
	}
	p.n = uint8(copy(p.key[:], word))
}

func (t *tokenizer) segment(word []uint8) (uint32, bool) {
	const inf = ^uint32(0)
	n := len(word)
	if cap(t.dpCost) < n+1 {
		t.dpCost = make([]uint32, n+1)
		t.dpBack = make([]uint32, n+1)
	}
	cost, back := t.dpCost[:n+1], t.dpBack[:n+1]
	for i := range cost {
		cost[i] = inf
	}
	cost[0] = 0
	m := t.M
	for j := 0; j < n; j++ {
		if cost[j] == inf {
			continue
		}
		ctx := m.PieceCtx(-1)
		if j > 0 {
			ctx = m.PieceCtx(int(back[j] & 0xFFFF))
		}
		t.matches = m.PieceMatches(word[j:], t.matches[:0])
		for _, pm := range t.matches {
			k := j + int(pm.Len)
			if c := cost[j] + m.PieceCost(pm.ID, ctx, k == n); c < cost[k] {
				cost[k], back[k] = c, uint32(j)<<16|uint32(pm.ID)
			}
		}
	}
	return cost[n], cost[n] != inf
}

func (t *tokenizer) backtrack(dst []uint16, n int) []uint16 {
	start := len(dst)
	for k := n; k > 0; k = int(t.dpBack[k] >> 16) {
		dst = append(dst, uint16(t.dpBack[k]))
	}
	for i, j := start, len(dst)-1; i < j; i, j = i+1, j-1 {
		dst[i], dst[j] = dst[j], dst[i]
	}
	return dst
}

func appendWordLetters(dst []uint8, s []byte) []uint8 {
	for i := 0; i+1 < len(s); i += 2 {
		dst = append(dst, letterIndex(rune(s[i]&0x1F)<<6|rune(s[i+1]&0x3F)))
	}
	return dst
}
