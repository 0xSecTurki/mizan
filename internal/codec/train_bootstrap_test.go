package codec

var basePunct = []rune{
	' ', '\n', '\t', '\r', '.', ',', '!', '?', ':', ';', '\'', '"', '(', ')',
	'[', ']', '{', '}', '-', '_', '/', '\\', '@', '#', '$', '%', '&', '*', '+',
	'=', '<', '>', '|', '~', '^', '`',
	'،', '؛', '؟', '«', '»', '…', '–', '—', '٪', '٫', '٬', '﴾', '﴿', '“', '”',
	'‘', '’', 0x00A0, 0x200C, 0x200D, 0x200E, 0x200F, '·', '•', '°', '×', '÷',
	'۔', 0x06DD, 0x06DE, 0x06E9,
}

func bootstrapData() *data {
	d := &data{
		Prefixes: [][]uint8{{}},
		Suffixes: [][]uint8{{}},
		Patterns: [][]uint8{{slotBase, slotBase + 1, slotBase + 2}},
		Roots3:   [][3]uint8{{letterIndex('ك'), letterIndex('ت'), letterIndex('ب')}},
		Punct:    append([]rune(nil), basePunct...),
	}
	for l := uint8(1); int(l) <= coreLetters; l++ {
		d.BPE = append(d.BPE, []uint8{l})
	}
	fillGroups(d, nil, 0)
	return d
}
