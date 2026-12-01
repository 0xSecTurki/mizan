package codec

import (
	"bytes"
	"math/rand"
	"testing"
	"unicode/utf8"
)

var samples = []string{
	"",
	" ",
	"   ",
	"بسم الله الرحمن الرحيم",
	"بِسْمِ اللَّهِ الرَّحْمَٰنِ الرَّحِيمِ",
	"ًٌٍ في البداية",
	"مرحباً،  كيف حالك؟\nأنا بخير 123 و ٤٥٦ و ۷۸۹!",
	"الســـلام عليكم ورحمة الله",
	"Order #A12 shipped to الرياض via https://example.com/track?id=0042 🚚",
	"\t\r\n x  y ",
	"00000000000000000000000000123",
	"پژوهش گروه ڤيديو",
}

func TestMarksRoundTrip(t *testing.T) {
	for _, s := range samples {
		base, marks, clusters := splitMarks(nil, nil, nil, []byte(s))
		if hasMarks(base) {
			t.Fatalf("%q: marks left in base", s)
		}
		if hasMarks([]byte(s)) != (len(clusters) > 0) {
			t.Fatalf("%q: HasMarks disagrees with SplitMarks", s)
		}
		got, ok := mergeMarks(nil, base, marks, clusters)
		if !ok || string(got) != s {
			t.Fatalf("%q: merge gave %q ok=%v", s, got, ok)
		}
	}
}

func rebuild(text []byte, units []unit) []byte {
	var out []byte
	for _, u := range units {
		if u.Gap {
			out = append(out, ' ')
		}
		out = append(out, text[u.Start:u.End]...)
	}
	return out
}

func TestSegmentRebuilds(t *testing.T) {
	for _, s := range samples {
		base, _, _ := splitMarks(nil, nil, nil, []byte(s))
		units := segment(nil, base)
		if got := rebuild(base, units); !bytes.Equal(got, base) {
			t.Fatalf("%q: rebuilt %q", base, got)
		}
		for _, u := range units {
			if u.Kind == unitDigits {
				v, n := digitValue(base[u.Start:u.End])
				if again := appendDigits(nil, u.Sys, v, n); !bytes.Equal(again, base[u.Start:u.End]) {
					t.Fatalf("digits %q -> %q", base[u.Start:u.End], again)
				}
			}
		}
	}
}

func TestSegmentKinds(t *testing.T) {
	units := segment(nil, []byte("كتب  abc 12،x"))
	want := []struct {
		kind unitKind
		gap  bool
		text string
	}{
		{unitWord, false, "كتب"},
		{unitOther, false, " "},
		{unitLatin, true, "abc"},
		{unitDigits, true, "12"},
		{unitOther, false, "،"},
		{unitLatin, false, "x"},
	}
	text := "كتب  abc 12،x"
	if len(units) != len(want) {
		t.Fatalf("got %d units", len(units))
	}
	for i, w := range want {
		u := units[i]
		if u.Kind != w.kind || u.Gap != w.gap || text[u.Start:u.End] != w.text {
			t.Fatalf("unit %d: %+v %q", i, u, text[u.Start:u.End])
		}
	}
}

func FuzzPreprocess(f *testing.F) {
	for _, s := range samples {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, src []byte) {
		if !utf8.Valid(src) {
			return
		}
		base, marks, clusters := splitMarks(nil, nil, nil, src)
		got, ok := mergeMarks(nil, base, marks, clusters)
		if !ok || !bytes.Equal(got, src) {
			t.Fatalf("marks round trip failed")
		}
		if again := rebuild(base, segment(nil, base)); !bytes.Equal(again, base) {
			t.Fatalf("segment round trip failed")
		}
	})
}

func TestRandomRuneSoup(t *testing.T) {
	rng := rand.New(rand.NewSource(7))
	pool := []rune{' ', ' ', '\n', 'a', 'Z', '5', 0x0661, 0x06F3, 'ب', 'ة', 'ـ', 0x064E, 0x0651, 0x0670, 0x06D6, '،', '😀', 0x200C}
	for trial := 0; trial < 3000; trial++ {
		var b []byte
		for i := rng.Intn(40); i > 0; i-- {
			b = utf8.AppendRune(b, pool[rng.Intn(len(pool))])
		}
		base, marks, clusters := splitMarks(nil, nil, nil, b)
		got, ok := mergeMarks(nil, base, marks, clusters)
		if !ok || !bytes.Equal(got, b) {
			t.Fatalf("%q: marks round trip failed", b)
		}
		if again := rebuild(base, segment(nil, base)); !bytes.Equal(again, base) {
			t.Fatalf("%q: segment round trip failed", base)
		}
	}
}

func TestAlphabetSizes(t *testing.T) {
	if len(markRunes) != numMarks {
		t.Fatalf("NumMarks = %d, table has %d", numMarks, len(markRunes))
	}
	if numLetters >= 64 {
		t.Fatalf("letters must fit in 6 bits, have %d", numLetters)
	}
	for i := uint8(1); int(i) <= numLetters; i++ {
		if letterIndex(letterRune(i)) != i || markIndex(letterRune(i)) != 0 {
			t.Fatalf("letter %d not bijective or overlaps marks", i)
		}
	}
	for i := uint8(1); i <= numMarks; i++ {
		if markIndex(markRune(i)) != i {
			t.Fatalf("mark %d not bijective", i)
		}
	}
}
