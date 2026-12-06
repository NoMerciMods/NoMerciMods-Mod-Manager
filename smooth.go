package main

// Pixel scroll state, with a clamped destination and easing on each UI tick.
type pixelScroll struct{ Pos, Goal, Max int }

func bound(n, lo, hi int) int {
	if n < lo {
		return lo
	}
	if n > hi {
		return hi
	}
	return n
}
func (s *pixelScroll) resize(content, viewport int) {
	s.Max = content - viewport
	if s.Max < 0 {
		s.Max = 0
	}
	s.Pos = bound(s.Pos, 0, s.Max)
	s.Goal = bound(s.Goal, 0, s.Max)
}
func (s *pixelScroll) wheel(delta, step int) {
	if delta == 0 {
		return
	}
	move := delta * step / 120
	if move == 0 {
		if delta > 0 {
			move = 1
		} else {
			move = -1
		}
	}
	s.Goal = bound(s.Goal-move, 0, s.Max)
}
func (s *pixelScroll) tick() bool {
	d := s.Goal - s.Pos
	if d == 0 {
		return false
	}
	k := d / 4
	if k == 0 {
		if d > 0 {
			k = 1
		} else {
			k = -1
		}
	}
	if d >= -3 && d <= 3 {
		k = d
	}
	s.Pos += k
	return true
}
func (s *pixelScroll) jump(n int) { s.Pos = bound(n, 0, s.Max); s.Goal = s.Pos }
func thumbMetrics(viewport, content, pos int) (length, top int) {
	if viewport <= 0 {
		return 0, 0
	}
	if content <= viewport {
		return viewport, 0
	}
	length = bound(viewport*viewport/content, min(24, viewport), viewport)
	top = (viewport - length) * bound(pos, 0, content-viewport) / (content - viewport)
	return
}
