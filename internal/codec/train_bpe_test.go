package codec

import (
	"container/heap"
)

type bpeWord struct {
	seq   []int32
	count int64
}

type pairItem struct {
	key   uint64
	count int64
}

type pairHeap []pairItem

func (h pairHeap) Len() int { return len(h) }
func (h pairHeap) Less(i, j int) bool {
	if h[i].count != h[j].count {
		return h[i].count > h[j].count
	}
	return h[i].key < h[j].key
}
func (h pairHeap) Swap(i, j int)      { h[i], h[j] = h[j], h[i] }
func (h *pairHeap) Push(x any)        { *h = append(*h, x.(pairItem)) }
func (h *pairHeap) Pop() any          { old := *h; x := old[len(old)-1]; *h = old[:len(old)-1]; return x }
func pairKey(a, b int32) uint64       { return uint64(a)<<32 | uint64(uint32(b)) }
func unpairKey(k uint64) (a, b int32) { return int32(k >> 32), int32(uint32(k)) }

func trainBPE(words map[string]int64, size int, minCount int64) [][]uint8 {
	pieces := [][]uint8{nil}
	for l := uint8(1); int(l) <= coreLetters; l++ {
		pieces = append(pieces, []uint8{l})
	}
	var ws []bpeWord
	for w, c := range words {
		if c < minCount || len(w) > 30 {
			continue
		}
		start := 0
		for i := 0; i <= len(w); i++ {
			if i == len(w) || int(w[i]) > coreLetters {
				if i-start >= 2 {
					seq := make([]int32, i-start)
					for j := range seq {
						seq[j] = int32(w[start+j])
					}
					ws = append(ws, bpeWord{seq: seq, count: c})
				}
				start = i + 1
			}
		}
	}
	counts := map[uint64]int64{}
	where := map[uint64][]int32{}
	for wi, w := range ws {
		for i := 0; i+1 < len(w.seq); i++ {
			k := pairKey(w.seq[i], w.seq[i+1])
			counts[k] += w.count
			where[k] = append(where[k], int32(wi))
		}
	}
	h := &pairHeap{}
	for k, c := range counts {
		*h = append(*h, pairItem{k, c})
	}
	heap.Init(h)
	visited := make([]int32, len(ws))
	stamp := int32(0)
	changed := map[uint64]bool{}
	for len(pieces)-1 < size && h.Len() > 0 {
		top := heap.Pop(h).(pairItem)
		if counts[top.key] != top.count || top.count < minCount {
			continue
		}
		a, b := unpairKey(top.key)
		c := int32(len(pieces))
		pieces = append(pieces, append(append([]uint8(nil), pieces[a]...), pieces[b]...))
		stamp++
		clear(changed)
		for _, wi := range where[top.key] {
			if visited[wi] == stamp {
				continue
			}
			visited[wi] = stamp
			w := &ws[wi]
			for i := 0; i+1 < len(w.seq); i++ {
				k := pairKey(w.seq[i], w.seq[i+1])
				counts[k] -= w.count
				changed[k] = true
			}
			out := w.seq[:0]
			for i := 0; i < len(w.seq); i++ {
				if i+1 < len(w.seq) && w.seq[i] == a && w.seq[i+1] == b {
					out = append(out, c)
					i++
				} else {
					out = append(out, w.seq[i])
				}
			}
			w.seq = out
			for i := 0; i+1 < len(w.seq); i++ {
				k := pairKey(w.seq[i], w.seq[i+1])
				counts[k] += w.count
				changed[k] = true
				if w.seq[i] == c || w.seq[i+1] == c {
					where[k] = append(where[k], wi)
				}
			}
		}
		delete(where, top.key)
		for k := range changed {
			if counts[k] <= 0 {
				delete(counts, k)
				continue
			}
			heap.Push(h, pairItem{k, counts[k]})
		}
	}
	return pieces[1:]
}
