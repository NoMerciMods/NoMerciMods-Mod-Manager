package main

import "testing"

func TestSmoothScroll(t *testing.T) {
	var s pixelScroll
	s.resize(1990, 483)
	s.wheel(-120, 110)
	if s.Pos != 0 || s.Goal != 110 {
		t.Fatal(s)
	}
	if !s.tick() || s.Pos <= 0 || s.Pos >= 110 {
		t.Fatal(s)
	}
	for i := 0; i < 100; i++ {
		s.tick()
	}
	if s.Pos != 110 {
		t.Fatal(s)
	}
	s.wheel(-12000, 110)
	for i := 0; i < 100; i++ {
		s.tick()
	}
	if s.Pos != s.Max {
		t.Fatal(s)
	}
	s.resize(100, 200)
	if s.Pos != 0 || s.Goal != 0 {
		t.Fatal(s)
	}
}
func TestScrollThumb(t *testing.T) {
	for v := 1; v < 500; v += 7 {
		for c := v + 1; c < 2000; c += 83 {
			n, p := thumbMetrics(v, c, c-v)
			if n+p != v || n <= 0 || p < 0 {
				t.Fatal(v, c, n, p)
			}
		}
	}
}
