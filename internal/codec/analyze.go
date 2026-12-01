package codec

import (
	"unicode/utf8"
)

type analyzer struct{ e *encoder }

func newAnalyzer(m *model) *analyzer { return &analyzer{e: getEncoder(m)} }

func (a *analyzer) Count(src []byte, c *counts) int {
	if len(src) == 0 || !utf8.Valid(src) {
		return 0
	}
	e := a.e
	e.analyze(src)
	m := e.m
	for _, s := range e.syms {
		g, ctx := m.GroupOf(int(s >> 8))
		c[g][ctx*m.Shape(g).Symbols+int(s&0xFF)]++
	}
	return e.raw.Bits()
}

type usage struct {
	BPE, Roots3, Roots4, Bigrams, Clusters []float64
}

func newUsage(m *model) *usage {
	d := m.Data
	return &usage{
		BPE: make([]float64, len(d.BPE)), Roots3: make([]float64, len(d.Roots3)),
		Roots4: make([]float64, len(d.Roots4)), Bigrams: make([]float64, len(d.Bigrams)),
		Clusters: make([]float64, len(d.Clusters)),
	}
}

func (u *usage) Add(o *usage) {
	for i, v := range o.BPE {
		u.BPE[i] += v
	}
	for i, v := range o.Roots3 {
		u.Roots3[i] += v
	}
	for i, v := range o.Roots4 {
		u.Roots4[i] += v
	}
	for i, v := range o.Bigrams {
		u.Bigrams[i] += v
	}
	for i, v := range o.Clusters {
		u.Clusters[i] += v
	}
}

func (a *analyzer) CountUsage(src []byte, u *usage) {
	if len(src) == 0 || !utf8.Valid(src) {
		return
	}
	e := a.e
	_, tokens := e.analyze(src)
	m := e.m
	for i := range tokens {
		t := &tokens[i]
		switch t.Class {
		case classBPE:
			for _, id := range e.tok.Pieces[t.Off : t.Off+t.N] {
				u.BPE[id]++
			}
		case classMorph:
			an := unpackMorph(t.V)
			if m.Lex.Slots(an.Pattern) == 4 {
				u.Roots4[an.Root]++
			} else {
				u.Roots3[an.Root]++
			}
		case classBigram:
			u.Bigrams[t.V]++
		}
	}
	for _, c := range e.clusters {
		if id := m.ClusterIndex(e.marks[c.Off : c.Off+c.Len]); id > 0 {
			u.Clusters[id-1]++
		}
	}
}

func (a *analyzer) Compress(dst, src []byte) []byte {
	return appendCompressModel(dst, src, a.e.m)
}
