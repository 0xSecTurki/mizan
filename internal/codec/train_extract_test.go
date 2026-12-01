package codec

import (
	"bufio"
	"compress/bzip2"
	"encoding/binary"
	"encoding/xml"
	"flag"
	"fmt"
	"hash/fnv"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"unicode/utf8"
)

func runBootstrap(args []string) error {
	fs := flag.NewFlagSet("bootstrap", flag.ExitOnError)
	out := fs.String("out", "tables.bin", "output model path")
	if err := fs.Parse(args); err != nil {
		return err
	}
	b, err := bootstrapData().MarshalBinary()
	if err != nil {
		return err
	}
	return os.WriteFile(*out, b, 0o644)
}

func writeModel(path string, d *data) (int, error) {
	b, err := d.MarshalBinary()
	if err != nil {
		return 0, err
	}
	return len(b), os.WriteFile(path, b, 0o644)
}

func runExtract(args []string) error {
	fs := flag.NewFlagSet("extract", flag.ExitOnError)
	out := fs.String("out", "/corpus/clean", "output directory")
	minLen := fs.Int("min", 1200, "minimum cleaned document size in bytes")
	testMod := fs.Int("testmod", 20, "one document in testmod goes to the test split")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if err := os.MkdirAll(*out, 0o755); err != nil {
		return err
	}
	var wg sync.WaitGroup
	errs := make(chan error, fs.NArg())
	for _, path := range fs.Args() {
		wg.Add(1)
		go func(path string) {
			defer wg.Done()
			if err := extractDump(path, *out, *minLen, uint32(*testMod)); err != nil {
				errs <- fmt.Errorf("%s: %w", path, err)
			}
		}(path)
	}
	wg.Wait()
	close(errs)
	return <-errs
}

func sourceName(path string) string {
	base := filepath.Base(path)
	if i := strings.IndexByte(base, '-'); i > 0 {
		return base[:i]
	}
	return strings.TrimSuffix(base, filepath.Ext(base))
}

type page struct {
	Title    string `xml:"title"`
	NS       int    `xml:"ns"`
	Redirect *struct {
		Title string `xml:"title,attr"`
	} `xml:"redirect"`
	Text string `xml:"revision>text"`
}

func extractDump(path, outDir string, minLen int, testMod uint32) (err error) {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer closeInto(f, &err)
	var r io.Reader = bufio.NewReaderSize(f, 1<<20)
	if strings.HasSuffix(path, ".bz2") {
		r = bzip2.NewReader(r)
	}
	src := sourceName(path)
	train, err := newRecordWriter(filepath.Join(outDir, src+".train.rec"))
	if err != nil {
		return err
	}
	test, err := newRecordWriter(filepath.Join(outDir, src+".test.rec"))
	if err != nil {
		return err
	}
	seen := map[uint64]uint8{}
	dec := xml.NewDecoder(r)
	var pages, kept int
	var bytesOut int64
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		se, ok := tok.(xml.StartElement)
		if !ok || se.Name.Local != "page" {
			continue
		}
		var p page
		if err := dec.DecodeElement(&p, &se); err != nil {
			return err
		}
		pages++
		if p.NS != 0 || p.Redirect != nil {
			continue
		}
		text := cleanWikitext(p.Text, seen)
		if len(text) < minLen {
			continue
		}
		h := fnv.New32a()
		h.Write([]byte(p.Title))
		w := train
		if h.Sum32()%testMod == 0 {
			w = test
		}
		if err := w.write([]byte(text)); err != nil {
			return err
		}
		kept++
		bytesOut += int64(len(text))
	}
	if err := train.close(); err != nil {
		return err
	}
	if err := test.close(); err != nil {
		return err
	}
	fmt.Printf("%s: %d pages, %d documents, %.1f MB clean text\n", src, pages, kept, float64(bytesOut)/1e6)
	return nil
}

type recordWriter struct {
	f *os.File
	w *bufio.Writer
}

func newRecordWriter(path string) (*recordWriter, error) {
	f, err := os.Create(path)
	if err != nil {
		return nil, err
	}
	return &recordWriter{f: f, w: bufio.NewWriterSize(f, 1<<20)}, nil
}

func (rw *recordWriter) write(b []byte) error {
	var hdr [binary.MaxVarintLen64]byte
	n := binary.PutUvarint(hdr[:], uint64(len(b)))
	if _, err := rw.w.Write(hdr[:n]); err != nil {
		return err
	}
	_, err := rw.w.Write(b)
	return err
}

func (rw *recordWriter) close() error {
	if err := rw.w.Flush(); err != nil {
		return err
	}
	return rw.f.Close()
}

func readRecords(path string, fn func([]byte) bool) (err error) {
	f, err := os.Open(path)
	if err != nil {
		return err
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
		if cap(buf) < int(n) {
			buf = make([]byte, n)
		}
		buf = buf[:n]
		if _, err := io.ReadFull(r, buf); err != nil {
			return err
		}
		if !fn(buf) {
			return nil
		}
	}
}

var (
	reComment   = regexp.MustCompile(`(?s)<!--.*?-->`)
	reRefPair   = regexp.MustCompile(`(?is)<ref[^>/]*>.*?</ref\s*>`)
	reRefSingle = regexp.MustCompile(`(?i)<ref[^>]*/>`)
	reDropTag   = regexp.MustCompile(`(?is)<(math|gallery|score|syntaxhighlight|source|timeline|graph|mapframe|templatedata|chem|ce|imagemap|poem)[^>]*>.*?</(math|gallery|score|syntaxhighlight|source|timeline|graph|mapframe|templatedata|chem|ce|imagemap|poem)\s*>`)
	reTag       = regexp.MustCompile(`</?[a-zA-Z][^>]*>`)
	reExtLink   = regexp.MustCompile(`\[(?:https?:)?//[^\s\]]+\s*([^\]]*)\]`)
	reHeading   = regexp.MustCompile(`(?m)^=+\s*(.*?)\s*=+\s*$`)
	reQuotes    = regexp.MustCompile(`'{2,}`)
	reListMark  = regexp.MustCompile(`(?m)^[*#:;]+\s*`)
	reSpaces    = regexp.MustCompile(`[ \t\x{00A0}]{2,}`)
	reMagic     = regexp.MustCompile(`__[A-Z_]+__`)
	entities    = strings.NewReplacer("&nbsp;", string(rune(0x00A0)), "&amp;", "&", "&lt;", "<", "&gt;", ">", "&quot;", "\"", "&ndash;", string(rune(0x2013)), "&mdash;", string(rune(0x2014)), "&#39;", "'", "&rlm;", string(rune(0x200F)), "&lrm;", string(rune(0x200E)), "&zwnj;", string(rune(0x200C)))
	dropLinkNS  = []string{"file:", "image:", "category:", "ملف:", "صورة:", "تصنيف:", "ميديا:", "media:", "وب:", "wp:"}
)

func cleanWikitext(s string, seen map[uint64]uint8) string {
	s = reComment.ReplaceAllString(s, "")
	s = reRefPair.ReplaceAllString(s, "")
	s = reRefSingle.ReplaceAllString(s, "")
	s = reDropTag.ReplaceAllString(s, "")
	s = stripNested(s, "{{", "}}")
	s = stripNested(s, "{|", "|}")
	s = resolveLinks(s)
	s = reExtLink.ReplaceAllString(s, "$1")
	s = reTag.ReplaceAllString(s, "")
	s = entities.Replace(s)
	s = reHeading.ReplaceAllString(s, "$1")
	s = reQuotes.ReplaceAllString(s, "")
	s = reListMark.ReplaceAllString(s, "")
	s = reMagic.ReplaceAllString(s, "")
	s = reSpaces.ReplaceAllString(s, " ")

	var b strings.Builder
	for _, line := range strings.Split(s, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.ContainsAny(line[:1], "|!{}[]<") || !hasArabic(line) {
			continue
		}
		h := fnv.New64a()
		h.Write([]byte(line))
		k := h.Sum64()
		if seen[k] >= 3 {
			continue
		}
		seen[k]++
		b.WriteString(line)
		b.WriteByte('\n')
	}
	return b.String()
}

func hasArabic(s string) bool {
	n := 0
	for _, r := range s {
		if r >= 0x0621 && r <= 0x064A {
			n++
			if n >= 3 {
				return true
			}
		}
	}
	return false
}

func stripNested(s, open, close string) string {
	if !strings.Contains(s, open) {
		return s
	}
	var b strings.Builder
	depth := 0
	for i := 0; i < len(s); {
		switch {
		case strings.HasPrefix(s[i:], open):
			depth++
			i += len(open)
		case depth > 0 && strings.HasPrefix(s[i:], close):
			depth--
			i += len(close)
		default:
			if depth == 0 {
				b.WriteByte(s[i])
			}
			i++
		}
	}
	return b.String()
}

func resolveLinks(s string) string {
	var b strings.Builder
	for {
		i := strings.Index(s, "[[")
		if i < 0 {
			b.WriteString(s)
			return b.String()
		}
		b.WriteString(s[:i])
		depth, j := 0, i
		for j < len(s) {
			if strings.HasPrefix(s[j:], "[[") {
				depth++
				j += 2
			} else if strings.HasPrefix(s[j:], "]]") {
				depth--
				j += 2
				if depth == 0 {
					break
				}
			} else {
				_, size := utf8.DecodeRuneInString(s[j:])
				j += size
			}
		}
		inner := s[i+2 : max(i+2, j-2)]
		s = s[j:]
		lower := strings.ToLower(inner)
		drop := false
		for _, ns := range dropLinkNS {
			if strings.HasPrefix(lower, ns) || strings.HasPrefix(lower, ":"+ns) {
				drop = true
				break
			}
		}
		if drop || strings.Contains(inner, "[[") {
			continue
		}
		if k := strings.LastIndexByte(inner, '|'); k >= 0 {
			inner = inner[k+1:]
		}
		b.WriteString(inner)
	}
}

func closeInto(c io.Closer, err *error) {
	if cerr := c.Close(); *err == nil {
		*err = cerr
	}
}
