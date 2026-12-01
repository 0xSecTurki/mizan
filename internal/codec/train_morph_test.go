package codec

import (
	"math"
	"runtime"
	"sort"
	"sync"
)

var prefixCandidates = []string{
	"", "و", "ف", "ب", "ك", "ل", "ال", "وال", "فال", "بال", "كال", "لل", "ولل",
	"فلل", "وب", "فب", "ول", "فل", "وك", "س", "وس", "فس", "وبال", "فبال", "وكال",
	"ي", "ت", "ن", "أ", "وي", "وت", "ست", "هي", "ح", "بي", "بت",
}

var suffixCandidates = []string{
	"", "ه", "ها", "هم", "هما", "هن", "ك", "كم", "كما", "كن", "ي", "ني", "نا",
	"ون", "ين", "ان", "ات", "وا", "ة", "ت", "تم", "تن", "تا", "تان", "تين", "ية",
	"يات", "يين", "يون", "يه", "يها", "يهم", "اء", "اتها", "اتهم", "ونه", "وها",
	"وه", "نه", "ناه", "ش", "وش", "هاش", "لك", "له", "لها", "لهم", "تي", "تك",
	"تهم", "ته", "تها", "يا", "اني", "ائي", "اوي",
}

var augment = func() (a [numLetters + 1]bool) {
	for _, r := range "سألتمونيهاإآءئؤةى" {
		a[letterIndex(r)] = true
	}
	return a
}()

type candidate uint64

func packCand(p, s, t, r int) candidate {
	return candidate(uint64(p) | uint64(s)<<6 | uint64(t)<<13 | uint64(r)<<34)
}

func (c candidate) parts() (p, s, t, r int) {
	return int(c & 63), int(c >> 6 & 127), int(c >> 13 & (1<<21 - 1)), int(c >> 34)
}

type morphWord struct {
	count int64
	cands []candidate
}

type interner struct {
	ids  map[string]int
	keys []string
}

func (in *interner) id(k string) int {
	if id, ok := in.ids[k]; ok {
		return id
	}
	id := len(in.keys)
	in.ids[k] = id
	in.keys = append(in.keys, k)
	return id
}

type morphResult struct {
	prefixes, suffixes, patterns [][]uint8
	roots3                       [][3]uint8
	roots4                       [][4]uint8
}

func lettersOf(s string) []uint8 {
	var out []uint8
	for _, r := range s {
		out = append(out, letterIndex(r))
	}
	return out
}

func trainMorph(words map[string]int64, exclude map[string]bool, maxTypes int) morphResult {
	type wc struct {
		w string
		c int64
	}
	var list []wc
	for w, c := range words {
		if c >= 3 && len(w) >= 3 && len(w) <= 20 && !exclude[w] {
			list = append(list, wc{w, c})
		}
	}
	sort.Slice(list, func(i, j int) bool { return list[i].c > list[j].c || list[i].c == list[j].c && list[i].w < list[j].w })
	if len(list) > maxTypes {
		list = list[:maxTypes]
	}
	prefixes := make([][]uint8, len(prefixCandidates))
	for i, p := range prefixCandidates {
		prefixes[i] = lettersOf(p)
	}
	suffixes := make([][]uint8, len(suffixCandidates))
	for i, s := range suffixCandidates {
		suffixes[i] = lettersOf(s)
	}
	templates := &interner{ids: map[string]int{}}
	roots := &interner{ids: map[string]int{}}
	ws := make([]morphWord, len(list))
	var mu sync.Mutex
	parallel(len(list), func(lo, hi int) {
		var local []candidate
		type pending struct {
			p, s int
			tmpl string
			root string
		}
		for i := lo; i < hi; i++ {
			word := []uint8(list[i].w)
			local = local[:0]
			var pend []pending
			enumerate(word, prefixes, suffixes, func(p, s int, tmpl, root []uint8) {
				pend = append(pend, pending{p: p, s: s, tmpl: string(tmpl), root: string(root)})
			})
			mu.Lock()
			for _, pd := range pend {
				local = append(local, packCand(pd.p, pd.s, templates.id(pd.tmpl), roots.id(pd.root)))
			}
			mu.Unlock()
			ws[i] = morphWord{count: list[i].c, cands: append([]candidate(nil), local...)}
		}
	})

	np, ns, nt, nr := len(prefixes), len(suffixes), len(templates.keys), len(roots.keys)
	cP, cS, cT, cR := make([]float64, np), make([]float64, ns), make([]float64, nt), make([]float64, nr)
	for _, w := range ws {
		share := float64(w.count) / float64(max(len(w.cands), 1))
		for _, c := range w.cands {
			p, s, t, r := c.parts()
			cP[p] += share
			cS[s] += share
			cT[t] += share
			cR[r] += share
		}
	}
	costs := func(counts []float64, keep int) []float64 {
		out := make([]float64, len(counts))
		order := make([]int, len(counts))
		var total float64
		for i, v := range counts {
			total += v
			order[i] = i
		}
		sort.Slice(order, func(a, b int) bool { return counts[order[a]] > counts[order[b]] })
		allowed := make([]bool, len(counts))
		for i, idx := range order {
			if i < keep && counts[idx] > 0 {
				allowed[idx] = true
			}
		}
		for i, v := range counts {
			if !allowed[i] {
				out[i] = math.Inf(1)
				continue
			}
			out[i] = math.Log2(total / v)
		}
		return out
	}
	keepP, keepS, keepT, keepR := np, ns, nt, nr
	for iter := 0; iter < 7; iter++ {
		if iter >= 2 {
			keepP, keepS, keepT, keepR = maxPrefixes, maxSuffixes, maxPatterns, maxRoots
		}
		kP, kS, kT, kR := costs(cP, keepP), costs(cS, keepS), costs(cT, keepT), costs(cR, keepR)
		kP[0] = min(kP[0], 1)
		kS[0] = min(kS[0], 1)
		clear(cP)
		clear(cS)
		clear(cT)
		clear(cR)
		for _, w := range ws {
			best, bestCost := -1, math.Inf(1)
			for i, c := range w.cands {
				p, s, t, r := c.parts()
				if cost := kP[p] + kS[s] + kT[t] + kR[r]; cost < bestCost {
					best, bestCost = i, cost
				}
			}
			if best < 0 {
				continue
			}
			p, s, t, r := w.cands[best].parts()
			f := float64(w.count)
			cP[p] += f
			cS[s] += f
			cT[t] += f
			cR[r] += f
		}
	}
	var res morphResult
	res.prefixes = selectAffixes(prefixes, cP, maxPrefixes)
	res.suffixes = selectAffixes(suffixes, cS, maxSuffixes)
	for _, t := range topIndices(cT, maxPatterns) {
		res.patterns = append(res.patterns, []uint8(templates.keys[t]))
	}
	for _, r := range topIndices(cR, maxRoots) {
		k := roots.keys[r]
		if len(k) == 3 {
			res.roots3 = append(res.roots3, [3]uint8{k[0], k[1], k[2]})
		} else {
			res.roots4 = append(res.roots4, [4]uint8{k[0], k[1], k[2], k[3]})
		}
	}
	return res
}

func selectAffixes(all [][]uint8, counts []float64, limit int) [][]uint8 {
	out := [][]uint8{{}}
	for _, i := range topIndices(counts, len(counts)) {
		if len(all[i]) == 0 {
			continue
		}
		if len(out) == limit {
			break
		}
		out = append(out, all[i])
	}
	return out
}

func topIndices(counts []float64, k int) []int {
	var idx []int
	for i, v := range counts {
		if v > 0 {
			idx = append(idx, i)
		}
	}
	sort.Slice(idx, func(a, b int) bool {
		if counts[idx[a]] != counts[idx[b]] {
			return counts[idx[a]] > counts[idx[b]]
		}
		return idx[a] < idx[b]
	})
	if len(idx) > k {
		idx = idx[:k]
	}
	return idx
}

func enumerate(word []uint8, prefixes, suffixes [][]uint8, fn func(p, s int, tmpl, root []uint8)) {
	var stem [maxStem]uint8
	for p, pre := range prefixes {
		if !trainHasPrefix(word, pre) {
			continue
		}
		rest := word[len(pre):]
		for s, suf := range suffixes {
			n := len(rest) - len(suf)
			if n < 3 || n > 10 || !trainHasSuffix(rest, suf) {
				continue
			}
			copy(stem[:], rest[:n])
			last := stem[n-1]
			if len(suf) > 0 {
				switch last {
				case letterIndex('ة'), letterIndex('ى'):
					continue
				case letterIndex('ت'):
					templatesOf(stem[:n], func(t, r []uint8) { fn(p, s, t, r) })
					stem[n-1] = letterIndex('ة')
				case letterIndex('ي'):
					templatesOf(stem[:n], func(t, r []uint8) { fn(p, s, t, r) })
					stem[n-1] = letterIndex('ى')
				}
			}
			templatesOf(stem[:n], func(t, r []uint8) { fn(p, s, t, r) })
		}
	}
}

func templatesOf(stem []uint8, fn func(tmpl, root []uint8)) {
	n := len(stem)
	var tmpl [maxStem]uint8
	var root [4]uint8
	for k := 3; k <= 4 && k <= n; k++ {
		var rec func(pos, slot int)
		rec = func(pos, slot int) {
			if slot == k {
				for i := pos; i < n; i++ {
					if !augment[stem[i]] {
						return
					}
					tmpl[i] = stem[i]
				}
				if !cliticStart(tmpl[:n]) {
					fn(tmpl[:n], root[:k])
				}
				return
			}
			for i := pos; i <= n-(k-slot); i++ {
				tmpl[i] = slotBase + uint8(slot)
				root[slot] = stem[i]
				rec(i+1, slot+1)
				if !augment[stem[i]] {
					return
				}
				tmpl[i] = stem[i]
			}
		}
		rec(0, 0)
	}
}

func trainHasPrefix(s, p []uint8) bool {
	if len(p) > len(s) {
		return false
	}
	for i := range p {
		if s[i] != p[i] {
			return false
		}
	}
	return true
}

func trainHasSuffix(s, p []uint8) bool {
	if len(p) > len(s) {
		return false
	}
	off := len(s) - len(p)
	for i := range p {
		if s[off+i] != p[i] {
			return false
		}
	}
	return true
}

func parallel(n int, fn func(lo, hi int)) {
	workers := runtime.NumCPU()
	chunk := (n + workers - 1) / workers
	var wg sync.WaitGroup
	for lo := 0; lo < n; lo += chunk {
		wg.Add(1)
		go func(lo, hi int) {
			defer wg.Done()
			fn(lo, hi)
		}(lo, min(lo+chunk, n))
	}
	wg.Wait()
}

var (
	letterAlif = letterIndex('ا')
	letterLam  = letterIndex('ل')
	clitic     = func() (c [numLetters + 1]bool) {
		for _, r := range "وفبكل" {
			c[letterIndex(r)] = true
		}
		return c
	}()
)

func cliticStart(t []uint8) bool {
	if t[0] < slotBase && clitic[t[0]] {
		return true
	}
	return len(t) > 1 && t[0] == letterAlif && t[1] == letterLam
}
