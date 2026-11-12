package buildinfo

import "testing"

func TestAtLeast(t *testing.T) {
	for _, tc := range []struct {
		v, min string
		want   bool
	}{
		{"dev", "9.9.9", true},
		{"v0.1.0", "0.1.0", true},
		{"0.2.0", "v0.1.9", true},
		{"v0.1.0", "0.2.0", false},
		{"v1.0.0-rc.1", "1.0.0", false},
		{"garbage", "0.1.0", false},
		// git describe output from `make build-cli` (see Makefile VERSION).
		{"c9b03fe", "0.1.0", true},
		{"c9b03fe-dirty", "9.9.9", true},
		{"v0.1.0-3-gabc1234", "0.1.0", true},
		{"v0.1.0-3-gabc1234-dirty", "0.1.0", true},
		{"v0.1.0-dirty", "0.1.0", true},
		{"v0.1.0-3-gabc1234", "0.2.0", false},
		{"v1.0.0-rc.1-2-gabc1234", "1.0.0", false},
		{"C9B03FE", "0.1.0", false},
	} {
		if got := AtLeast(tc.v, tc.min); got != tc.want {
			t.Errorf("AtLeast(%q, %q) = %v", tc.v, tc.min, got)
		}
	}
}
