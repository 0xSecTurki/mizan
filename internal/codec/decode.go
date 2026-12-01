package codec

import (
	"encoding/binary"
	"sync"
	"unicode/utf8"
)

type dtoken struct {
	V     uint64
	Off   uint32
	N     uint32
	Class uint8
	Gap   bool
}

type pendingCluster struct {
	gapSym  int
	cluster int
	off     uint32
	n       uint32
}

type decoder struct {
	m        *model
	rd       ransDecoder
	br       bitReader
	toks     []dtoken
	letters  []uint8
	pieces   []uint16
	pending  []pendingCluster
	marks    []uint8
	starts   []uint32
	ends     []uint32
	base     []byte
	clusters []cluster
	cmarks   []uint8
	tail     []byte
	rawBits  int
}

var decPool sync.Pool

func getDecoder(m *model) *decoder {
	if d, ok := decPool.Get().(*decoder); ok && d.m == m {
		return d
	}
	return &decoder{m: m}
}

func AppendDecompress(dst, src []byte) ([]byte, error) {
	if len(src) > 0 && src[0]&flagBypass != 0 {
		return decodeBypass(dst, src)
	}
	m, err := defaultModel()
	if err != nil {
		return dst, err
	}
	return appendDecompressModel(dst, src, m)
}

func appendDecompressModel(dst, src []byte, m *model) ([]byte, error) {
	if len(src) == 0 {
		return dst, ErrCorrupted
	}
	hdr := src[0]
	if hdr&versionMask != version {
		return dst, ErrUnsupportedVersion
	}
	if hdr&flagBypass != 0 {
		return decodeBypass(dst, src)
	}
	body := src[1:]
	limit := microLimit - 1
	exact := -1
	if hdr&flagStream != 0 {
		v, n := binary.Uvarint(body)
		if n <= 0 || v < microLimit || v > uint64(maxInt) {
			return dst, ErrCorrupted
		}
		limit, exact = int(v), int(v)
		body = body[n:]
	}
	d := getDecoder(m)
	out, ok := d.decode(dst, body, hdr, limit)
	decPool.Put(d)
	if !ok || (exact >= 0 && len(out)-len(dst) != exact) {
		return dst, ErrCorrupted
	}
	return out, nil
}

const maxInt = int(^uint(0) >> 1)

func decodeBypass(dst, src []byte) ([]byte, error) {
	if src[0] != version|flagBypass {
		if src[0]&versionMask != version {
			return dst, ErrUnsupportedVersion
		}
		return dst, ErrCorrupted
	}
	return append(dst, src[1:]...), nil
}

func (d *decoder) decode(dst, body []byte, hdr byte, limit int) ([]byte, bool) {
	lanes := lanesFor(hdr)
	if !d.rd.Init(body, lanes) || !d.phase1(hdr, limit) || !d.decodeTail(lanes) || d.rd.Pos() != len(body) {
		return dst, false
	}
	stash, ok := d.rd.Stash()
	if !ok {
		return dst, false
	}
	d.br.Init(stash, lanes*stashBits, d.tail)
	diac := hdr&flagDiac != 0
	var out []byte
	if diac {
		out, ok = d.phase2(d.base[:0], limit)
		d.base = out
	} else {
		out, ok = d.phase2(dst, limit)
	}
	if !ok {
		return dst, false
	}
	if diac {
		out, ok = d.mergeMarks(dst, out, limit)
		if !ok {
			return dst, false
		}
	}
	if !d.br.Finish() || len(out)-len(dst) > limit {
		return dst, false
	}
	return out, true
}

func (d *decoder) phase1(hdr byte, limit int) bool {
	m := d.m
	rd := &d.rd
	d.toks, d.letters, d.pieces = d.toks[:0], d.letters[:0], d.pieces[:0]
	d.pending, d.marks = d.pending[:0], d.marks[:0]
	raw := 0
	stream := hdr&flagStream != 0

	prev := startPrev
	for {
		if len(d.toks) > limit {
			return false
		}
		cs := rd.Get(m.Tab(gClass, prev.ClassIdx()))
		if cs == classEOS {
			break
		}
		class := (cs - 1) >> 1
		tok := dtoken{Class: uint8(class), Gap: (cs-1)&1 == 1}
		next := m.Next(prev, class, 0, 0)
		switch class {
		case classBigram:
			s := rd.Get(m.Tab(gBigram, 0))
			tok.V = uint64(s)
			raw += extraBits(bigramBin, s)
		case classMorph:
			p := rd.Get(m.Tab(gPrefix, prev.PrefixCtx()))
			pat := rd.Get(m.Tab(gPattern, prev.PatternCtx(p)))
			r := rd.Get(m.Tab(gRoot, pat))
			raw += extraBits(rootBin, r)
			s := rd.Get(m.Tab(gSuffix, pat))
			tok.V = uint64(p) | uint64(pat)<<8 | uint64(s)<<16 | uint64(r)<<24
			next = m.Next(prev, classMorph, 0, p)
		case classBPE:
			tok.Off = uint32(len(d.pieces))
			for ctx := 0; ; {
				s := rd.Get(m.Tab(gbpe, ctx))
				d.pieces = append(d.pieces, uint16(s))
				ctx = 1 + s>>1
				raw += extraBits(bpeBin, s>>1)
				if s&1 == 1 || rd.Err() {
					break
				}
				if len(d.pieces) > limit {
					return false
				}
			}
			tok.N = uint32(len(d.pieces)) - tok.Off
		case classChars, classLatin:
			g := gLetter
			if class == classLatin {
				g = gLatin
			}
			tok.Off = uint32(len(d.letters))
			for p := 0; ; {
				l := rd.Get(m.Tab(g, p))
				if l == 0 || rd.Err() {
					break
				}
				d.letters = append(d.letters, uint8(l))
				if len(d.letters) > limit {
					return false
				}
				p = l
			}
			tok.N = uint32(len(d.letters)) - tok.Off
			if tok.N == 0 {
				return false
			}
		case classNumASCII, classNumIndic, classNumPersian:
			tok.N = uint32(rd.Get(m.Tab(gDigits, class-classNumASCII))) + 1
			raw += int(digitBits[tok.N])
		case classPunct:
			s := rd.Get(m.Tab(gPunct, int(prev.ClassCtx)))
			tok.V = uint64(s)
			next = m.Next(prev, classPunct, s, 0)
		case classRaw:
			tok.N = uint32(rd.Get(m.Tab(gRaw, 0))) + 1
			raw += int(tok.N) - 1
		case classMatch:
			if !stream {
				return false
			}
			ls := rd.Get(m.Tab(gMatchLen, 0))
			ctx := 0
			if ls > 0 {
				ctx = 1
			}
			os := rd.Get(m.Tab(gMatchOff, ctx))
			tok.V = uint64(os)<<32 | uint64(ls)
			raw += extraBits(matchLenBin, ls) + extraBits(matchOffBin, os)
		default:
			return false
		}
		if rd.Err() {
			return false
		}
		d.toks = append(d.toks, tok)
		prev = next
	}
	if hdr&flagDiac == 0 {
		d.rawBits = raw
		return !rd.Err()
	}
	prevGap, prevCluster := int64(-1), 0
	for {
		if len(d.pending) > limit/2 {
			return false
		}
		gs := rd.Get(m.Tab(gDiacGap, diacGapCtx(prevGap)))
		if gs == 0 {
			break
		}
		cs := rd.Get(m.Tab(gDiacCluster, prevCluster))
		pc := pendingCluster{gapSym: gs - 1, cluster: cs, off: uint32(len(d.marks))}
		raw += extraBits(diacGapBin, gs-1)
		if cs == 0 {
			for {
				mk := rd.Get(m.Tab(gDiacMark, 0))
				if mk == markEnd || rd.Err() {
					break
				}
				d.marks = append(d.marks, uint8(mk))
				if len(d.marks) > limit {
					return false
				}
			}
			pc.n = uint32(len(d.marks)) - pc.off
			if pc.n == 0 {
				return false
			}
		}
		if rd.Err() {
			return false
		}
		d.pending = append(d.pending, pc)
		prevGap = int64(min(gs-1, 2))
		prevCluster = cs
	}
	d.rawBits = raw
	return !rd.Err()
}

func (d *decoder) phase2(out []byte, limit int) ([]byte, bool) {
	m := d.m
	br := &d.br
	lex := m.Lex
	base := len(out)
	d.starts, d.ends = d.starts[:0], d.ends[:0]
	for i := range d.toks {
		t := &d.toks[i]
		if t.Gap {
			out = append(out, ' ')
		}
		start := uint32(len(out) - base)
		switch t.Class {
		case classBigram:
			b, n := bigramBin.Base(int(t.V))
			id := b + br.Read(n)
			if int(id) >= len(m.Data.Bigrams) {
				return out, false
			}
			out = append(out, m.BigramUTF8(int(id))...)
		case classMorph:
			a := unpackMorph(t.V & 0xFFFFFF)
			b, n := rootBin.Base(int(t.V >> 24))
			root := b + br.Read(n)
			if root >= 1<<16 {
				return out, false
			}
			a.Root = uint16(root)
			if !lex.Valid(a) {
				return out, false
			}
			out = lex.AppendUTF8(out, a)
		case classBPE:
			for _, s := range d.pieces[t.Off : t.Off+t.N] {
				b, n := bpeBin.Base(int(s >> 1))
				id := b + br.Read(n)
				if int(id) >= len(m.Data.BPE) {
					return out, false
				}
				out = append(out, m.BPEUTF8(int(id))...)
			}
		case classChars:
			out = appendLetters(out, d.letters[t.Off:t.Off+t.N])
		case classLatin:
			for _, l := range d.letters[t.Off : t.Off+t.N] {
				out = append(out, latinByte(l))
			}
		case classNumASCII, classNumIndic, classNumPersian:
			v := br.Read64(uint(digitBits[t.N]))
			if v >= pow10[t.N] {
				return out, false
			}
			out = appendDigits(out, t.Class-classNumASCII, v, int(t.N))
		case classPunct:
			out = utf8.AppendRune(out, m.PunctRune(int(t.V)))
		case classRaw:
			n := uint(t.N)
			r := (rune(1)<<(n-1) | rune(br.Read(n-1))) - 1
			if !utf8.ValidRune(r) {
				return out, false
			}
			out = utf8.AppendRune(out, r)
		case classMatch:
			var ok bool
			if out, ok = d.copyMatch(out, base, t, limit); !ok {
				return out, false
			}
			continue
		}
		if br.Err() || len(out)-base > limit {
			return out, false
		}
		d.starts = append(d.starts, start)
		d.ends = append(d.ends, uint32(len(out)-base))
	}
	return out, true
}

func (d *decoder) copyMatch(out []byte, base int, t *dtoken, limit int) ([]byte, bool) {
	br := &d.br
	lb, ln := matchLenBin.Base(int(uint32(t.V)))
	ob, on := matchOffBin.Base(int(t.V >> 32))
	length := uint64(lb) + uint64(br.Read(ln)) + 1
	off := uint64(ob) + uint64(br.Read(on)) + 1
	h := uint64(len(d.starts))
	if br.Err() || off > h || length > maxMatchLen {
		return out, false
	}
	src := int(h - off)
	if end := src + int(length); uint64(end) <= h {
		from, to := d.starts[src], d.ends[end-1]
		if len(out)-base+int(to-from) > limit {
			return out, false
		}
		delta := uint32(len(out)-base) - from
		out = append(out, out[base+int(from):base+int(to)]...)
		for j := src; j < end; j++ {
			s, e := d.starts[j]+delta, d.ends[j]+delta
			d.starts = append(d.starts, s)
			d.ends = append(d.ends, e)
		}
		return out, true
	}
	for k := 0; k < int(length); k++ {
		j := src + k
		var from uint32
		if k == 0 {
			from = d.starts[j]
		} else {
			from = d.ends[j-1]
		}
		to := d.ends[j]
		if len(out)-base+int(to-from) > limit {
			return out, false
		}
		out = append(out, out[base+int(from):base+int(to)]...)
		end := uint32(len(out) - base)
		d.starts = append(d.starts, end-(to-d.starts[j]))
		d.ends = append(d.ends, end)
	}
	return out, true
}

func (d *decoder) mergeMarks(dst, base []byte, limit int) ([]byte, bool) {
	m := d.m
	br := &d.br
	d.clusters, d.cmarks = d.clusters[:0], d.cmarks[:0]
	pos := int64(-1)
	for _, pc := range d.pending {
		b, n := diacGapBin.Base(pc.gapSym)
		pos += int64(b) + int64(br.Read(n)) + 1
		if br.Err() || pos > int64(limit) {
			return dst, false
		}
		var marks []uint8
		if pc.cluster > 0 {
			marks = m.Data.Clusters[pc.cluster-1]
		} else {
			marks = d.marks[pc.off : pc.off+pc.n]
		}
		d.clusters = append(d.clusters, cluster{Pos: uint32(pos), Off: uint32(len(d.cmarks)), Len: uint32(len(marks))})
		d.cmarks = append(d.cmarks, marks...)
	}
	if len(base)+2*len(d.cmarks) > limit {
		return dst, false
	}
	return mergeMarks(dst, base, d.cmarks, d.clusters)
}

func extraBits(b binarizer, sym int) int {
	_, n := b.Base(sym)
	return int(n)
}

func (d *decoder) decodeTail(lanes int) bool {
	d.tail = d.tail[:0]
	n := d.rawBits - lanes*stashBits
	if n <= 0 {
		return true
	}
	for i := n / 8; i > 0; i-- {
		d.tail = append(d.tail, d.rd.GetByte())
	}
	if d.rd.Err() {
		return false
	}
	if rest := n % 8; rest > 0 {
		d.tail = append(d.tail, byte(d.rd.Get(uniformTable(rest))<<(8-rest)))
	}
	return !d.rd.Err()
}
