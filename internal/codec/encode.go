package codec

import (
	"encoding/binary"
	"errors"
	"math/bits"
	"sync"
	"unicode/utf8"
)

var (
	ErrCorrupted          = errors.New("mizan: corrupted stream")
	ErrUnsupportedVersion = errors.New("mizan: unsupported format version")
)

const (
	version     = 2
	flagStream  = 0x80
	flagDiac    = 0x40
	flagBypass  = 0x20
	versionMask = 0x1F

	microLimit = 1024
)

type encoder struct {
	m        *model
	tok      *tokenizer
	lz       matcher
	base     []byte
	marks    []uint8
	clusters []cluster
	syms     []uint32
	raw      bitWriter
	tail     []byte
	rc       ransEncoder
}

var encPool sync.Pool

func getEncoder(m *model) *encoder {
	if e, ok := encPool.Get().(*encoder); ok && e.m == m {
		return e
	}
	return &encoder{m: m, tok: newTokenizer(m)}
}

func AppendCompress(dst, src []byte) []byte {
	m, err := defaultModel()
	if err != nil {
		return appendBypass(dst, src)
	}
	return appendCompressModel(dst, src, m)
}

func appendCompressModel(dst, src []byte, m *model) []byte {
	if len(src) == 0 || !utf8.Valid(src) {
		return appendBypass(dst, src)
	}
	e := getEncoder(m)
	start := len(dst)
	dst = e.encode(dst, src)
	encPool.Put(e)
	if len(dst)-start > len(src) {
		dst = appendBypass(dst[:start], src)
	}
	return dst
}

func appendBypass(dst, src []byte) []byte {
	dst = append(dst, version|flagBypass)
	return append(dst, src...)
}

func (e *encoder) analyze(src []byte) (hdr byte, tokens []token) {
	hdr = version
	stream := len(src) >= microLimit
	if stream {
		hdr |= flagStream
	}
	base := src
	e.marks, e.clusters = e.marks[:0], e.clusters[:0]
	if hasMarks(src) {
		e.base, e.marks, e.clusters = splitMarks(e.base[:0], e.marks, e.clusters, src)
		base = e.base
		hdr |= flagDiac
	}
	e.tok.Run(base)
	tokens = e.tok.Tokens
	if stream {
		e.lz.Parse(e.m, tokens, base)
		tokens = e.lz.Out
	}
	e.syms = e.syms[:0]
	e.raw.Reset(lanesFor(hdr))
	e.emitTokens(tokens)
	if hdr&flagDiac != 0 {
		e.emitMarks()
	}
	return hdr, tokens
}

func (e *encoder) encode(dst, src []byte) []byte {
	hdr, _ := e.analyze(src)
	dst = append(dst, hdr)
	if hdr&flagStream != 0 {
		dst = binary.AppendUvarint(dst, uint64(len(src)))
	}
	e.rc.Reset()
	tabs := e.m.Tabs
	for _, s := range e.syms {
		e.rc.Put(&tabs[s>>8], int(s&0xFF))
	}
	e.tail = e.raw.AppendTail(e.tail[:0])
	if n := e.raw.Bits() - e.raw.StashCap(); n > 0 {
		full, rest := n/8, n%8
		for _, b := range e.tail[:full] {
			e.rc.Put(uniformTable(8), int(b))
		}
		if rest > 0 {
			e.rc.Put(uniformTable(rest), int(e.tail[full]>>(8-rest)))
		}
	}
	return e.rc.Finish(dst, e.raw.Stash(), lanesFor(hdr))
}

func (e *encoder) put(g group, ctx, sym int) {
	e.syms = append(e.syms, uint32(e.m.TabIndex(g, ctx))<<8|uint32(sym))
}

func (e *encoder) putBucket(g group, ctx int, b binarizer, v uint32, mul, add int) {
	sym, extra, n := b.Split(v)
	e.put(g, ctx, sym*mul+add)
	e.raw.Write(extra, n)
}

func (e *encoder) emitToken(prev prevContext, t *token) prevContext {
	m := e.m
	e.put(gClass, prev.ClassIdx(), classSymbol(int(t.Class), t.Gap))
	switch t.Class {
	case classBigram:
		e.putBucket(gBigram, 0, bigramBin, uint32(t.V), 1, 0)
	case classMorph:
		a := unpackMorph(t.V)
		e.put(gPrefix, prev.PrefixCtx(), int(a.Prefix))
		e.put(gPattern, prev.PatternCtx(int(a.Prefix)), int(a.Pattern))
		e.putBucket(gRoot, int(a.Pattern), rootBin, uint32(a.Root), 1, 0)
		e.put(gSuffix, int(a.Pattern), int(a.Suffix))
		return m.Next(prev, classMorph, 0, int(a.Prefix))
	case classBPE:
		pieces := e.tok.Pieces[t.Off : t.Off+t.N]
		prevPiece := -1
		for i, id := range pieces {
			final := 0
			if i == len(pieces)-1 {
				final = 1
			}
			e.putBucket(gbpe, m.PieceCtx(prevPiece), bpeBin, uint32(id), 2, final)
			prevPiece = int(id)
		}
	case classChars, classLatin:
		g := gLetter
		if t.Class == classLatin {
			g = gLatin
		}
		p := 0
		for _, l := range e.tok.Letters[t.Off : t.Off+t.N] {
			e.put(g, p, int(l))
			p = int(l)
		}
		e.put(g, p, 0)
	case classNumASCII, classNumIndic, classNumPersian:
		e.put(gDigits, int(t.Class-classNumASCII), int(t.N-1))
		e.raw.Write64(t.V, uint(digitBits[t.N]))
	case classPunct:
		e.put(gPunct, int(prev.ClassCtx), int(t.V))
		return m.Next(prev, classPunct, int(t.V), 0)
	case classRaw:
		n := bits.Len32(uint32(t.V) + 1)
		e.put(gRaw, 0, n-1)
		e.raw.Write(uint32(t.V)+1, uint(n-1))
	case classMatch:
		off, length := t.Match()
		e.putBucket(gMatchLen, 0, matchLenBin, length-1, 1, 0)
		ctx := 0
		if length > 1 {
			ctx = 1
		}
		e.putBucket(gMatchOff, ctx, matchOffBin, off-1, 1, 0)
	}
	return m.Next(prev, int(t.Class), 0, 0)
}

func (e *encoder) emitTokens(tokens []token) {
	prev := startPrev
	for i := range tokens {
		prev = e.emitToken(prev, &tokens[i])
	}
	e.put(gClass, prev.ClassIdx(), classEOS)
}

func (e *encoder) emitMarks() {
	m := e.m
	prevGap := int64(-1)
	prevCluster := 0
	last := int64(-1)
	for _, c := range e.clusters {
		gap := int64(c.Pos) - last - 1
		sym, extra, n := diacGapBin.Split(uint32(gap))
		e.put(gDiacGap, diacGapCtx(prevGap), 1+sym)
		e.raw.Write(extra, n)
		marks := e.marks[c.Off : c.Off+c.Len]
		cs := int(m.ClusterIndex(marks))
		e.put(gDiacCluster, prevCluster, cs)
		if cs == 0 {
			for _, mk := range marks {
				e.put(gDiacMark, 0, int(mk))
			}
			e.put(gDiacMark, 0, markEnd)
		}
		prevGap, prevCluster, last = gap, cs, int64(c.Pos)
	}
	e.put(gDiacGap, diacGapCtx(prevGap), 0)
}

func lanesFor(hdr byte) int {
	if hdr&flagStream != 0 {
		return 2
	}
	return 1
}
