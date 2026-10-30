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
	} {
		if got := AtLeast(tc.v, tc.min); got != tc.want {
			t.Errorf("AtLeast(%q, %q) = %v", tc.v, tc.min, got)
		}
	}
}
