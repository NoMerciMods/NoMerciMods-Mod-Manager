package main

import "testing"

func TestHoverColorPreservesPalette(t *testing.T) {
	const warm uintptr = 0xbfedff
	for _, c := range []uintptr{0x1d2b1b, 0x74b8da, 0xebbc86, 0x18246f} {
		got := hoverColor(c, warm, 17)
		if got == c || got == warm || hoverColor(c, warm, 0) != c || hoverColor(c, warm, 100) != warm {
			t.Fatalf("bad hover palette %#x => %#x", c, got)
		}
		for shift := uint(0); shift < 24; shift += 8 {
			a, b, v := c>>shift&255, warm>>shift&255, got>>shift&255
			if v < min(a, b) || v > max(a, b) {
				t.Fatal("channel out of range")
			}
		}
	}
}
