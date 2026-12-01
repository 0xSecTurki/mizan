package codec

type trie struct {
	terminal []int32
	keys     []uint32
	vals     []int32
	used     int
}

const trieRoot = 0

func (t *trie) init() {
	if t.terminal == nil {
		t.terminal = []int32{0}
		t.keys = make([]uint32, 1024)
		t.vals = make([]int32, 1024)
	}
}

func trieHash(k uint32) uint32 { return k * 0x9E3779B1 }

func (t *trie) child(node int32, l uint8) int32 {
	key := uint32(node)<<6 | uint32(l) + 1
	mask := uint32(len(t.keys) - 1)
	for i := trieHash(key) >> 8 & mask; ; i = (i + 1) & mask {
		switch t.keys[i] {
		case key:
			return t.vals[i]
		case 0:
			return -1
		}
	}
}

func (t *trie) setChild(node int32, l uint8, c int32) {
	if 2*(t.used+1) > len(t.keys) {
		t.grow()
	}
	key := uint32(node)<<6 | uint32(l) + 1
	mask := uint32(len(t.keys) - 1)
	i := trieHash(key) >> 8 & mask
	for t.keys[i] != 0 {
		i = (i + 1) & mask
	}
	t.keys[i], t.vals[i] = key, c
	t.used++
}

func (t *trie) grow() {
	keys, vals := t.keys, t.vals
	t.keys = make([]uint32, 2*len(keys))
	t.vals = make([]int32, 2*len(vals))
	t.used = 0
	mask := uint32(len(t.keys) - 1)
	for j, k := range keys {
		if k == 0 {
			continue
		}
		i := trieHash(k) >> 8 & mask
		for t.keys[i] != 0 {
			i = (i + 1) & mask
		}
		t.keys[i], t.vals[i] = k, vals[j]
		t.used++
	}
}

func (t *trie) insert(s []uint8, id uint16) {
	t.init()
	node := int32(trieRoot)
	for _, l := range s {
		c := t.child(node, l)
		if c < 0 {
			c = int32(len(t.terminal))
			t.terminal = append(t.terminal, 0)
			t.setChild(node, l, c)
		}
		node = c
	}
	t.terminal[node] = int32(id) + 1
}

func (m *model) PieceMatches(s []uint8, out []pieceMatch) []pieceMatch {
	t := &m.bpeTrie
	if t.terminal == nil {
		return out
	}
	node := int32(trieRoot)
	for i, l := range s {
		node = t.child(node, l)
		if node < 0 {
			break
		}
		if id := t.terminal[node]; id != 0 {
			out = append(out, pieceMatch{Len: uint8(i + 1), ID: uint16(id - 1)})
		}
	}
	return out
}

type pieceMatch struct {
	Len uint8
	ID  uint16
}
