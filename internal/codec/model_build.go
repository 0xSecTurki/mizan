package codec

type counts [numGroups][]float64

func newCounts(d *data) *counts {
	var c counts
	for g, sh := range shapes(d) {
		c[g] = make([]float64, sh.Contexts*sh.Symbols)
	}
	return &c
}

func (c *counts) Add(o *counts) {
	for g := range c {
		for i, v := range o[g] {
			c[g][i] += v
		}
	}
}

func fillGroups(d *data, c *counts, prior float64) {
	d.Groups = map[string]groupData{}
	for g, sh := range shapes(d) {
		freq := make([]uint16, 0, sh.Contexts*sh.Symbols)
		marginal := make([]float64, sh.Symbols)
		var mtotal float64
		if c != nil {
			for i, v := range c[g] {
				marginal[i%sh.Symbols] += v
				mtotal += v
			}
		}
		row := make([]float64, sh.Symbols)
		for ctx := 0; ctx < sh.Contexts; ctx++ {
			for s := range row {
				row[s] = 0.02
				if mtotal > 0 {
					row[s] += prior * marginal[s] / mtotal
				}
				if c != nil {
					row[s] += c[g][ctx*sh.Symbols+s]
				}
			}
			freq = append(freq, normalize(row)...)
		}
		d.Groups[groupNames[g]] = groupData{Contexts: sh.Contexts, Symbols: sh.Symbols, Freq: freq}
	}
}
