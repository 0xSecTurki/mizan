package codec

import (
	"bytes"
	"fmt"
	"math/rand"
	"path/filepath"
	"runtime"
	"sync"
	"unicode/utf8"
)

type source struct {
	name   string
	budget int
}

var trainMix = []source{
	{"arwiki", 150 << 20},
	{"arwikinews", 18 << 20},
	{"arwikibooks", 8 << 20},
	{"arzwiki", 60 << 20},
}

type corpus struct {
	docs [][]byte
	src  []int
}

func loadCorpus(dir, split string, scale float64) (*corpus, error) {
	c := &corpus{}
	for si, s := range trainMix {
		budget := int(float64(s.budget) * scale)
		total := 0
		err := readRecords(filepath.Join(dir, s.name+"."+split+".rec"), func(b []byte) bool {
			if !utf8.Valid(b) {
				return true
			}
			c.docs = append(c.docs, bytes.Clone(b))
			c.src = append(c.src, si)
			total += len(b)
			return total < budget
		})
		if err != nil {
			return nil, err
		}
		fmt.Printf("  %-12s %4d docs %7.1f MB\n", s.name, countSrc(c.src, si), float64(total)/1e6)
	}
	return c, nil
}

func countSrc(src []int, si int) int {
	n := 0
	for _, s := range src {
		if s == si {
			n++
		}
	}
	return n
}

func (c *corpus) lines() [][]byte {
	var out [][]byte
	for _, d := range c.docs {
		for _, l := range bytes.Split(d, []byte{'\n'}) {
			if len(l) > 0 {
				out = append(out, l)
			}
		}
	}
	return out
}

func microChunks(lines [][]byte, limit int, rng *rand.Rand) [][]byte {
	var out [][]byte
	for _, l := range lines {
		for len(l) > 0 {
			n := 32 + rng.Intn(limit-32)
			if n >= len(l) {
				out = append(out, l)
				break
			}
			cut := bytes.LastIndexByte(l[:n], ' ')
			if cut <= 0 {
				cut = n
				for cut < len(l) && !utf8.RuneStart(l[cut]) {
					cut++
				}
			}
			out = append(out, l[:cut])
			l = bytes.TrimLeft(l[cut:], " ")
		}
	}
	return out
}

type wordStats struct {
	words    map[string]int64
	pairs    map[string]int64
	punct    map[rune]int64
	clusters map[string]int64
	tokens   int64
}

func collectStats(docs [][]byte) *wordStats {
	workers := runtime.NumCPU()
	parts := make([]*wordStats, workers)
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()
			st := &wordStats{words: map[string]int64{}, pairs: map[string]int64{}, punct: map[rune]int64{}, clusters: map[string]int64{}}
			var base []byte
			var marks []uint8
			var clusters []cluster
			var units []unit
			var word, prevWord []uint8
			for i := w; i < len(docs); i += workers {
				base, marks, clusters = splitMarks(base[:0], marks[:0], clusters[:0], docs[i])
				for _, cl := range clusters {
					st.clusters[string(marks[cl.Off:cl.Off+cl.Len])]++
				}
				units = segment(units[:0], base)
				prevWord = prevWord[:0]
				for _, u := range units {
					switch u.Kind {
					case unitWord:
						word = appendWordLetters(word[:0], base[u.Start:u.End])
						st.words[string(word)]++
						st.tokens++
						if len(prevWord) > 0 && u.Gap {
							st.pairs[string(prevWord)+"\x00"+string(word)]++
						}
						prevWord = append(prevWord[:0], word...)
						continue
					case unitOther:
						r, _ := utf8.DecodeRune(base[u.Start:u.End])
						st.punct[r]++
					}
					prevWord = prevWord[:0]
				}
				if len(st.pairs) > 4_000_000 {
					prune(st.pairs, 2)
				}
			}
			parts[w] = st
		}(w)
	}
	wg.Wait()
	st := parts[0]
	for _, p := range parts[1:] {
		for k, v := range p.words {
			st.words[k] += v
		}
		for k, v := range p.pairs {
			st.pairs[k] += v
		}
		for k, v := range p.punct {
			st.punct[k] += v
		}
		for k, v := range p.clusters {
			st.clusters[k] += v
		}
		st.tokens += p.tokens
	}
	return st
}

func prune(m map[string]int64, below int64) {
	for k, v := range m {
		if v < below {
			delete(m, k)
		}
	}
}
