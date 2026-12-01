package codec

import (
	"bytes"
	"compress/flate"
	"flag"
	"fmt"
	"math/rand"
	"os"
	"unicode/utf8"
)

func runEval(args []string) error {
	fs := flag.NewFlagSet("eval", flag.ExitOnError)
	dir := fs.String("corpus", "/corpus/clean", "directory of extracted records")
	path := fs.String("tables", "tables.bin", "model to evaluate")
	scale := fs.Float64("scale", 0.02, "fraction of the mix budget to load from the test split")
	breakdown := fs.Bool("breakdown", false, "report bits by token kind")
	if err := fs.Parse(args); err != nil {
		return err
	}
	raw, err := os.ReadFile(*path)
	if err != nil {
		return err
	}
	d, err := parse(raw)
	if err != nil {
		return err
	}
	m, err := newModel(d)
	if err != nil {
		return err
	}
	c, err := loadCorpus(*dir, "test", *scale)
	if err != nil {
		return err
	}
	rng := rand.New(rand.NewSource(9))
	lines := c.lines()
	sets := []struct {
		name  string
		texts [][]byte
	}{
		{"micro 32-128B", sized(microChunks(lines, 128, rng), 32, 128, 3000)},
		{"short 128-512B", sized(microChunks(lines, 512, rng), 128, 512, 2000)},
		{"documents", c.docs},
	}
	a := newAnalyzer(m)
	fmt.Printf("model %s: %d bytes\n", *path, len(raw))
	fmt.Printf("%-16s %6s %10s %8s %8s %8s\n", "set", "texts", "utf8", "mizan", "bpc", "deflate")
	for _, s := range sets {
		var in, out, chars, fl int
		var buf, back []byte
		for _, t := range s.texts {
			buf = a.Compress(buf[:0], t)
			back, err = appendDecompressModel(back[:0], buf, m)
			if err != nil || !bytes.Equal(back, t) {
				return fmt.Errorf("%s: round trip failed: %v", s.name, err)
			}
			in += len(t)
			out += len(buf)
			chars += utf8.RuneCount(t)
			n, err := deflateSize(t)
			if err != nil {
				return err
			}
			fl += n
		}
		fmt.Printf("%-16s %6d %10d %8d %8.3f %8.3f\n", s.name, len(s.texts), in, out, 8*float64(out)/float64(chars), 8*float64(fl)/float64(chars))
		if *breakdown {
			tierBreakdown(m, s.texts)
		}
	}
	return nil
}

func sized(texts [][]byte, lo, hi, limit int) [][]byte {
	var out [][]byte
	for _, t := range texts {
		if len(t) >= lo && len(t) <= hi {
			out = append(out, t)
			if len(out) == limit {
				break
			}
		}
	}
	return out
}

func deflateSize(b []byte) (int, error) {
	var buf bytes.Buffer
	w, err := flate.NewWriter(&buf, flate.BestCompression)
	if err != nil {
		return 0, err
	}
	if _, err := w.Write(b); err != nil {
		return 0, err
	}
	if err := w.Close(); err != nil {
		return 0, err
	}
	return buf.Len(), nil
}

func tierBreakdown(m *model, texts [][]byte) {
	type agg struct {
		tokens int
		bits   float64
		chars  int
	}
	kinds := map[string]*agg{}
	var order []string
	var diac float64
	for _, t := range texts {
		r := inspect(t, m)
		diac += r.DiacriticBits
		for _, tok := range r.Tokens {
			a := kinds[tok.Kind]
			if a == nil {
				a = &agg{}
				kinds[tok.Kind] = a
				order = append(order, tok.Kind)
			}
			a.tokens++
			a.bits += tok.Bits
			a.chars += utf8.RuneCountInString(tok.Text)
		}
	}
	for _, k := range order {
		a := kinds[k]
		fmt.Printf("    %-8s %8d tokens %10.0f bits %6.2f bits/token %5.2f bits/char\n", k, a.tokens, a.bits, a.bits/float64(a.tokens), a.bits/float64(max(a.chars, 1)))
	}
	if diac > 0 {
		fmt.Printf("    diacritics %.0f bits\n", diac)
	}
}
