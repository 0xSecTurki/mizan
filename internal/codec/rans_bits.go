package codec

type bitWriter struct {
	stash  uint64
	nstash uint
	cap    uint
	acc    uint64
	nacc   uint
	buf    []byte
}

func (w *bitWriter) Reset(lanes int) {
	*w = bitWriter{cap: stashBits * uint(lanes), buf: w.buf[:0]}
}

func (w *bitWriter) StashCap() int { return int(w.cap) }

func (w *bitWriter) Write(v uint32, n uint) {
	if n == 0 {
		return
	}
	v &= 1<<n - 1
	if w.nstash < w.cap {
		take := min(w.cap-w.nstash, n)
		w.stash = w.stash<<take | uint64(v>>(n-take))
		w.nstash += take
		n -= take
		v &= 1<<n - 1
	}
	w.acc = w.acc<<n | uint64(v)
	w.nacc += n
	for w.nacc >= 8 {
		w.nacc -= 8
		w.buf = append(w.buf, byte(w.acc>>w.nacc))
	}
}

func (w *bitWriter) Write64(v uint64, n uint) {
	if n > 32 {
		w.Write(uint32(v>>32), n-32)
		n = 32
	}
	w.Write(uint32(v), n)
}

func (w *bitWriter) Stash() uint64 { return w.stash << (w.cap - w.nstash) }

func (w *bitWriter) Bits() int { return int(w.nstash) + len(w.buf)*8 + int(w.nacc) }

func (w *bitWriter) AppendTail(dst []byte) []byte {
	dst = append(dst, w.buf...)
	if w.nacc > 0 {
		dst = append(dst, byte(w.acc<<(8-w.nacc)))
	}
	return dst
}

type bitReader struct {
	stash  uint64
	nstash uint
	src    []byte
	pos    int
	acc    uint64
	nacc   uint
	bad    bool
}

func (r *bitReader) Init(stash uint64, nstash int, tail []byte) {
	*r = bitReader{stash: stash, nstash: uint(nstash), src: tail}
}

func (r *bitReader) Read(n uint) uint32 {
	if n == 0 {
		return 0
	}
	var v uint32
	if r.nstash > 0 {
		take := min(r.nstash, n)
		r.nstash -= take
		v = uint32(r.stash>>r.nstash) & (1<<take - 1)
		n -= take
	}
	for r.nacc < n {
		var b byte
		if r.pos < len(r.src) {
			b = r.src[r.pos]
			r.pos++
		} else {
			r.bad = true
		}
		r.acc = r.acc<<8 | uint64(b)
		r.nacc += 8
	}
	r.nacc -= n
	return v<<n | uint32(r.acc>>r.nacc)&(1<<n-1)
}

func (r *bitReader) Read64(n uint) uint64 {
	if n > 32 {
		hi := uint64(r.Read(n - 32))
		return hi<<32 | uint64(r.Read(32))
	}
	return uint64(r.Read(n))
}

func (r *bitReader) Finish() bool {
	return !r.bad && r.pos == len(r.src) && r.nacc < 8 &&
		r.stash&(1<<r.nstash-1) == 0 && r.acc&(1<<r.nacc-1) == 0
}

func (r *bitReader) Err() bool { return r.bad }
