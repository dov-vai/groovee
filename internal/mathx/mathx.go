// Package mathx holds small numeric helpers shared across the other packages,
// so the same few-line guard isn't rewritten in each of them.
package mathx

import "cmp"

// Clamp confines v to the range [lo, hi]. It is the caller's job to pass
// lo <= hi; if they're the wrong way round, lo wins.
func Clamp[T cmp.Ordered](v, lo, hi T) T {
	return min(max(v, lo), hi)
}
