package codec

import (
	"math/bits"
)

const (
	classBigram = iota
	classMorph
	classBPE
	classChars
	classLatin
	classNumASCII
	classNumIndic
	classNumPersian
	classPunct
	classRaw
	classMatch
	numClasses

	classEOS = 0
)

const (
	maxBPE      = 2048
	maxBigrams  = 1024
	maxPunct    = 256
	maxClusters = 63
	maxMatchLen = 1 << 16
	maxMatchOff = 1 << 26
)

const (
	ctxStart = iota
	ctxBigram
	ctxMorph
	ctxBPE
	ctxChars
	ctxLatin
	ctxNum
	ctxRaw
	ctxMatch
	ctxNewline
	ctxStop
	ctxComma
	ctxOpen
	ctxClose
	ctxSpace
	ctxOtherPunct
	numClassCtx
)

type group int

const (
	gClass group = iota
	gPrefix
	gPattern
	gSuffix
	gRoot
	gbpe
	gBigram
	gLetter
	gLatin
	gDigits
	gPunct
	gRaw
	gMatchLen
	gMatchOff
	gDiacGap
	gDiacCluster
	gDiacMark
	numGroups
)

var groupNames = [numGroups]string{
	"class", "prefix", "pattern", "suffix", "root", "bpe", "bigram", "letter",
	"latin", "digits", "punct", "raw", "matchlen", "matchoff", "diacgap",
	"diaccluster", "diacmark",
}

var (
	rootBin     = binarizer{Direct: 4, Sub: 2}
	bpeBin      = binarizer{Direct: 4, Sub: 2}
	bigramBin   = binarizer{Direct: 4, Sub: 2}
	matchLenBin = binarizer{Direct: 4, Sub: 1}
	matchOffBin = binarizer{Direct: 4, Sub: 2}
	diacGapBin  = binarizer{Direct: 4, Sub: 1}
)

const coarse = 4

type shape struct{ Contexts, Symbols int }

func shapes(d *data) [numGroups]shape {
	np, ns, nm, nc := max(len(d.Prefixes), 1), max(len(d.Suffixes), 1), max(len(d.Patterns), 1), len(d.Clusters)
	return [numGroups]shape{
		gClass:       {numClassCtx * coarse, 1 + 2*numClasses},
		gPrefix:      {maxPrefixes + coarse, np},
		gPattern:     {np * coarse, nm},
		gSuffix:      {nm, ns},
		gRoot:        {nm, rootBin.Symbols(maxRoots)},
		gbpe:         {1 + bpeBin.Symbols(maxBPE), 2 * bpeBin.Symbols(maxBPE)},
		gBigram:      {1, bigramBin.Symbols(maxBigrams)},
		gLetter:      {1 + numLetters, 1 + numLetters},
		gLatin:       {1 + numLatin, 1 + numLatin},
		gDigits:      {numDigitSys, maxDigits},
		gPunct:       {numClassCtx, max(len(d.Punct), 1)},
		gRaw:         {1, 21},
		gMatchLen:    {1, matchLenBin.Symbols(maxMatchLen)},
		gMatchOff:    {2, matchOffBin.Symbols(maxMatchOff)},
		gDiacGap:     {4, 1 + diacGapBin.Symbols(1<<32)},
		gDiacCluster: {1 + nc, 1 + nc},
		gDiacMark:    {1, 1 + numMarks},
	}
}

type prevContext struct {
	ClassCtx uint8
	Coarse2  uint8
	Prefix   int8
}

var startPrev = prevContext{ClassCtx: ctxStart, Prefix: -1}

func (p prevContext) ClassIdx() int { return int(p.ClassCtx)*coarse + int(p.Coarse2) }

func (p prevContext) PatternCtx(prefix int) int {
	return prefix*coarse + int(coarseOf[p.ClassCtx])
}

var coarseOf = [numClassCtx]uint8{
	ctxStart: 0, ctxNewline: 0, ctxStop: 0,
	ctxBigram: 1, ctxMorph: 1, ctxBPE: 1, ctxChars: 1, ctxMatch: 1,
	ctxLatin: 2, ctxNum: 2, ctxRaw: 2,
	ctxComma: 3, ctxOpen: 3, ctxClose: 3, ctxSpace: 3, ctxOtherPunct: 3,
}

func (p prevContext) PrefixCtx() int {
	if p.Prefix >= 0 {
		return int(p.Prefix)
	}
	return maxPrefixes + int(coarseOf[p.ClassCtx])
}

var classCtxOf = [numClasses]uint8{
	classBigram: ctxBigram, classMorph: ctxMorph, classBPE: ctxBPE,
	classChars: ctxChars, classLatin: ctxLatin, classNumASCII: ctxNum,
	classNumIndic: ctxNum, classNumPersian: ctxNum, classRaw: ctxRaw,
	classMatch: ctxMatch,
}

func (m *model) Next(prev prevContext, class int, punctSym int, prefix int) prevContext {
	next := prevContext{ClassCtx: classCtxOf[class], Coarse2: coarseOf[prev.ClassCtx], Prefix: -1}
	switch class {
	case classPunct:
		next.ClassCtx = m.punctCtx[punctSym]
	case classMorph:
		next.Prefix = int8(prefix)
	}
	return next
}

func punctContext(r rune) uint8 {
	switch r {
	case '\n', '\r', 0x2028, 0x2029, 0x0085:
		return ctxNewline
	case '.', '!', '?', '؟', '…', '۔':
		return ctxStop
	case ',', '،', ';', '؛', ':':
		return ctxComma
	case '(', '[', '{', '«', '"', '\'', '“', '‘', '‹', '<':
		return ctxOpen
	case ')', ']', '}', '»', '”', '’', '›', '>':
		return ctxClose
	case ' ', '\t', 0x00A0, 0x3000:
		return ctxSpace
	}
	return ctxOtherPunct
}

func diacGapCtx(prevGap int64) int {
	switch {
	case prevGap < 0:
		return 0
	case prevGap == 0:
		return 1
	case prevGap == 1:
		return 2
	}
	return 3
}

var digitBits, pow10 = func() (b [maxDigits + 1]uint8, p [maxDigits + 1]uint64) {
	p[0] = 1
	for n := 1; n <= maxDigits; n++ {
		p[n] = p[n-1] * 10
		b[n] = uint8(bits.Len64(p[n] - 1))
	}
	return
}()
