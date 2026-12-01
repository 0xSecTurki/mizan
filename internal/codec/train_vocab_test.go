package codec

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

func selectBigrams(st *wordStats, limit int, minCount int64) [][2][]uint8 {
	type cand struct {
		a, b  string
		count int64
		score float64
	}
	var cands []cand
	for k, c := range st.pairs {
		if c < minCount {
			continue
		}
		i := strings.IndexByte(k, 0)
		cands = append(cands, cand{a: k[:i], b: k[i+1:], count: c})
	}
	sort.Slice(cands, func(i, j int) bool { return cands[i].count > cands[j].count })
	var top float64
	for i := 0; i < len(cands) && i < limit; i++ {
		top += float64(cands[i].count)
	}
	n := float64(st.tokens)
	const classDelta = 1.0
	for i := range cands {
		c := &cands[i]
		ca, cb := float64(st.words[c.a]), float64(st.words[c.b])
		saving := math.Log2(n/ca) + math.Log2(n/cb) - math.Log2(top/float64(c.count)) + classDelta
		c.score = float64(c.count) * saving
	}
	sort.Slice(cands, func(i, j int) bool {
		if cands[i].score != cands[j].score {
			return cands[i].score > cands[j].score
		}
		return cands[i].a+cands[i].b < cands[j].a+cands[j].b
	})
	var out [][2][]uint8
	for _, c := range cands {
		if len(out) == limit || c.score <= 0 {
			break
		}
		out = append(out, [2][]uint8{[]uint8(c.a), []uint8(c.b)})
	}
	return out
}

func selectPunct(st *wordStats, minCount int64) []rune {
	out := append([]rune(nil), basePunct...)
	have := map[rune]bool{}
	for _, r := range out {
		have[r] = true
	}
	type rc struct {
		r rune
		c int64
	}
	var list []rc
	for r, c := range st.punct {
		if !have[r] && c >= minCount {
			list = append(list, rc{r, c})
		}
	}
	sort.Slice(list, func(i, j int) bool { return list[i].c > list[j].c || list[i].c == list[j].c && list[i].r < list[j].r })
	for _, e := range list {
		if len(out) == maxPunct {
			break
		}
		out = append(out, e.r)
	}
	return out
}

func selectClusters(st *wordStats, minCount int64) [][]uint8 {
	type kc struct {
		k string
		c int64
	}
	var list []kc
	for k, c := range st.clusters {
		if c >= minCount {
			list = append(list, kc{k, c})
		}
	}
	sort.Slice(list, func(i, j int) bool { return list[i].c > list[j].c || list[i].c == list[j].c && list[i].k < list[j].k })
	var out [][]uint8
	for _, e := range list {
		if len(out) == maxClusters {
			break
		}
		out = append(out, []uint8(e.k))
	}
	return out
}

func rerank[T any](items []T, usage []float64, keep int, drop bool) []T {
	idx := make([]int, len(items))
	for i := range idx {
		idx[i] = i
	}
	sort.SliceStable(idx, func(a, b int) bool {
		ia, ib := idx[a], idx[b]
		if (ia < keep) != (ib < keep) {
			return ia < keep
		}
		if ia < keep {
			return ia < ib
		}
		return usage[ia] > usage[ib]
	})
	out := make([]T, 0, len(items))
	for _, i := range idx {
		if drop && i >= keep && usage[i] == 0 {
			continue
		}
		out = append(out, items[i])
	}
	return out
}

func refineBPE(pieces [][]uint8, usage []float64, words map[string]int64, scale float64) [][]uint8 {
	have := map[string]bool{}
	for _, p := range pieces {
		have[string(p)] = true
	}
	type wc struct {
		w string
		c float64
	}
	var missing []wc
	for w, c := range words {
		if len(w) >= 2 && len(w) <= 12 && !have[w] {
			missing = append(missing, wc{w, float64(c) * scale})
		}
	}
	sort.Slice(missing, func(i, j int) bool {
		return missing[i].c > missing[j].c || missing[i].c == missing[j].c && missing[i].w < missing[j].w
	})
	var drop []int
	for i, p := range pieces {
		if len(p) > 1 {
			drop = append(drop, i)
		}
	}
	sort.Slice(drop, func(a, b int) bool { return usage[drop[a]] < usage[drop[b]] })
	out := append([][]uint8(nil), pieces...)
	replaced := 0
	for i := 0; i < len(missing) && i < len(drop); i++ {
		if missing[i].c < 2*usage[drop[i]]+1 {
			break
		}
		out[drop[i]] = []uint8(missing[i].w)
		replaced++
	}
	fmt.Printf("  refined BPE: %d pieces replaced by whole words\n", replaced)
	return out
}
