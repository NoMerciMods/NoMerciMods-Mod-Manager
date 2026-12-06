package main

// COLORREF stores RGB channels from low to high bits.
func hoverColor(c, toward uintptr, percent uint) uintptr {
	var out uintptr
	for shift := uint(0); shift < 24; shift += 8 {
		a, b := uint(c>>shift&255), uint(toward>>shift&255)
		out |= uintptr((a*(100-percent)+b*percent+50)/100) << shift
	}
	return out
}
