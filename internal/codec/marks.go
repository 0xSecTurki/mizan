package codec

import "unicode/utf8"

type cluster struct {
	Pos uint32
	Off uint32
	Len uint32
}

func splitMarks(base []byte, marks []uint8, clusters []cluster, src []byte) ([]byte, []uint8, []cluster) {
	origin := len(base)
	inCluster := false
	for i := 0; i < len(src); {
		c := src[i]
		if c < utf8.RuneSelf {
			base = append(base, c)
			inCluster = false
			i++
			continue
		}
		var r rune
		var size int
		if c < 0xE0 && i+1 < len(src) {
			r, size = rune(c&0x1F)<<6|rune(src[i+1]&0x3F), 2
		} else {
			r, size = utf8.DecodeRune(src[i:])
		}
		if m := markIndex(r); m != 0 {
			if !inCluster {
				clusters = append(clusters, cluster{Pos: uint32(len(base) - origin), Off: uint32(len(marks))})
				inCluster = true
			}
			marks = append(marks, m)
			clusters[len(clusters)-1].Len++
		} else {
			base = append(base, src[i:i+size]...)
			inCluster = false
		}
		i += size
	}
	return base, marks, clusters
}

func hasMarks(src []byte) bool {
	for i := 0; i < len(src); i++ {
		if c := src[i]; c >= 0xD8 && c <= 0xDB && i+1 < len(src) {
			r := rune(c&0x1F)<<6 | rune(src[i+1]&0x3F)
			if markIndex(r) != 0 {
				return true
			}
			i++
		}
	}
	return false
}

func mergeMarks(dst, base []byte, marks []uint8, clusters []cluster) ([]byte, bool) {
	last := 0
	for _, c := range clusters {
		pos := int(c.Pos)
		if pos < last || pos > len(base) || pos < len(base) && base[pos]&0xC0 == 0x80 {
			return dst, false
		}
		dst = append(dst, base[last:pos]...)
		dst = appendCluster(dst, marks, c)
		last = pos
	}
	return append(dst, base[last:]...), true
}

func appendCluster(dst []byte, marks []uint8, c cluster) []byte {
	for _, m := range marks[c.Off : c.Off+c.Len] {
		dst = appendMark(dst, m)
	}
	return dst
}
