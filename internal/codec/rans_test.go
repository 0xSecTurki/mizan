package codec

import (
	"fmt"
	"math"
	"math/rand"
	"testing"
)

func randomTable(t *testing.T, rng *rand.Rand, n int, skew float64) (table, []float64) {
	t.Helper()
	counts := make([]float64, n)
	for i := range counts {
		counts[i] = math.Pow(float64(i+1), -skew) * (0.5 + rng.Float64())
	}
	tab, err := newTable(normalize(counts))
	if err != nil {
		t.Fatalf("NewTable: %v", err)
	}
	return tab, counts
}

func TestNewTableRejectsInvalid(t *testing.T) {
	cases := [][]uint16{
		nil,
		{probScale - 1},
		{probScale, 0},
		{probScale/2 + 1, probScale / 2},
		make([]uint16, maxSymbols+1),
	}
	for i, freq := range cases {
		if _, err := newTable(freq); err == nil {
			t.Errorf("case %d: expected error", i)
		}
	}
}

func TestNormalize(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	for trial := 0; trial < 200; trial++ {
		n := 1 + rng.Intn(maxSymbols)
		counts := make([]float64, n)
		for i := range counts {
			if rng.Intn(3) > 0 {
				counts[i] = float64(rng.Intn(100000))
			}
		}
		freq := normalize(counts)
		sum := 0
		for _, f := range freq {
			if f == 0 {
				t.Fatalf("zero frequency")
			}
			sum += int(f)
		}
		if sum != probScale {
			t.Fatalf("sum %d", sum)
		}
	}
}

func TestRansRoundTrip(t *testing.T) {
	rng := rand.New(rand.NewSource(2))
	for trial := 0; trial < 300; trial++ {
		ntab := 1 + rng.Intn(4)
		tabs := make([]table, ntab)
		for i := range tabs {
			tabs[i], _ = randomTable(t, rng, 1+rng.Intn(maxSymbols), rng.Float64()*2)
		}
		count := rng.Intn(2000)
		type step struct{ tab, sym int }
		steps := make([]step, count)
		var enc ransEncoder
		for i := range steps {
			ti := rng.Intn(ntab)
			steps[i] = step{ti, rng.Intn(tabs[ti].Len())}
			enc.Put(&tabs[ti], steps[i].sym)
		}
		lanes := 1 + trial%2
		stash := rng.Uint64() & (1<<(stashBits*uint(lanes)) - 1)
		stream := enc.Finish([]byte{0xAA}, stash, lanes)
		if stream[0] != 0xAA {
			t.Fatalf("prefix overwritten")
		}
		var dec ransDecoder
		if !dec.Init(stream[1:], lanes) {
			t.Fatalf("init failed")
		}
		for i, st := range steps {
			if got := dec.Get(&tabs[st.tab]); got != st.sym {
				t.Fatalf("trial %d step %d: got %d want %d", trial, i, got, st.sym)
			}
		}
		got, ok := dec.Stash()
		if !ok || got != stash {
			t.Fatalf("stash mismatch: %x %v want %x", got, ok, stash)
		}
		if dec.Pos() != len(stream)-1 {
			t.Fatalf("consumed %d of %d", dec.Pos(), len(stream)-1)
		}
	}
}

func TestCompressionEfficiency(t *testing.T) {
	rng := rand.New(rand.NewSource(3))
	tab, _ := randomTable(t, rng, 64, 1.1)
	var enc ransEncoder
	var ideal float64
	const n = 200000
	for i := 0; i < n; i++ {
		y := rng.Intn(probScale)
		s := 0
		for int(tab.cum[s+1]) <= y {
			s++
		}
		enc.Put(&tab, s)
		ideal += tab.CostBits(s)
	}
	got := float64(len(enc.Finish(nil, 0, 1)) * 8)
	if overhead := got/ideal - 1; overhead > 0.001 {
		t.Fatalf("coding overhead %.5f exceeds 0.1%%", overhead)
	}
}

func TestDecoderNeverPanicsOnGarbage(t *testing.T) {
	rng := rand.New(rand.NewSource(4))
	tab, _ := randomTable(t, rng, 200, 0.5)
	for trial := 0; trial < 2000; trial++ {
		buf := make([]byte, rng.Intn(16))
		rng.Read(buf)
		var dec ransDecoder
		dec.Init(buf, 1+trial%2)
		for i := 0; i < 100; i++ {
			if s := dec.Get(&tab); s < 0 || s >= tab.Len() {
				t.Fatalf("symbol out of range: %d", s)
			}
		}
		dec.Stash()
	}
}

func TestBitChannel(t *testing.T) {
	rng := rand.New(rand.NewSource(5))
	for trial := 0; trial < 500; trial++ {
		type field struct {
			v uint64
			n uint
		}
		fields := make([]field, rng.Intn(60))
		lanes := 1 + trial%2
		var w bitWriter
		w.Reset(lanes)
		for i := range fields {
			n := uint(rng.Intn(65))
			v := rng.Uint64()
			if n < 64 {
				v &= 1<<n - 1
			}
			fields[i] = field{v, n}
			w.Write64(v, n)
		}
		tail := w.AppendTail(nil)
		var r bitReader
		r.Init(w.Stash(), w.StashCap(), tail)
		for i, f := range fields {
			if got := r.Read64(f.n); got != f.v {
				t.Fatalf("trial %d field %d: got %x want %x (n=%d)", trial, i, got, f.v, f.n)
			}
		}
		if !r.Finish() {
			t.Fatalf("trial %d: Finish reported leftover data", trial)
		}
		if len(tail) > 0 {
			var short bitReader
			short.Init(w.Stash(), w.StashCap(), tail[:len(tail)-1])
			for _, f := range fields {
				short.Read64(f.n)
			}
			if short.Finish() {
				t.Fatalf("trial %d: truncated tail accepted", trial)
			}
		}
	}
}

func TestBinarizer(t *testing.T) {
	for _, b := range []binarizer{{0, 0}, {4, 0}, {4, 2}, {3, 1}, {6, 3}} {
		limit := uint64(1) << 20
		nsym := b.Symbols(limit)
		prev := -1
		for v := uint32(0); v < uint32(limit); v += 1 + v/97 {
			sym, extra, n := b.Split(v)
			if sym >= nsym || sym < prev {
				t.Fatalf("%+v: v=%d sym=%d nsym=%d prev=%d", b, v, sym, nsym, prev)
			}
			prev = sym
			base, bn := b.Base(sym)
			if bn != n || base+extra != v {
				t.Fatalf("%+v: v=%d base=%d extra=%d n=%d bn=%d", b, v, base, extra, n, bn)
			}
		}
		if sym, _, _ := b.Split(math.MaxUint32); sym != b.Symbols(1<<32)-1 {
			t.Fatalf("%+v: max symbol %d, alphabet %d", b, sym, b.Symbols(1<<32))
		}
	}
}

func BenchmarkDecode(b *testing.B) {
	rng := rand.New(rand.NewSource(6))
	counts := make([]float64, 48)
	for i := range counts {
		counts[i] = math.Pow(float64(i+1), -1.2)
	}
	tab, _ := newTable(normalize(counts))
	tabs := [2]table{tab, tab}
	var enc ransEncoder
	const n = 1 << 16
	for i := 0; i < n; i++ {
		y := rng.Intn(probScale)
		s := 0
		for int(tab.cum[s+1]) <= y {
			s++
		}
		enc.Put(&tab, s)
	}
	for lanes := 1; lanes <= maxLanes; lanes++ {
		stream := enc.Finish(nil, 0, lanes)
		b.Run(fmt.Sprintf("lanes=%d", lanes), func(b *testing.B) {
			b.SetBytes(n)
			for i := 0; i < b.N; i++ {
				var dec ransDecoder
				dec.Init(stream, lanes)
				t := &tabs[0]
				for j := 0; j < n; j++ {
					t = &tabs[dec.Get(t)&1]
				}
			}
		})
	}
}

func TestGetByteMatchesUniformTable(t *testing.T) {
	rng := rand.New(rand.NewSource(8))
	var enc ransEncoder
	want := make([]byte, 5000)
	rng.Read(want)
	for _, b := range want {
		enc.Put(uniformTable(8), int(b))
	}
	stream := enc.Finish(nil, 0, 2)
	var dec ransDecoder
	dec.Init(stream, 2)
	for i, b := range want {
		if got := dec.GetByte(); got != b {
			t.Fatalf("byte %d: got %d want %d", i, got, b)
		}
	}
	if _, ok := dec.Stash(); !ok || dec.Pos() != len(stream) {
		t.Fatal("stream not consumed exactly")
	}
}
