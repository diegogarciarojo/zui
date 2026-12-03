package service

import (
	"testing"
	"time"
)

// Catches the betterWaking page showing "Last plan: 31 Dec" before any plan ran.
func TestUnixOrZero(t *testing.T) {
	cases := []struct {
		name string
		in   time.Time
		want int64
	}{
		{"never set", time.Time{}, 0},
		{"real time", time.Unix(1764633600, 0), 1764633600},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := unixOrZero(c.in); got != c.want {
				t.Fatalf("unixOrZero(%v) = %d, want %d", c.in, got, c.want)
			}
		})
	}
}
