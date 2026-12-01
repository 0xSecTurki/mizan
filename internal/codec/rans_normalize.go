package codec

import "math"

func normalize(counts []float64) []uint16 {
	n := len(counts)
	if n == 0 || n > probScale {
		return nil
	}
	var total float64
	for _, c := range counts {
		total += c
	}
	freq := make([]uint16, n)
	sum := 0
	for i, c := range counts {
		f := probScale / n
		if total > 0 {
			f = max(1, int(math.Round(c*probScale/total)))
		}
		freq[i] = uint16(f)
		sum += f
	}
	for sum != probScale {
		best, bestDelta := 0, math.Inf(1)
		for i, c := range counts {
			f := float64(freq[i])
			delta := -c * math.Log2((f+1)/f)
			if sum > probScale {
				if freq[i] == 1 {
					continue
				}
				delta = c * math.Log2(f/(f-1))
			}
			if delta < bestDelta {
				best, bestDelta = i, delta
			}
		}
		if sum > probScale {
			freq[best]--
			sum--
		} else {
			freq[best]++
			sum++
		}
	}
	return freq
}
