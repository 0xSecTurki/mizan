package codec

import (
	"flag"
	"fmt"
	"math/rand"
	"os"
	"runtime"
	"sync"
	"testing"
	"time"
)

// TestMain runs the model trainer instead of the tests when a command
// follows -args:
//
//	go test -timeout 0 -args extract -out /corpus/clean dump.xml.bz2 ...
//	go test -timeout 0 -args train -corpus /corpus/clean -out tables.bin
//	go test -timeout 0 -args eval -corpus /corpus/clean -tables tables.bin
//	go test -timeout 0 -args bootstrap -out tables.bin
func TestMain(m *testing.M) {
	flag.Parse()
	if flag.NArg() == 0 {
		os.Exit(m.Run())
	}
	var err error
	switch args := flag.Args(); args[0] {
	case "extract":
		err = runExtract(args[1:])
	case "train":
		err = runTrain(args[1:])
	case "eval":
		err = runEval(args[1:])
	case "bootstrap":
		err = runBootstrap(args[1:])
	default:
		err = fmt.Errorf("unknown command %q", args[0])
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func runTrain(args []string) error {
	fs := flag.NewFlagSet("train", flag.ExitOnError)
	dir := fs.String("corpus", "/corpus/clean", "directory of extracted records")
	out := fs.String("out", "tables.bin", "output model path")
	scale := fs.Float64("scale", 1, "fraction of the training mix budget to load")
	statsMB := fs.Int("stats", 48, "megabytes of text used to fit frequency tables")
	passes := fs.Int("passes", 3, "frequency fitting passes")
	prior := fs.Float64("prior", 8, "pseudo-counts drawn from the group marginal per context")
	if err := fs.Parse(args); err != nil {
		return err
	}

	start := time.Now()
	step := func(format string, a ...any) {
		fmt.Printf("[%6.1fs] %s\n", time.Since(start).Seconds(), fmt.Sprintf(format, a...))
	}
	step("loading corpus")
	c, err := loadCorpus(*dir, "train", *scale)
	if err != nil {
		return err
	}
	st := collectStats(c.docs)
	step("statistics: %d word tokens, %d types, %d pairs", st.tokens, len(st.words), len(st.pairs))

	d := &data{}
	d.BPE = trainBPE(st.words, maxBPE, 8)
	step("bpe: %d pieces", len(d.BPE))

	exclude := map[string]bool{}
	for _, p := range d.BPE {
		exclude[string(p)] = true
	}
	mr := trainMorph(st.words, exclude, 300000)
	d.Prefixes, d.Suffixes, d.Patterns, d.Roots3, d.Roots4 = mr.prefixes, mr.suffixes, mr.patterns, mr.roots3, mr.roots4
	step("morphology: %d prefixes, %d suffixes, %d patterns, %d+%d roots",
		len(d.Prefixes), len(d.Suffixes), len(d.Patterns), len(d.Roots3), len(d.Roots4))

	d.Bigrams = selectBigrams(st, maxBigrams, 50)
	d.Punct = selectPunct(st, 40)
	d.Clusters = selectClusters(st, 10)
	step("bigrams %d, punctuation %d, diacritic clusters %d", len(d.Bigrams), len(d.Punct), len(d.Clusters))

	sample := statsSample(c, *statsMB<<20)
	step("fitting sample: %d texts", len(sample))
	fillGroups(d, nil, 0)
	for pass := 0; pass < *passes; pass++ {
		m, err := newModel(d)
		if err != nil {
			return fmt.Errorf("pass %d: %w", pass, err)
		}
		counts, usage, bits := countAll(m, sample)
		if pass < *passes-1 {
			if pass == 0 {
				d.BPE = refineBPE(d.BPE, usage.BPE, st.words, float64(bytesOf(sample))/float64(bytesOf(c.docs)))
			}
			for i, p := range d.BPE {
				if len(p) == 1 {
					usage.BPE[i] = max(usage.BPE[i], 0.5)
				}
			}
			d.BPE = rerank(d.BPE, usage.BPE, 0, true)
			d.Roots3 = rerank(d.Roots3, usage.Roots3, 0, true)
			d.Roots4 = rerank(d.Roots4, usage.Roots4, 0, true)
			d.Bigrams = rerank(d.Bigrams, usage.Bigrams, 0, true)
			d.Clusters = rerank(d.Clusters, usage.Clusters, 0, true)
			m2, err := newModel(withUniform(d))
			if err != nil {
				return err
			}
			counts, _, _ = countAll(m2, sample)
		}
		fillGroups(d, counts, *prior)
		step("pass %d: estimated %.3f MB for the sample", pass, bits/8e6)
	}
	n, err := writeModel(*out, d)
	if err != nil {
		return err
	}
	step("wrote %s: %d bytes (%d BPE, %d+%d roots, %d bigrams)", *out, n, len(d.BPE), len(d.Roots3), len(d.Roots4), len(d.Bigrams))
	return nil
}

func withUniform(d *data) *data {
	if _, err := newModel(d); err != nil {
		fillGroups(d, nil, 0)
	}
	return d
}

func statsSample(c *corpus, budget int) [][]byte {
	rng := rand.New(rand.NewSource(1))
	docs := append([][]byte(nil), c.docs...)
	rng.Shuffle(len(docs), func(i, j int) { docs[i], docs[j] = docs[j], docs[i] })
	var out [][]byte
	micro, stream := 0, 0
	half := budget / 2
	for _, d := range docs {
		if stream < half {
			out = append(out, d)
			stream += len(d)
			continue
		}
		if micro >= half {
			break
		}
		for _, ch := range microChunks((&corpus{docs: [][]byte{d}}).lines(), 512, rng) {
			out = append(out, ch)
			micro += len(ch)
		}
	}
	return out
}

func countAll(m *model, sample [][]byte) (*counts, *usage, float64) {
	workers := runtime.NumCPU()
	type part struct {
		counts *counts
		usage  *usage
		bits   float64
	}
	parts := make([]part, workers)
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()
			a := newAnalyzer(m)
			p := part{counts: newCounts(m.Data), usage: newUsage(m)}
			var buf []byte
			for i := w; i < len(sample); i += workers {
				a.Count(sample[i], p.counts)
				a.CountUsage(sample[i], p.usage)
				buf = a.Compress(buf[:0], sample[i])
				p.bits += float64(len(buf) * 8)
			}
			parts[w] = p
		}(w)
	}
	wg.Wait()
	total := parts[0]
	for _, p := range parts[1:] {
		total.counts.Add(p.counts)
		total.usage.Add(p.usage)
		total.bits += p.bits
	}
	return total.counts, total.usage, total.bits
}

func bytesOf(texts [][]byte) int {
	n := 0
	for _, t := range texts {
		n += len(t)
	}
	return n
}
