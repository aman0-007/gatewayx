package stats

import "testing"

var bounds = []int{10, 100, 1000}

func TestPercentile(t *testing.T) {
	cases := []struct {
		name   string
		counts []int64
		q      float64
		want   float64
	}{
		{"empty", nil, 0.5, 0},
		{"all zero", []int64{0, 0, 0, 0}, 0.99, 0},
		{"single bucket p50", []int64{0, 10, 0, 0}, 0.5, 55},
		{"single bucket p100", []int64{0, 10, 0, 0}, 1, 100},
		{"first bucket starts at zero", []int64{10, 0, 0, 0}, 0.5, 5},
		{"interpolation across buckets", []int64{50, 50, 0, 0}, 0.75, 55},
		{"overflow clamps to last bound", []int64{0, 0, 0, 5}, 0.5, 1000},
		{"p99 lands in overflow", []int64{90, 0, 0, 10}, 0.99, 1000},
		{"p50 ignores overflow", []int64{90, 0, 0, 10}, 0.5, 5.555555555555555},
	}
	for _, c := range cases {
		if got := Percentile(c.counts, bounds, c.q); got != c.want {
			t.Errorf("%s: got %v want %v", c.name, got, c.want)
		}
	}
}
