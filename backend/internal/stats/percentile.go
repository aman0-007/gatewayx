// Package stats holds pure helpers for turning histogram buckets into numbers.
package stats

// Percentile estimates the q-th percentile (0<q<=1) in ms from histogram
// counts. counts[i] holds observations <= bounds[i] (and > bounds[i-1]);
// counts[len(bounds)] is the overflow bucket. The estimate interpolates
// linearly inside the bucket holding the target rank. The overflow bucket has
// no upper bound, so it is reported as the last bound. Empty input gives 0.
func Percentile(counts []int64, bounds []int, q float64) float64 {
	var total int64
	for _, c := range counts {
		if c > 0 {
			total += c
		}
	}
	if total == 0 || len(bounds) == 0 {
		return 0
	}
	target := q * float64(total)
	var cum int64
	for i, c := range counts {
		if c <= 0 {
			continue
		}
		if float64(cum+c) < target && i < len(counts)-1 {
			cum += c
			continue
		}
		if i >= len(bounds) {
			return float64(bounds[len(bounds)-1])
		}
		lo := 0.0
		if i > 0 {
			lo = float64(bounds[i-1])
		}
		hi := float64(bounds[i])
		return lo + (hi-lo)*(target-float64(cum))/float64(c)
	}
	return float64(bounds[len(bounds)-1])
}
