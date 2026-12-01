package codec

import (
	"testing"
)

func letters(t testing.TB, s string) []uint8 {
	t.Helper()
	var out []uint8
	for _, r := range s {
		l := letterIndex(r)
		if l == 0 {
			t.Fatalf("%q is not a letter", r)
		}
		out = append(out, l)
	}
	return out
}

func template(t testing.TB, s string) []uint8 {
	t.Helper()
	var out []uint8
	for _, r := range s {
		if r >= '1' && r <= '4' {
			out = append(out, slotBase+uint8(r-'1'))
			continue
		}
		out = append(out, letters(t, string(r))...)
	}
	return out
}

func testLexicon(t testing.TB) *lexicon {
	t.Helper()
	var prefixes, suffixes, patterns [][]uint8
	for _, p := range []string{"", "ال", "و", "وال", "ب", "لل"} {
		prefixes = append(prefixes, letters(t, p))
	}
	for _, s := range []string{"", "ها", "ات", "ي", "هم"} {
		suffixes = append(suffixes, letters(t, s))
	}
	for _, p := range []string{"م1ا2ي3", "123", "1ا23", "م123ة", "م12ا3", "م1ا23", "1234", "مست123", "123ى"} {
		patterns = append(patterns, template(t, p))
	}
	var roots3 [][3]uint8
	for _, r := range []string{"شرع", "كتب", "درس", "علم", "شفى", "بنى"} {
		var a [3]uint8
		copy(a[:], letters(t, r))
		roots3 = append(roots3, a)
	}
	var roots4 [][4]uint8
	for _, r := range []string{"ترجم", "زلزل"} {
		var a [4]uint8
		copy(a[:], letters(t, r))
		roots4 = append(roots4, a)
	}
	lx, err := newLexicon(prefixes, suffixes, patterns, roots3, roots4)
	if err != nil {
		t.Fatalf("NewLexicon: %v", err)
	}
	return lx
}

func TestAnalyzeGenerateRoundTrip(t *testing.T) {
	lx := testLexicon(t)
	words := map[string]bool{
		"والمشاريع": true,
		"مدرستها":   true,
		"الكاتب":    true,
		"للمدرسة":   true,
		"ترجمها":    true,
		"بالزلزل":   false,
		"علماتي":    false,
		"المكاتب":   true,
		"كتبهم":     true,
		"مستشفيات":  true,
		"مستشفى":    true,
		"مدرسةها":   false,
		"ق":         false,
	}
	for w, analyzable := range words {
		word := letters(t, w)
		got := lx.Analyze(nil, word)
		if analyzable && len(got) == 0 {
			t.Errorf("%s: no analysis", w)
		}
		if !analyzable && len(got) != 0 {
			t.Errorf("%s: unexpected analyses %v", w, got)
		}
		for _, a := range got {
			if !lx.Valid(a) {
				t.Fatalf("%s: invalid analysis %+v", w, a)
			}
			if gen := lx.Generate(nil, a); string(gen) != string(word) {
				t.Errorf("%s: %+v generates %v", w, a, gen)
			}
		}
	}
}

func TestNewLexiconRejectsBadInput(t *testing.T) {
	empty := [][]uint8{{}}
	bad := [][][]uint8{
		{{slotBase, slotBase + 2, slotBase + 1}},
		{{slotBase, slotBase + 1}},
		{{slotBase, slotBase + 1, slotBase + 2, 99}},
		{make([]uint8, maxStem+1)},
	}
	for i, patterns := range bad {
		if _, err := newLexicon(empty, empty, patterns, nil, nil); err == nil {
			t.Errorf("case %d: expected error", i)
		}
	}
	if _, err := newLexicon([][]uint8{{1}}, empty, nil, nil, nil); err == nil {
		t.Errorf("non-empty first prefix accepted")
	}
}

func BenchmarkAnalyze(b *testing.B) {
	lx := testLexicon(b)
	word := letters(b, "والمشاريع")
	var buf []analysis
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		buf = lx.Analyze(buf[:0], word)
	}
}

func TestAppendUTF8MatchesGenerate(t *testing.T) {
	lx := testLexicon(t)
	for _, w := range []string{"والمشاريع", "مدرستها", "الكاتب", "للمدرسة", "ترجمها", "المكاتب", "كتبهم", "مستشفيات", "مستشفى"} {
		for _, a := range lx.Analyze(nil, letters(t, w)) {
			want := string(appendLetters(nil, lx.Generate(nil, a)))
			if got := string(lx.AppendUTF8(nil, a)); got != want || got != w {
				t.Fatalf("%s: AppendUTF8 %q, Generate %q", w, got, want)
			}
		}
	}
}
