//go:build darwin || linux || freebsd

package run

import (
	"bufio"
	"bytes"
	"context"
	"os/exec"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"
)

func freeDisk(dir string) uint64 {
	var st unix.Statfs_t
	if unix.Statfs(dir, &st) != nil {
		return 0
	}
	return uint64(st.Bavail) * uint64(st.Bsize) //nolint:gosec,unconvert // G115: block counts are non-negative
}

// psRows lists every process as pgid, resident KiB, and %CPU.
func psRows(ctx context.Context) ([][3]float64, bool) {
	out, err := exec.CommandContext(ctx, "ps", "-A", "-o", "pgid=,rss=,%cpu=").Output()
	if err != nil {
		return nil, false
	}
	var rows [][3]float64
	sc := bufio.NewScanner(bytes.NewReader(out))
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) != 3 {
			continue
		}
		var row [3]float64
		ok := true
		for i, v := range f {
			n, err := strconv.ParseFloat(strings.Replace(v, ",", ".", 1), 64)
			if err != nil {
				ok = false
				break
			}
			row[i] = n
		}
		if ok {
			rows = append(rows, row)
		}
	}
	return rows, len(rows) > 0
}

func psTotalCPU(ctx context.Context) (float64, bool) {
	rows, ok := psRows(ctx)
	if !ok {
		return 0, false
	}
	var pct float64
	for _, r := range rows {
		pct += r[2]
	}
	return pct / 100, true
}

// groupUsage sums memory and CPU per process group: each agent runs in its
// own group, with every process it started.
func groupUsage(ctx context.Context, pgids []int) map[int]ProcUsage {
	rows, ok := psRows(ctx)
	if !ok {
		return nil
	}
	want := map[int]bool{}
	for _, g := range pgids {
		want[g] = true
	}
	out := map[int]ProcUsage{}
	for _, r := range rows {
		g := int(r[0])
		if !want[g] {
			continue
		}
		u := out[g]
		u.RSS += uint64(r[1]) * 1024
		u.CPU += r[2] / 100
		out[g] = u
	}
	return out
}
