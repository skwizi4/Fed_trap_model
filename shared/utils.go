// Package shared — utility functions shared across all model modules.
package shared

// Linspace returns n evenly spaced values from start to end (inclusive).
// Equivalent to numpy.linspace(start, end, n).
//
// Edge cases:
//   - n <= 1 → returns []float64{start}
//   - n == 2 → returns [start, end]
func Linspace(start, end float64, n int) []float64 {
	if n <= 1 {
		return []float64{start}
	}
	out := make([]float64, n)
	step := (end - start) / float64(n-1)
	for i := range out {
		out[i] = start + float64(i)*step
	}
	return out
}
