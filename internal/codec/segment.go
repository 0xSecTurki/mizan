package codec

import "unicode/utf8"

type unitKind uint8

const (
	unitWord unitKind = iota
	unitLatin
	unitDigits
	unitOther
)

const (
	digitsASCII   = 0
	digitsIndic   = 1
	digitsPersian = 2
	numDigitSys   = 3
)

const maxDigits = 19

type unit struct {
	Kind  unitKind
	Sys   uint8
	Gap   bool
	Start uint32
	End   uint32
}

var digitBase = [numDigitSys]rune{'0', 0x0660, 0x06F0}

func digitRune(sys uint8, d int) rune { return digitBase[sys] + rune(d) }

func digitOf(r rune) (sys uint8, d int, ok bool) {
	switch {
	case r >= '0' && r <= '9':
		return digitsASCII, int(r - '0'), true
	case r >= 0x0660 && r <= 0x0669:
		return digitsIndic, int(r - 0x0660), true
	case r >= 0x06F0 && r <= 0x06F9:
		return digitsPersian, int(r - 0x06F0), true
	}
	return 0, 0, false
}

func segment(dst []unit, text []byte) []unit {
	gap := false
	n := len(text)
	for i := 0; i < n; {
		c := text[i]
		if c == ' ' && !gap && i+1 < n && text[i+1] != ' ' {
			gap = true
			i++
			continue
		}
		u := unit{Gap: gap, Start: uint32(i)}
		gap = false
		switch {
		case latinIndex(c) != 0:
			u.Kind = unitLatin
			i++
			for i < n && latinIndex(text[i]) != 0 {
				i++
			}
		case c < utf8.RuneSelf && c >= '0' && c <= '9':
			u.Kind, u.Sys = unitDigits, digitsASCII
			i = scanDigits(text, i, digitsASCII)
		case c < utf8.RuneSelf:
			u.Kind = unitOther
			i++
		default:
			r, size := utf8.DecodeRune(text[i:])
			if letterIndex(r) != 0 {
				u.Kind = unitWord
				i += size
				for i+1 < n {
					c0 := text[i]
					if c0 < 0xD8 || c0 > 0xDB || letterIndexTable[rune(c0&0x1F)<<6|rune(text[i+1]&0x3F)-0x0600] == 0 {
						break
					}
					i += 2
				}
			} else if sys, _, ok := digitOf(r); ok {
				u.Kind, u.Sys = unitDigits, sys
				i = scanDigits(text, i, sys)
			} else {
				u.Kind = unitOther
				i += size
			}
		}
		u.End = uint32(i)
		dst = append(dst, u)
	}
	return dst
}

func scanDigits(text []byte, i int, sys uint8) int {
	for count := 0; i < len(text) && count < maxDigits; count++ {
		r, size := utf8.DecodeRune(text[i:])
		if s, _, ok := digitOf(r); !ok || s != sys {
			break
		}
		i += size
	}
	return i
}

func digitValue(text []byte) (value uint64, count int) {
	for i := 0; i < len(text); {
		r, size := utf8.DecodeRune(text[i:])
		_, d, _ := digitOf(r)
		value = value*10 + uint64(d)
		count++
		i += size
	}
	return value, count
}

func appendDigits(dst []byte, sys uint8, value uint64, count int) []byte {
	var tmp [maxDigits]uint8
	for i := count - 1; i >= 0; i-- {
		tmp[i] = uint8(value % 10)
		value /= 10
	}
	for _, d := range tmp[:count] {
		dst = utf8.AppendRune(dst, digitRune(sys, int(d)))
	}
	return dst
}
