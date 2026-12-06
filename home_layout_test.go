package main

import "testing"

func TestHomeModViewport(t *testing.T) {
	for _, tc := range []struct{ available, count, want int }{
		{276, 6, 248}, {316, 6, 312}, {312, 6, 312}, {311, 6, 248},
		{375, 6, 312}, {376, 6, 376}, {420, 6, 420}, {316, 3, 316},
		{55, 6, 55}, {56, 6, 56}, {0, 6, 0}, {-1, 6, 0}, {316, 0, 316},
	} {
		got := homeModViewport(tc.available, tc.count)
		if got != tc.want {
			t.Errorf("viewport(%d,%d)=%d, want %d", tc.available, tc.count, got, tc.want)
		}
		if got >= homeModRowHeight && got < homeModContentHeight(tc.count) && (got-homeModRowHeight)%homeModRowPitch != 0 {
			t.Errorf("partial startup row: %d", got)
		}
	}
}
func TestHomeStartupFiveRows(t *testing.T) {
	clientW, clientH := homeStartupWidth-16, homeStartupHeight-45
	banner := homeBannerHeight(clientW-235-20, clientH-86)
	available := clientH - 24 - (86 + banner + 14 + 96 + 47)
	if got := homeModViewport(available, 6); got < homeModContentHeight(5) {
		t.Fatalf("five full rows do not fit: %d", got)
	}
	var s pixelScroll
	s.resize(homeModContentHeight(6), homeModViewport(available, 6))
	if s.Pos != 0 || s.Max != 64 {
		t.Fatalf("unexpected startup scroll state: %+v", s)
	}
	s.jump(s.Max)
	if s.Pos+homeModViewport(available, 6) != homeModContentHeight(6) {
		t.Fatal("final row inaccessible")
	}
}
func TestHomeStartupWindowCentered(t *testing.T) {
	x, y, w, h := centeredWindow(0, 0, 1920, 1040, homeStartupWidth, homeStartupHeight)
	if x != 320 || y != 62 || w != 1280 || h != 915 {
		t.Fatal(x, y, w, h)
	}
}
