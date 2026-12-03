package spray

import (
	"cmp"
	"slices"
)

// Palette building: a variance-based median cut gives a good start, then a
// few k-means passes in Oklab move every colour to the centre of the pixels
// it represents. Images with few colours keep their exact colours.

type histEntry struct {
	rgb uint32
	c   lab
	w   float64
}

func axisOf(c lab, axis int) float32 {
	switch axis {
	case 0:
		return c.L
	case 1:
		return c.A
	}
	return c.B
}

// buildPalette returns at most k colours for the given packed 0xRRGGBB pixels.
func buildPalette(pixels []uint32, k int) [][3]uint8 {
	counts := make(map[uint32]int, 1024)
	for _, p := range pixels {
		counts[p]++
	}
	if len(counts) > 4096 && len(counts) > k {
		// Photos have tens of thousands of colours. Merging colours that
		// differ only in the two lowest bits (keeping their exact mean)
		// makes the search many times faster with no visible difference.
		type agg struct{ r, g, b, n int }
		buckets := make(map[uint32]*agg, len(counts)/4)
		for rgb, n := range counts {
			key := (rgb >> 2) & 0x3f3f3f
			a := buckets[key]
			if a == nil {
				a = &agg{}
				buckets[key] = a
			}
			a.r += int(rgb>>16&0xff) * n
			a.g += int(rgb>>8&0xff) * n
			a.b += int(rgb&0xff) * n
			a.n += n
		}
		counts = make(map[uint32]int, len(buckets))
		for _, a := range buckets {
			rgb := uint32((a.r+a.n/2)/a.n)<<16 | uint32((a.g+a.n/2)/a.n)<<8 | uint32((a.b+a.n/2)/a.n)
			counts[rgb] += a.n
		}
	}
	entries := make([]histEntry, 0, len(counts))
	for rgb, n := range counts {
		entries = append(entries, histEntry{rgb: rgb, c: rgbLab(uint8(rgb>>16), uint8(rgb>>8), uint8(rgb)), w: float64(n)})
	}
	slices.SortFunc(entries, func(a, b histEntry) int { return cmp.Compare(a.rgb, b.rgb) })

	var pal [][3]uint8
	if len(entries) <= k {
		for _, e := range entries {
			pal = append(pal, [3]uint8{uint8(e.rgb >> 16), uint8(e.rgb >> 8), uint8(e.rgb)})
		}
	} else {
		cents := kmeans(entries, medianCut(entries, k), 16)
		seen := make(map[[3]uint8]bool, len(cents))
		for _, c := range cents {
			rgb := labRGB(c)
			if !seen[rgb] {
				seen[rgb] = true
				pal = append(pal, rgb)
			}
		}
	}
	// Order by lightness: purely cosmetic, palettes look tidy in editors.
	slices.SortStableFunc(pal, func(a, b [3]uint8) int {
		return cmp.Compare(rgbLab(a[0], a[1], a[2]).L, rgbLab(b[0], b[1], b[2]).L)
	})
	return pal
}

type mcBox struct {
	items []histEntry
	sse   float64
	axis  int
}

func newBox(items []histEntry) mcBox {
	var w float64
	var s, q [3]float64
	for _, e := range items {
		for a := range 3 {
			v := float64(axisOf(e.c, a))
			s[a] += e.w * v
			q[a] += e.w * v * v
		}
		w += e.w
	}
	b := mcBox{items: items}
	bestVar := -1.0
	for a := range 3 {
		v := q[a] - s[a]*s[a]/w
		b.sse += v
		if v > bestVar {
			bestVar, b.axis = v, a
		}
	}
	return b
}

// medianCut splits the colour cloud into k boxes, always cutting the box
// with the largest error at the point that minimises the resulting error.
func medianCut(entries []histEntry, k int) []lab {
	boxes := []mcBox{newBox(entries)}
	for len(boxes) < k {
		bi := -1
		for i, b := range boxes {
			if len(b.items) > 1 && b.sse > 1e-12 && (bi < 0 || b.sse > boxes[bi].sse) {
				bi = i
			}
		}
		if bi < 0 {
			break
		}
		b := boxes[bi]
		slices.SortFunc(b.items, func(x, y histEntry) int { return cmp.Compare(axisOf(x.c, b.axis), axisOf(y.c, b.axis)) })

		// Prefix sums give the error of both halves for every cut in O(n).
		n := len(b.items)
		var tw float64
		var ts, tq [3]float64
		for _, e := range b.items {
			tw += e.w
			for a := range 3 {
				v := float64(axisOf(e.c, a))
				ts[a] += e.w * v
				tq[a] += e.w * v * v
			}
		}
		var lw float64
		var ls, lq [3]float64
		cut, bestErr := 1, -1.0
		for i := 0; i < n-1; i++ {
			e := b.items[i]
			lw += e.w
			for a := range 3 {
				v := float64(axisOf(e.c, a))
				ls[a] += e.w * v
				lq[a] += e.w * v * v
			}
			rw := tw - lw
			var errSum float64
			for a := range 3 {
				rs, rq := ts[a]-ls[a], tq[a]-lq[a]
				errSum += lq[a] - ls[a]*ls[a]/lw + rq - rs*rs/rw
			}
			if bestErr < 0 || errSum < bestErr {
				bestErr, cut = errSum, i+1
			}
		}
		boxes[bi] = newBox(b.items[:cut])
		boxes = append(boxes, newBox(b.items[cut:]))
	}
	cents := make([]lab, len(boxes))
	for i, b := range boxes {
		cents[i] = meanOf(b.items)
	}
	return cents
}

func meanOf(items []histEntry) lab {
	var w, l, a, b float64
	for _, e := range items {
		w += e.w
		l += e.w * float64(e.c.L)
		a += e.w * float64(e.c.A)
		b += e.w * float64(e.c.B)
	}
	if w == 0 {
		return lab{}
	}
	return lab{float32(l / w), float32(a / w), float32(b / w)}
}

// kmeans refines the centroids (Lloyd's algorithm on the colour histogram).
// Clusters that lose all their colours are moved to the worst-represented one.
func kmeans(entries []histEntry, cents []lab, iters int) []lab {
	k := len(cents)
	assign := make([]int32, len(entries))
	for i := range assign {
		assign[i] = -1
	}
	type acc struct{ l, a, b, w float64 }
	for range iters {
		f := newFinder(cents)
		sums := make([]acc, k)
		changed := 0
		for i, e := range entries {
			j := int32(f.nearest(e.c))
			if j != assign[i] {
				changed++
				assign[i] = j
			}
			s := &sums[j]
			s.l += e.w * float64(e.c.L)
			s.a += e.w * float64(e.c.A)
			s.b += e.w * float64(e.c.B)
			s.w += e.w
		}
		empty := 0
		for j := range cents {
			if s := sums[j]; s.w > 0 {
				cents[j] = lab{float32(s.l / s.w), float32(s.a / s.w), float32(s.b / s.w)}
			} else {
				empty++
			}
		}
		if empty > 0 {
			// Reseed empty clusters on the colours with the largest error.
			taken := make(map[int]bool)
			for j := range cents {
				if sums[j].w > 0 {
					continue
				}
				worst, worstErr := -1, float32(-1)
				for i, e := range entries {
					if taken[i] {
						continue
					}
					if d := dist2(e.c, cents[assign[i]]) * float32(e.w); d > worstErr {
						worst, worstErr = i, d
					}
				}
				if worst < 0 {
					break
				}
				taken[worst] = true
				cents[j] = entries[worst].c
			}
			changed++
		}
		if changed == 0 || changed*1000 < len(entries) {
			break
		}
	}
	return cents
}
