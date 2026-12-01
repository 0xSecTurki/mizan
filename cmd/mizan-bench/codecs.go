package main

import (
	"bytes"
	"compress/gzip"
	"compress/zlib"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/0xSecTurki/mizan"
)

type result struct {
	codec   string
	bytes   int
	compMBs float64
	decMBs  float64
	note    string
}

func runMizan(d *dataset) (result, error) {
	r := result{codec: "mizan"}
	comp := make([][]byte, len(d.records))
	t0 := time.Now()
	for i, rec := range d.records {
		comp[i] = mizan.Compress(rec)
	}
	ct := time.Since(t0)
	var back []byte
	t0 = time.Now()
	for i, c := range comp {
		var err error
		if back, err = mizan.AppendDecompress(back[:0], c); err != nil {
			return r, fmt.Errorf("%s record %d: %v", d.name, i, err)
		}
	}
	dt := time.Since(t0)
	for i, rec := range d.records {
		back, err := mizan.Decompress(comp[i])
		if err != nil || !bytes.Equal(back, rec) {
			return r, fmt.Errorf("%s record %d: round trip failed: %v", d.name, i, err)
		}
		r.bytes += len(comp[i])
	}
	mb := float64(d.bytes()) / 1e6
	r.compMBs, r.decMBs = mb/ct.Seconds(), mb/dt.Seconds()
	return r, nil
}

func runStdlib(d *dataset, name string) (result, error) {
	r := result{codec: name}
	var buf bytes.Buffer
	zw, _ := zlib.NewWriterLevel(&buf, zlib.BestCompression)
	gw, _ := gzip.NewWriterLevel(&buf, gzip.BestCompression)
	var ct time.Duration
	for _, rec := range d.records {
		buf.Reset()
		t0 := time.Now()
		var w io.WriteCloser = zw
		if name == "gzip -9" {
			gw.Reset(&buf)
			w = gw
		} else {
			zw.Reset(&buf)
		}
		if _, err := w.Write(rec); err != nil {
			return r, err
		}
		if err := w.Close(); err != nil {
			return r, err
		}
		ct += time.Since(t0)
		r.bytes += buf.Len()
	}
	r.compMBs = float64(d.bytes()) / 1e6 / ct.Seconds()
	r.note = "Go standard library"
	return r, nil
}

type cliCodec struct {
	name string
	bin  string
	args []string
	ext  string
}

func cliCodecs(dict string) []cliCodec {
	cs := []cliCodec{
		{"brotli -q 11", "brotli", []string{"-q", "11", "-k", "-f"}, ".br"},
		{"zstd -19", "zstd", []string{"-19", "-q", "-k", "-f", "--no-check"}, ".zst"},
		{"lzma -9", "xz", []string{"--format=lzma", "-9", "-k", "-f", "-q"}, ".lzma"},
	}
	if dict != "" {
		cs = append(cs, cliCodec{"zstd -19, 100 KB dictionary", "zstd",
			[]string{"-19", "-q", "-k", "-f", "--no-check", "--no-dictID", "-D", dict}, ".dzst"})
	}
	return cs
}

func (c cliCodec) available() bool {
	_, err := exec.LookPath(c.bin)
	return err == nil
}

func writeRecordFiles(dir string, d *dataset) ([]string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	files := make([]string, len(d.records))
	for i, rec := range d.records {
		files[i] = filepath.Join(dir, strconv.Itoa(i)+".txt")
		if err := os.WriteFile(files[i], rec, 0o644); err != nil {
			return nil, err
		}
	}
	return files, nil
}

func (c cliCodec) run(files []string) (result, error) {
	r := result{codec: c.name, note: "reference CLI"}
	outDir := ""
	if c.ext == ".dzst" {
		outDir = filepath.Join(filepath.Dir(files[0]), "dict")
		if err := os.MkdirAll(outDir, 0o755); err != nil {
			return r, err
		}
	}
	const batch = 500
	t0 := time.Now()
	for lo := 0; lo < len(files); lo += batch {
		args := append([]string{}, c.args...)
		if outDir != "" {
			args = append(args, "--output-dir-flat", outDir)
		}
		args = append(args, files[lo:min(lo+batch, len(files))]...)
		if out, err := exec.Command(c.bin, args...).CombinedOutput(); err != nil {
			return r, fmt.Errorf("%s: %v: %s", c.name, err, out)
		}
	}
	elapsed := time.Since(t0)
	var in int
	for _, f := range files {
		out := f + c.ext
		if outDir != "" {
			out = filepath.Join(outDir, filepath.Base(f)+".zst")
		}
		st, err := os.Stat(out)
		if err != nil {
			return r, err
		}
		r.bytes += int(st.Size())
		if src, err := os.Stat(f); err == nil {
			in += int(src.Size())
		}
	}
	if in/len(files) >= 1<<20 {
		r.compMBs = float64(in) / 1e6 / elapsed.Seconds()
	}
	return r, nil
}

func trainZstdDict(dir string, samples [][]byte) (string, error) {
	sd := filepath.Join(dir, "samples")
	if err := os.MkdirAll(sd, 0o755); err != nil {
		return "", err
	}
	for i, s := range samples {
		if err := os.WriteFile(filepath.Join(sd, strconv.Itoa(i)), s, 0o644); err != nil {
			return "", err
		}
	}
	dict := filepath.Join(dir, "arabic.zdict")
	cmd := exec.Command("zstd", "--train", "-r", sd, "--maxdict=102400", "-q", "-f", "-o", dict)
	if out, err := cmd.CombinedOutput(); err != nil {
		return "", fmt.Errorf("zstd --train: %v: %s", err, strings.TrimSpace(string(out)))
	}
	return dict, nil
}
