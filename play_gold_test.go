package main

import (
	"bytes"
	"testing"
)

func TestGoldButtonIsStatic(t *testing.T) {
	const n = playGoldW * playGoldH * 3
	first, second := make([]byte, n), make([]byte, n)
	goldButtonPixels(first)
	goldButtonPixels(second)
	if !bytes.Equal(first, second) {
		t.Fatal("gold Play Game button changes between draws; it must be static")
	}
	if bytes.Equal(first, make([]byte, n)) {
		t.Fatal("gold Play Game button was not rendered")
	}
	// The clipped corners blend into the manager background and the center is gold.
	if first[0] != 20 || first[1] != 33 || first[2] != 23 {
		t.Fatalf("unexpected corner color: %v", first[:3])
	}
	i := (playGoldH/2*playGoldW + playGoldW/2) * 3
	b, g, r := first[i], first[i+1], first[i+2]
	if r < 130 || g < 75 || r <= g || g <= b {
		t.Fatalf("button center is not metallic gold: BGR %v", first[i:i+3])
	}
}

func TestGoldButtonRejectsWrongBufferSize(t *testing.T) {
	short := bytes.Repeat([]byte{0x5a}, 8)
	before := append([]byte(nil), short...)
	goldButtonPixels(short)
	if !bytes.Equal(short, before) {
		t.Fatal("wrong-sized destination was modified")
	}
}
