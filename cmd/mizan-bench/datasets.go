package main

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"math/rand"
	"os"
	"path/filepath"
	"unicode/utf8"
)

type dataset struct {
	name    string
	label   string
	records [][]byte
}

func (d *dataset) bytes() int {
	n := 0
	for _, r := range d.records {
		n += len(r)
	}
	return n
}

func (d *dataset) chars() int {
	n := 0
	for _, r := range d.records {
		n += utf8.RuneCount(r)
	}
	return n
}

var sources = []string{"arwiki", "arwikinews", "arwikibooks", "arzwiki"}

func buildDatasets(corpus string, scale float64) ([]*dataset, error) {
	var docs [][]byte
	for _, s := range sources {
		err := readRecords(filepath.Join(corpus, s+".test.rec"), func(b []byte) {
			if utf8.Valid(b) {
				docs = append(docs, bytes.Clone(b))
			}
		})
		if err != nil {
			return nil, err
		}
	}
	rng := rand.New(rand.NewSource(2026))
	rng.Shuffle(len(docs), func(i, j int) { docs[i], docs[j] = docs[j], docs[i] })

	count := func(n int) int { return max(1, int(float64(n)*scale)) }
	micro := &dataset{name: "micro", label: "Messages, 32-128 bytes"}
	short := &dataset{name: "short", label: "Short texts, 128-512 bytes"}
	medium := &dataset{name: "medium", label: "Articles, 4-32 KB"}
	large := &dataset{name: "large", label: "Documents, 1-2 MB"}

	next := 0
	for ; next < len(docs) && len(medium.records) < count(500); next++ {
		if doc := clip(docs[next], 32<<10); len(doc) >= 4<<10 {
			medium.records = append(medium.records, doc)
		}
	}
	for ; next < len(docs) && (len(micro.records) < count(10000) || len(short.records) < count(5000)); next++ {
		for _, line := range bytes.Split(docs[next], []byte{'\n'}) {
			for _, piece := range chunks(line, rng) {
				switch {
				case len(piece) >= 32 && len(piece) <= 128 && len(micro.records) < count(10000):
					micro.records = append(micro.records, piece)
				case len(piece) > 128 && len(piece) <= 512 && len(short.records) < count(5000):
					short.records = append(short.records, piece)
				}
			}
		}
	}
	var buf []byte
	target := func(i int) int { return int(float64((1<<20)+i*(110<<10)) * max(scale, 0.05)) }
	for ; next < len(docs) && len(large.records) < 10; next++ {
		buf = append(buf, docs[next]...)
		buf = append(buf, '\n')
		if len(buf) >= target(len(large.records)) {
			large.records = append(large.records, buf)
			buf = nil
		}
	}
	return []*dataset{micro, short, medium, large}, nil
}

func clip(doc []byte, limit int) []byte {
	if len(doc) <= limit {
		return doc
	}
	if i := bytes.LastIndexByte(doc[:limit], '\n'); i > 0 {
		return doc[:i+1]
	}
	return doc[:limit]
}

func chunks(line []byte, rng *rand.Rand) [][]byte {
	var out [][]byte
	for len(line) > 0 {
		n := 32 + rng.Intn(480)
		if n >= len(line) {
			out = append(out, line)
			break
		}
		cut := bytes.LastIndexByte(line[:n], ' ')
		if cut <= 0 {
			break
		}
		out = append(out, line[:cut])
		line = bytes.TrimLeft(line[cut:], " ")
	}
	return out
}

func trainingSamples(corpus string, limit int) ([][]byte, error) {
	rng := rand.New(rand.NewSource(7))
	var out [][]byte
	for _, s := range sources {
		quota := limit / len(sources)
		taken := 0
		err := readRecords(filepath.Join(corpus, s+".train.rec"), func(b []byte) {
			if taken >= quota {
				return
			}
			for _, line := range bytes.Split(b, []byte{'\n'}) {
				for _, piece := range chunks(line, rng) {
					if len(piece) >= 32 && taken < quota {
						out = append(out, bytes.Clone(piece))
						taken++
					}
				}
			}
		})
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

func readRecords(path string, fn func([]byte)) (err error) {
	f, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("%w (run the trainer's extract step first)", err)
	}
	defer closeInto(f, &err)
	r := bufio.NewReaderSize(f, 1<<20)
	var buf []byte
	for {
		n, err := binary.ReadUvarint(r)
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		if uint64(cap(buf)) < n {
			buf = make([]byte, n)
		}
		buf = buf[:n]
		if _, err := io.ReadFull(r, buf); err != nil {
			return err
		}
		fn(buf)
	}
}

func closeInto(c io.Closer, err *error) {
	if cerr := c.Close(); *err == nil {
		*err = cerr
	}
}
