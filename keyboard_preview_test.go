package main

import "testing"

func TestKeyboardPreview(t *testing.T) {
	var c controllerConfig
	c.Keys[16] = "87"
	c.Keys[17] = "83"
	c.Keys[18] = "65"
	c.Keys[19] = "68"
	c.Keys[0] = "32,13"
	c.Keys[1] = "0"
	c.Keys[23] = "39"
	m := c.keyboardPreview(func(k int) bool { return k == 87 || k == 65 || k == 13 || k == 39 || k == 0 })
	if m != (1<<16 | 1<<18 | 1 | 1<<23) {
		t.Fatalf("mask %x", m)
	}
	x, y, a, b := keyboardAxes(m)
	if x >= 0 || y <= 0 || a <= 0 || b != 0 {
		t.Fatal(x, y, a, b)
	}
	x, y, a, b = keyboardAxes(1<<16 | 1<<17 | 1<<18 | 1<<19)
	if x != 0 || y != 0 || a != 0 || b != 0 {
		t.Fatal("opposites")
	}
	if c.keyboardPreview(func(int) bool { return false }) != 0 {
		t.Fatal("release")
	}
}
