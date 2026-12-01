// Command mizan compresses, decompresses, inspects and benchmarks files.
//
//	mizan compress   [-o out] [file]
//	mizan decompress [-o out] [file]
//	mizan inspect    [file]
//	mizan bench      [-n iterations] file...
//
// Without a file argument input is read from standard input; without -o
// output goes to standard output.
package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"text/tabwriter"
	"time"
	"unicode/utf8"

	"github.com/0xSecTurki/mizan"
)

func main() {
	if len(os.Args) < 2 {
		usage()
	}
	var err error
	switch os.Args[1] {
	case "compress", "c":
		err = transform(os.Args[2:], func(b []byte) ([]byte, error) { return mizan.Compress(b), nil })
	case "decompress", "d":
		err = transform(os.Args[2:], mizan.Decompress)
	case "inspect", "i":
		err = inspect(os.Args[2:])
	case "bench", "b":
		err = bench(os.Args[2:])
	default:
		usage()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "mizan:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: mizan compress|decompress|inspect|bench [flags] [file...]")
	os.Exit(2)
}

func readInput(args []string) ([]byte, error) {
	if len(args) == 0 || args[0] == "-" {
		return io.ReadAll(os.Stdin)
	}
	return os.ReadFile(args[0])
}

func transform(args []string, fn func([]byte) ([]byte, error)) error {
	fs := flag.NewFlagSet("mizan", flag.ExitOnError)
	out := fs.String("o", "", "output file (default standard output)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	in, err := readInput(fs.Args())
	if err != nil {
		return err
	}
	res, err := fn(in)
	if err != nil {
		return err
	}
	if *out == "" {
		_, err = os.Stdout.Write(res)
		return err
	}
	return os.WriteFile(*out, res, 0o644)
}

func inspect(args []string) error {
	in, err := readInput(args)
	if err != nil {
		return err
	}
	r, err := mizan.Inspect(in)
	if err != nil {
		return err
	}
	var rows strings.Builder
	rows.WriteString(strings.Join([]string{"TOKEN", "KIND", "TIER", "BITS", "DETAIL"}, sep) + eol)
	for _, t := range r.Tokens {
		tier := "-"
		if t.Tier >= 0 {
			tier = fmt.Sprint(t.Tier)
		}
		fields := []string{printable(t.Text), t.Kind, tier, fmt.Sprintf("%.1f", t.Bits), t.Detail}
		rows.WriteString(strings.Join(fields, sep) + eol)
	}
	if err := printTable(rows.String(), 0); err != nil {
		return err
	}
	fmt.Printf("\nmode %s, %d bytes -> %d bytes, %d chars, %.3f bits/char", r.Mode, r.InputBytes, r.OutputBytes, r.Chars, bpc(r.OutputBytes, r.Chars))
	if r.Diacritics {
		fmt.Printf(", diacritic plane %d marks in %.0f bits", r.DiacriticMarks, r.DiacriticBits)
	}
	fmt.Println()
	return nil
}

func printable(s string) string {
	return strings.NewReplacer("\n", `\n`, "\t", `\t`, "\r", `\r`).Replace(s)
}

func bpc(bytes, chars int) float64 {
	if chars == 0 {
		return 0
	}
	return 8 * float64(bytes) / float64(chars)
}

func bench(args []string) error {
	fs := flag.NewFlagSet("bench", flag.ExitOnError)
	iters := fs.Int("n", 0, "iterations per file (default: enough for about one second)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() == 0 {
		return errors.New("bench needs at least one file")
	}
	var rows strings.Builder
	rows.WriteString(strings.Join([]string{"FILE", "BYTES", "COMPRESSED", "RATIO", "BPC", "COMP MB/s", "DECOMP MB/s", ""}, sep) + eol)
	for _, name := range fs.Args() {
		src, err := os.ReadFile(name)
		if err != nil {
			return err
		}
		comp := mizan.Compress(src)
		back, err := mizan.Decompress(comp)
		if err != nil || !bytes.Equal(back, src) {
			return fmt.Errorf("%s: round trip failed: %v", name, err)
		}
		n := *iters
		if n <= 0 {
			n = max(1, int(2e8/float64(len(src)+1)))
			n = min(n, 100000)
		}
		buf := make([]byte, 0, len(comp)+64)
		t0 := time.Now()
		for i := 0; i < n; i++ {
			buf = mizan.AppendCompress(buf[:0], src)
		}
		ct := time.Since(t0)
		out := make([]byte, 0, len(src))
		t0 = time.Now()
		for i := 0; i < n; i++ {
			out, _ = mizan.AppendDecompress(out[:0], comp)
		}
		dt := time.Since(t0)
		mb := float64(len(src)) * float64(n) / 1e6
		fields := []string{
			name, fmt.Sprint(len(src)), fmt.Sprint(len(comp)),
			fmt.Sprintf("%.1f%%", 100*(1-float64(len(comp))/float64(len(src)))),
			fmt.Sprintf("%.3f", bpc(len(comp), utf8.RuneCount(src))),
			fmt.Sprintf("%.1f", mb/ct.Seconds()), fmt.Sprintf("%.1f", mb/dt.Seconds()), "",
		}
		rows.WriteString(strings.Join(fields, sep) + eol)
	}
	return printTable(rows.String(), tabwriter.AlignRight)
}

const (
	sep = "\t"
	eol = "\n"
)

func printTable(rows string, flags uint) error {
	tw := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', flags)
	if _, err := io.WriteString(tw, rows); err != nil {
		return err
	}
	return tw.Flush()
}
