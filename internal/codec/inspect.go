package codec

import (
	"strconv"
	"strings"
	"unicode/utf8"
)

// Report describes how an input is coded token by token.
type Report struct {
	Mode           string
	Bypass         bool
	Diacritics     bool
	InputBytes     int
	OutputBytes    int
	Chars          int
	DiacriticBits  float64
	DiacriticMarks int
	Tokens         []TokenReport
}

// TokenReport describes one token. Start and End are byte offsets in the
// input, without the leading space. Morphological tokens fill Prefix,
// Pattern (in فعل notation), Root, Suffix and RootAt, the letter positions
// of the root in the word; subword tokens fill Pieces.
type TokenReport struct {
	Start   int
	End     int
	Text    string
	Kind    string
	Tier    int
	Bits    float64
	Detail  string
	Prefix  string
	Pattern string
	Root    string
	Suffix  string
	RootAt  []int
	Pieces  []string
}

func Inspect(src []byte) (Report, error) {
	m, err := defaultModel()
	if err != nil {
		return Report{}, err
	}
	return inspect(src, m), nil
}

func inspect(src []byte, m *model) Report {
	out := appendCompressModel(nil, src, m)
	r := Report{
		InputBytes:  len(src),
		OutputBytes: len(out),
		Chars:       utf8.RuneCount(src),
		Mode:        "micro",
	}
	if len(src) >= microLimit {
		r.Mode = "stream"
	}
	if out[0]&flagBypass != 0 {
		r.Bypass, r.Mode = true, "bypass"
		return r
	}
	e := getEncoder(m)
	defer encPool.Put(e)
	hdr, tokens := e.analyze(src)
	r.Diacritics = hdr&flagDiac != 0
	base := src
	if r.Diacritics {
		base = e.base
	}
	origin := baseOrigins(src, base, r.Diacritics)

	e.syms = e.syms[:0]
	e.raw.Reset(lanesFor(hdr))
	prev := startPrev
	orig := e.tok.Tokens
	next := 0
	for i := range tokens {
		t := &tokens[i]
		s0, b0 := len(e.syms), e.raw.Bits()
		prev = e.emitToken(prev, t)
		tr := TokenReport{Bits: e.symbolBits(s0) + float64(e.raw.Bits()-b0), Tier: -1}
		first, last := next, next
		if t.Class == classMatch {
			off, length := t.Match()
			last = next + int(length) - 1
			tr.Kind = "match"
			tr.Detail = "copy " + strconv.Itoa(int(length)) + " token(s) from " + strconv.Itoa(int(off)) + " back"
		} else {
			e.describe(&tr, t)
		}
		next = last + 1
		tr.Start, tr.End = origin[orig[first].Start], origin[orig[last].End]
		tr.Text = string(src[tr.Start:tr.End])
		r.Tokens = append(r.Tokens, tr)
	}
	if r.Diacritics {
		s0, b0 := len(e.syms), e.raw.Bits()
		e.emitMarks()
		r.DiacriticBits = e.symbolBits(s0) + float64(e.raw.Bits()-b0)
		r.DiacriticMarks = len(e.marks)
	}
	return r
}

func (e *encoder) symbolBits(from int) float64 {
	var bits float64
	for _, s := range e.syms[from:] {
		bits += e.m.Tabs[s>>8].CostBits(int(s & 0xFF))
	}
	return bits
}

func (e *encoder) describe(tr *TokenReport, t *token) {
	m := e.m
	switch t.Class {
	case classBigram:
		tr.Kind, tr.Tier = "bigram", 0
		tr.Detail = "phrase #" + strconv.Itoa(int(t.V))
	case classMorph:
		tr.Kind, tr.Tier = "morph", 1
		a := unpackMorph(t.V)
		var root []uint8
		if m.Lex.Slots(a.Pattern) == 4 {
			root = m.Lex.Roots4[a.Root][:]
		} else {
			root = m.Lex.Roots3[a.Root][:]
		}
		prefix := m.Lex.Prefixes[a.Prefix]
		tr.Prefix = letterString(prefix)
		tr.Suffix = letterString(m.Lex.Suffixes[a.Suffix])
		var pat strings.Builder
		for i, c := range m.Lex.Patterns[a.Pattern] {
			if c >= slotBase {
				pat.WriteRune(slotLetters[c-slotBase])
				tr.RootAt = append(tr.RootAt, len(prefix)+i)
			} else {
				pat.WriteRune(letterRune(c))
			}
		}
		tr.Pattern = pat.String()
		var rb strings.Builder
		for i, l := range root {
			if i > 0 {
				rb.WriteByte(' ')
			}
			rb.WriteRune(letterRune(l))
		}
		tr.Root = rb.String()
		tr.Detail = "prefix " + orNone(tr.Prefix) + ", pattern " + tr.Pattern + ", root " + tr.Root + ", suffix " + orNone(tr.Suffix)
	case classBPE:
		tr.Kind, tr.Tier = "bpe", 2
		for _, id := range e.tok.Pieces[t.Off : t.Off+t.N] {
			tr.Pieces = append(tr.Pieces, string(m.BPEUTF8(int(id))))
		}
		tr.Detail = strings.Join(tr.Pieces, " | ")
	case classChars:
		tr.Kind, tr.Tier = "letters", 3
		tr.Detail = strconv.Itoa(int(t.N)) + " letters"
	case classLatin:
		tr.Kind, tr.Tier = "latin", 3
		tr.Detail = strconv.Itoa(int(t.N)) + " ASCII letters"
	case classNumASCII, classNumIndic, classNumPersian:
		tr.Kind, tr.Tier = "number", 3
		tr.Detail = strconv.Itoa(int(t.N)) + " digits packed in " + strconv.Itoa(int(digitBits[t.N])) + " bits"
	case classPunct:
		tr.Kind, tr.Tier = "punct", 3
	case classRaw:
		tr.Kind, tr.Tier = "raw", 3
		tr.Detail = "escaped code point"
	}
}

var slotLetters = [4]rune{'ف', 'ع', 'ل', 'ل'}

func letterString(letters []uint8) string {
	var b strings.Builder
	for _, l := range letters {
		b.WriteRune(letterRune(l))
	}
	return b.String()
}

func orNone(s string) string {
	if s == "" {
		return "∅"
	}
	return s
}

func baseOrigins(src, base []byte, diac bool) []int {
	origin := make([]int, len(base)+1)
	if !diac {
		for i := range origin {
			origin[i] = i
		}
		return origin
	}
	bi := 0
	for si := 0; si < len(src); {
		r, size := utf8.DecodeRune(src[si:])
		if markIndex(r) != 0 {
			si += size
			if bi > 0 {
				origin[bi] = si
			}
			continue
		}
		for k := 0; k < size; k++ {
			origin[bi+k] = si + k
		}
		bi += size
		si += size
		origin[bi] = si
	}
	return origin
}
