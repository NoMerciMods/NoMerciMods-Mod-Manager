package main

import (
	"strconv"
	"strings"
)

// Explicit keyboard bindings use Windows virtual-key numbers. An empty setting
// is an unknown game default, not an invented mapping; zero is unbound.
func (c controllerConfig) keyboardPreview(down func(int) bool) uint32 {
	var mask uint32
	for i, binding := range c.Keys {
		for _, part := range strings.Split(binding, ",") {
			n, err := strconv.Atoi(strings.TrimSpace(part))
			if err == nil && n > 0 && n <= 255 && down(n) {
				mask |= 1 << uint(i)
				break
			}
		}
	}
	return mask
}
func keyboardAxes(mask uint32) (lx, ly, rx, ry int16) {
	axis := func(positive, negative uint) int16 {
		p, n := mask&(1<<positive) != 0, mask&(1<<negative) != 0
		if p == n {
			return 0
		}
		if p {
			return 32767
		}
		return -32767
	}
	return axis(19, 18), axis(16, 17), axis(23, 22), axis(20, 21)
}
