package codec

import (
	"errors"
	"sync"
	"unicode/utf8"
)

var errIncompatible = errors.New("model: tables do not match the coding layout")

type model struct {
	Data *data
	Lex  *lexicon
	Tabs []table

	base  [numGroups]int
	shape [numGroups]shape

	bpeUTF8    [][]byte
	bpeTrie    trie
	bigramUTF8 [][]byte
	bigramIdx  map[string]uint16
	punctIdx   map[rune]uint8
	punctCtx   []uint8
	clusterIdx map[string]uint8
}

var (
	embeddedModelOnce sync.Once
	embeddedModel     *model
	embeddedModelErr  error
)

func Ready() error {
	_, err := defaultModel()
	return err
}

func defaultModel() (*model, error) {
	embeddedModelOnce.Do(func() {
		d, err := defaultTables()
		if err == nil {
			embeddedModel, err = newModel(d)
		}
		embeddedModelErr = err
	})
	return embeddedModel, embeddedModelErr
}

func newModel(d *data) (*model, error) {
	if len(d.BPE) > maxBPE || len(d.Bigrams) > maxBigrams || len(d.Punct) > maxPunct ||
		len(d.Clusters) > maxClusters || len(d.Punct) == 0 || len(d.Patterns) == 0 {
		return nil, errIncompatible
	}
	lex, err := newLexicon(d.Prefixes, d.Suffixes, d.Patterns, d.Roots3, d.Roots4)
	if err != nil {
		return nil, err
	}
	m := &model{Data: d, Lex: lex, shape: shapes(d)}

	total := 0
	for g := range m.shape {
		m.base[g] = total
		total += m.shape[g].Contexts
	}
	m.Tabs = make([]table, total)
	for g, sh := range m.shape {
		grp, ok := d.Groups[groupNames[g]]
		if !ok || grp.Contexts != sh.Contexts || grp.Symbols != sh.Symbols {
			return nil, errIncompatible
		}
		for c := 0; c < sh.Contexts; c++ {
			if m.Tabs[m.base[g]+c], err = newTable(grp.Freq[c*sh.Symbols : (c+1)*sh.Symbols]); err != nil {
				return nil, err
			}
		}
	}
	pack(m.Tabs)

	for i, p := range d.BPE {
		if len(p) == 0 || !validLetters(p) {
			return nil, errIncompatible
		}
		m.bpeUTF8 = append(m.bpeUTF8, appendLetters(nil, p))
		m.bpeTrie.insert(p, uint16(i))
	}

	m.bigramIdx = make(map[string]uint16, len(d.Bigrams))
	for i, b := range d.Bigrams {
		if len(b[0]) == 0 || len(b[1]) == 0 || !validLetters(b[0]) || !validLetters(b[1]) {
			return nil, errIncompatible
		}
		u := append(appendLetters(nil, b[0]), ' ')
		m.bigramUTF8 = append(m.bigramUTF8, appendLetters(u, b[1]))
		m.bigramIdx[bigramKey(b[0], b[1])] = uint16(i)
	}

	m.punctIdx = make(map[rune]uint8, len(d.Punct))
	for i, r := range d.Punct {
		if !utf8.ValidRune(r) {
			return nil, errIncompatible
		}
		m.punctIdx[r] = uint8(i)
		m.punctCtx = append(m.punctCtx, punctContext(r))
	}

	m.clusterIdx = make(map[string]uint8, len(d.Clusters))
	for i, c := range d.Clusters {
		if len(c) == 0 {
			return nil, errIncompatible
		}
		for _, mk := range c {
			if mk == 0 || int(mk) > numMarks {
				return nil, errIncompatible
			}
		}
		m.clusterIdx[string(c)] = uint8(i + 1)
	}
	return m, nil
}

func validLetters(s []uint8) bool {
	for _, l := range s {
		if l == 0 || int(l) > numLetters {
			return false
		}
	}
	return true
}

func bigramKey(a, b []uint8) string {
	return string(a) + "\x00" + string(b)
}

func (m *model) Tab(g group, ctx int) *table   { return &m.Tabs[m.base[g]+ctx] }
func (m *model) TabIndex(g group, ctx int) int { return m.base[g] + ctx }
func (m *model) Shape(g group) shape           { return m.shape[g] }

func (m *model) GroupOf(idx int) (group, int) {
	g := group(0)
	for g+1 < numGroups && m.base[g+1] <= idx {
		g++
	}
	return g, idx - m.base[g]
}

func (m *model) BPEUTF8(id int) []byte    { return m.bpeUTF8[id] }
func (m *model) BigramUTF8(id int) []byte { return m.bigramUTF8[id] }
func (m *model) PunctRune(s int) rune     { return m.Data.Punct[s] }

func (m *model) BigramIndex(key []byte) (uint16, bool) {
	id, ok := m.bigramIdx[string(key)]
	return id, ok
}

func (m *model) PunctIndex(r rune) (uint8, bool) {
	i, ok := m.punctIdx[r]
	return i, ok
}

func (m *model) ClusterIndex(marks []uint8) uint8 { return m.clusterIdx[string(marks)] }

func classSymbol(class int, gap bool) int {
	if gap {
		return 2 + 2*class
	}
	return 1 + 2*class
}

func (m *model) ClassCost(prev prevContext, class int, gap bool) uint32 {
	return m.Tab(gClass, prev.ClassIdx()).Cost(classSymbol(class, gap))
}

func (m *model) LetterCost(prev, l uint8) uint32 { return m.Tab(gLetter, int(prev)).Cost(int(l)) }
func (m *model) LatinCost(prev, l uint8) uint32  { return m.Tab(gLatin, int(prev)).Cost(int(l)) }

func (m *model) BigramCost(id uint16) uint32 {
	return bucketCost(m.Tab(gBigram, 0), bigramBin, uint32(id), 1, 0)
}

func (m *model) PieceCtx(prev int) int {
	if prev < 0 {
		return 0
	}
	sym, _, _ := bpeBin.Split(uint32(prev))
	return 1 + sym
}

func (m *model) PieceCost(id uint16, ctx int, final bool) uint32 {
	add := 0
	if final {
		add = 1
	}
	return bucketCost(m.Tab(gbpe, ctx), bpeBin, uint32(id), 2, add)
}

func (m *model) MorphCost(prev prevContext, a analysis) uint32 {
	return m.Tab(gPrefix, prev.PrefixCtx()).Cost(int(a.Prefix)) +
		m.Tab(gPattern, prev.PatternCtx(int(a.Prefix))).Cost(int(a.Pattern)) +
		bucketCost(m.Tab(gRoot, int(a.Pattern)), rootBin, uint32(a.Root), 1, 0) +
		m.Tab(gSuffix, int(a.Pattern)).Cost(int(a.Suffix))
}

func bucketCost(t *table, b binarizer, v uint32, mul, add int) uint32 {
	sym, _, n := b.Split(v)
	return t.Cost(sym*mul+add) + uint32(n)*costScale
}
