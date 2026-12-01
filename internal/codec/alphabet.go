package codec

const (
	letterEnd  = 0
	markEnd    = 0
	numLetters = len(letterRunes)
	numMarks   = 54
	numLatin   = 52
)

var letterRunes = [...]rune{
	'ء', 'آ', 'أ', 'ؤ', 'إ', 'ئ', 'ا', 'ب', 'ة', 'ت', 'ث', 'ج', 'ح', 'خ', 'د', 'ذ',
	'ر', 'ز', 'س', 'ش', 'ص', 'ض', 'ط', 'ظ', 'ع', 'غ', 'ـ', 'ف', 'ق', 'ك', 'ل', 'م',
	'ن', 'ه', 'و', 'ى', 'ي',
	'ٱ', 'ٹ', 'پ', 'چ', 'ڈ', 'ڑ', 'ژ', 'ڤ', 'ڥ', 'ڨ', 'ک', 'ڭ', 'گ', 'ں', 'ھ', 'ہ',
	'ۃ', 'ۆ', 'ۇ', 'ۋ', 'ی', 'ے', 'ە',
}

const coreLetters = 37

var markRunes = func() (m []rune) {
	for r := rune(0x0610); r <= 0x061A; r++ {
		m = append(m, r)
	}
	for r := rune(0x064B); r <= 0x065F; r++ {
		m = append(m, r)
	}
	m = append(m, 0x0670)
	for r := rune(0x06D6); r <= 0x06ED; r++ {
		if r == 0x06DD || r == 0x06DE || r == 0x06E9 {
			continue
		}
		m = append(m, r)
	}
	return m
}()

var letterIndexTable, letterUTF8 = func() (idx [0x100]uint8, enc [numLetters + 1][2]byte) {
	for i, r := range letterRunes {
		idx[r-0x0600] = uint8(i + 1)
		enc[i+1] = [2]byte{byte(0xC0 | r>>6), byte(0x80 | r&0x3F)}
	}
	return
}()

var markIndexTable, markUTF8 = func() (idx [0x100]uint8, enc [0x80][2]byte) {
	for i, r := range markRunes {
		idx[r-0x0600] = uint8(i + 1)
		enc[i+1] = [2]byte{byte(0xC0 | r>>6), byte(0x80 | r&0x3F)}
	}
	return
}()

func letterIndex(r rune) uint8 {
	if r < 0x0600 || r > 0x06FF {
		return 0
	}
	return letterIndexTable[r-0x0600]
}

func letterRune(i uint8) rune { return letterRunes[i-1] }

func markIndex(r rune) uint8 {
	if r < 0x0600 || r > 0x06FF {
		return 0
	}
	return markIndexTable[r-0x0600]
}

func markRune(i uint8) rune { return markRunes[i-1] }

func appendLetters(dst []byte, letters []uint8) []byte {
	for _, l := range letters {
		u := &letterUTF8[l]
		dst = append(dst, u[0], u[1])
	}
	return dst
}

func appendLetter(dst []byte, l uint8) []byte {
	u := &letterUTF8[l]
	return append(dst, u[0], u[1])
}

func appendMark(dst []byte, m uint8) []byte {
	u := &markUTF8[m]
	return append(dst, u[0], u[1])
}

func latinIndex(c byte) uint8 {
	switch {
	case c >= 'A' && c <= 'Z':
		return c - 'A' + 1
	case c >= 'a' && c <= 'z':
		return c - 'a' + 27
	}
	return 0
}

func latinByte(i uint8) byte {
	if i <= 26 {
		return 'A' + i - 1
	}
	return 'a' + i - 27
}
