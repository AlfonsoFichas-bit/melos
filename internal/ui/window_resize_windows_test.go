//go:build windows

package ui

import "testing"

func TestWin32EdgeHitTestAt(t *testing.T) {
	rect := win32Rect{Left: 100, Top: 200, Right: 900, Bottom: 800}
	const border = 6

	cases := []struct {
		name string
		x, y int
		want uintptr
	}{
		{"center", 500, 500, 0},
		{"left edge", 102, 500, win32HtLeft},
		{"right edge", 897, 500, win32HtRight},
		{"top edge", 500, 203, win32HtTop},
		{"bottom edge", 500, 797, win32HtBottom},
		{"top-left corner", 101, 201, win32HtTopLeft},
		{"top-right corner", 898, 202, win32HtTopRight},
		{"bottom-left corner", 103, 798, win32HtBottomLeft},
		{"bottom-right corner", 899, 799, win32HtBottomRight},
		{"just inside edge", 106, 500, 0},
		{"outside window", 50, 500, 0},
		{"right boundary excluded", 900, 500, 0},
		{"bottom boundary excluded", 500, 800, 0},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := win32EdgeHitTestAt(tc.x, tc.y, rect, border); got != tc.want {
				t.Fatalf("win32EdgeHitTestAt(%d, %d) = %d, want %d", tc.x, tc.y, got, tc.want)
			}
		})
	}
}

func TestWin32EdgeHitTestAtZeroBorder(t *testing.T) {
	rect := win32Rect{Left: 0, Top: 0, Right: 100, Bottom: 100}
	if got := win32EdgeHitTestAt(0, 0, rect, 0); got != 0 {
		t.Fatalf("expected 0 for zero border, got %d", got)
	}
}
