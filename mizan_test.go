package mizan

import (
	"bytes"
	"errors"
	"math/rand"
	"os"
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"
)

func loadSamples(t testing.TB) [][]byte {
	t.Helper()
	samples := [][]byte{
		nil,
		[]byte("a"),
		[]byte("ب"),
		[]byte("   "),
		[]byte("\n\n\t"),
		[]byte("مرحبا"),
		[]byte("السلام عليكم ورحمة الله وبركاته"),
		[]byte("بِسْمِ اللَّهِ الرَّحْمَٰنِ الرَّحِيمِ"),
		[]byte("ًٌٍ تشكيل في البداية ونهاية مشكلةٌ"),
		[]byte("الســـلام عليكـــم"),
		[]byte("رقم 007 و ٠٠٤٢ و ۱۲۳ و 12345678901234567890123"),
		[]byte("emoji 🚀🔥 و رموز ™ © ≠ ∑ 中文"),
		[]byte("Plain English text without Arabic letters at all."),
		[]byte("پژوهش گروه ڤيديو ڨ"),
		[]byte("  مسافات   متعددة  \r\n وأسطر  "),
		{0xff, 0xfe, 0x00, 0xd8},
		[]byte("\xd8"),
		[]byte(strings.Repeat("ا", 3000)),
		[]byte(strings.Repeat("كتب الكاتب كتابا في المكتبة. ", 200)),
	}
	for _, name := range []string{"testdata/article.txt", "testdata/chat.txt"} {
		b, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		samples = append(samples, b)
		samples = append(samples, bytes.Split(b, []byte("\n"))...)
	}
	return samples
}

func TestReady(t *testing.T) {
	if err := Ready(); err != nil {
		t.Fatalf("embedded model failed to load: %v", err)
	}
	t.Logf("embedded tables: %d bytes", TablesSize())
	if TablesSize() > 250*1024 {
		t.Errorf("tables exceed 250 KiB budget: %d", TablesSize())
	}
}

func TestRoundTrip(t *testing.T) {
	for i, s := range loadSamples(t) {
		c := Compress(s)
		if len(c) > len(s)+1 {
			t.Errorf("sample %d expanded: %d -> %d", i, len(s), len(c))
		}
		d, err := Decompress(c)
		if err != nil {
			t.Fatalf("sample %d (%q): %v", i, truncate(s), err)
		}
		if !bytes.Equal(d, s) {
			t.Fatalf("sample %d mismatch:\n got %q\nwant %q", i, truncate(d), truncate(s))
		}
	}
}

func TestAppendVariantsPreservePrefix(t *testing.T) {
	src := []byte("نص قصير للتجربة مع بادئة موجودة مسبقا")
	prefix := []byte("PREFIX")
	c := AppendCompress(append([]byte(nil), prefix...), src)
	if !bytes.HasPrefix(c, prefix) {
		t.Fatal("AppendCompress clobbered dst")
	}
	d, err := AppendDecompress(append([]byte(nil), prefix...), c[len(prefix):])
	if err != nil || !bytes.Equal(d, append(prefix, src...)) {
		t.Fatalf("AppendDecompress: %q %v", d, err)
	}
	bad, err := AppendDecompress(prefix, []byte{0x01, 0x02})
	if err == nil || !bytes.Equal(bad, prefix) {
		t.Fatalf("error path must return dst unchanged: %q %v", bad, err)
	}
}

func TestHeader(t *testing.T) {
	if c := Compress(nil); len(c) != 1 || c[0]&0x20 == 0 {
		t.Fatalf("empty input: % x", c)
	}
	c := Compress([]byte("\xff\xfe"))
	if c[0]&0x20 == 0 || !bytes.Equal(c[1:], []byte("\xff\xfe")) {
		t.Fatalf("invalid UTF-8 must be bypassed: % x", c)
	}
	for _, hdr := range []byte{0x01, 0x21, 0x23, 0x83} {
		if _, err := Decompress([]byte{hdr, 0}); !errors.Is(err, ErrUnsupportedVersion) {
			t.Fatalf("header %#x: %v", hdr, err)
		}
	}
	if _, err := Decompress(nil); !errors.Is(err, ErrCorruptedStream) {
		t.Fatalf("empty stream: %v", err)
	}
}

func TestCorruptionNeverPanics(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	for _, s := range loadSamples(t) {
		c := Compress(s)
		for cut := 0; cut < len(c); cut++ {
			_, _ = Decompress(c[:cut])
		}
		for trial := 0; trial < 50 && len(c) > 0; trial++ {
			m := append([]byte(nil), c...)
			m[rng.Intn(len(m))] ^= byte(1 << rng.Intn(8))
			if d, err := Decompress(m); err == nil && m[0]&0x20 == 0 && !utf8.Valid(d) {
				t.Fatalf("corrupt coded stream decoded to invalid UTF-8")
			}
		}
	}
}

func TestRandomText(t *testing.T) {
	rng := rand.New(rand.NewSource(2))
	pool := []rune("ابتثجحخدذرزسشصضطظعغفقكلمنهويءآأؤإئةى ـ،؟.!0123456789٠١٢٣ abcXYZ\n\t🙂ًٌٍَُِّْٰ")
	for trial := 0; trial < 400; trial++ {
		var b []byte
		for n := rng.Intn(2500); n > 0; n-- {
			b = utf8.AppendRune(b, pool[rng.Intn(len(pool))])
		}
		d, err := Decompress(Compress(b))
		if err != nil || !bytes.Equal(d, b) {
			t.Fatalf("trial %d: round trip failed (%v)", trial, err)
		}
	}
}

func FuzzRoundTrip(f *testing.F) {
	for _, s := range loadSamples(f) {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, src []byte) {
		c := Compress(src)
		if len(c) > len(src)+1 {
			t.Fatalf("expanded %d -> %d", len(src), len(c))
		}
		d, err := Decompress(c)
		if err != nil {
			t.Fatalf("decompress: %v", err)
		}
		if !bytes.Equal(d, src) {
			t.Fatalf("mismatch")
		}
	})
}

func FuzzDecompress(f *testing.F) {
	for _, s := range loadSamples(f) {
		f.Add(Compress(s))
	}
	f.Fuzz(func(t *testing.T, src []byte) {
		_, _ = Decompress(src)
	})
}

func truncate(b []byte) string {
	if len(b) > 120 {
		return string(b[:120]) + "..."
	}
	return string(b)
}

func benchInputs(b *testing.B) (micro, stream []byte) {
	b.Helper()
	chat, err := os.ReadFile("testdata/chat.txt")
	if err != nil {
		b.Fatal(err)
	}
	article, err := os.ReadFile("testdata/article.txt")
	if err != nil {
		b.Fatal(err)
	}
	return bytes.SplitN(chat, []byte("\n"), 2)[0], article
}

func benchCompress(b *testing.B, src []byte) {
	dst := make([]byte, 0, len(src)+16)
	b.SetBytes(int64(len(src)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		dst = AppendCompress(dst[:0], src)
	}
}

func benchDecompress(b *testing.B, src []byte) {
	comp := Compress(src)
	dst := make([]byte, 0, len(src))
	b.SetBytes(int64(len(src)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		var err error
		if dst, err = AppendDecompress(dst[:0], comp); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkCompressMicro(b *testing.B)    { m, _ := benchInputs(b); benchCompress(b, m) }
func BenchmarkDecompressMicro(b *testing.B)  { m, _ := benchInputs(b); benchDecompress(b, m) }
func BenchmarkCompressStream(b *testing.B)   { _, s := benchInputs(b); benchCompress(b, s) }
func BenchmarkDecompressStream(b *testing.B) { _, s := benchInputs(b); benchDecompress(b, s) }

// BenchmarkFile measures a file named by MIZAN_BENCH_FILE, for profiling
// on real corpora.
func BenchmarkFile(b *testing.B) {
	name := os.Getenv("MIZAN_BENCH_FILE")
	if name == "" {
		b.Skip("MIZAN_BENCH_FILE not set")
	}
	src, err := os.ReadFile(name)
	if err != nil {
		b.Fatal(err)
	}
	b.Run("compress", func(b *testing.B) { benchCompress(b, src) })
	b.Run("decompress", func(b *testing.B) { benchDecompress(b, src) })
}

// TestDeterministic checks that output does not depend on the state that
// pooled encoders carry between calls.
func TestDeterministic(t *testing.T) {
	samples := loadSamples(t)
	first := make([][]byte, len(samples))
	reports := make([]Report, len(samples))
	for i, s := range samples {
		first[i] = Compress(s)
		reports[i], _ = Inspect(s)
	}
	for round := 0; round < 3; round++ {
		for i := len(samples) - 1; i >= 0; i-- {
			if got := Compress(samples[i]); !bytes.Equal(got, first[i]) {
				t.Fatalf("round %d sample %d: output changed between calls", round, i)
			}
			if r, _ := Inspect(samples[i]); !reflect.DeepEqual(r, reports[i]) {
				t.Fatalf("round %d sample %d: report changed: diacritic bits %.2f vs %.2f", round, i, r.DiacriticBits, reports[i].DiacriticBits)
			}
		}
	}
}

func TestConcurrentUse(t *testing.T) {
	samples := loadSamples(t)
	want := make([][]byte, len(samples))
	for i, s := range samples {
		want[i] = Compress(s)
	}
	errs := make(chan string, 16)
	done := make(chan struct{})
	for g := 0; g < 8; g++ {
		go func(g int) {
			defer func() { done <- struct{}{} }()
			for round := 0; round < 20; round++ {
				i := (g*7 + round) % len(samples)
				c := Compress(samples[i])
				if !bytes.Equal(c, want[i]) {
					errs <- "compressed output differs under concurrency"
					return
				}
				d, err := Decompress(c)
				if err != nil || !bytes.Equal(d, samples[i]) {
					errs <- "round trip failed under concurrency"
					return
				}
			}
		}(g)
	}
	for g := 0; g < 8; g++ {
		<-done
	}
	close(errs)
	for e := range errs {
		t.Fatal(e)
	}
}
