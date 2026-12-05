package secrets

import (
	"strings"
	"testing"
	"time"
)

// pathological is content built to make keyword-anchored rules retry at
// every keyword occurrence: each retry once read to the end of the line,
// so the cost grew with the square of the line length.
func pathological() []byte {
	var b strings.Builder
	for _, unit := range []string{"password", "api_key", "secret_", "aws", "password ", `token="x `, "aws_secret_key="} {
		line := strings.Repeat(unit, 16000/len(unit))
		for range 5 {
			b.WriteString(line)
			b.WriteByte('\n')
		}
	}
	return []byte(b.String())
}

// keywordLines is lines of n bytes made of one anchor keyword repeated.
func keywordLines(unit string, n int) []byte {
	line := strings.Repeat(unit, n/len(unit))
	return []byte(strings.Repeat(line+"\n", 4))
}

// fastest returns the time of one scan: the quickest of a few rounds, to damp
// scheduler noise. Each round repeats the scan until at least 20 ms have
// passed, because Windows' clock can read 0 for one short scan.
func fastest(content []byte) time.Duration {
	s := New()
	best := time.Duration(1<<63 - 1)
	for range 3 {
		n, start := 0, time.Now()
		for n == 0 || time.Since(start) < 20*time.Millisecond {
			s.ScanFile("cfg.go", content)
			n++
		}
		best = min(best, time.Since(start)/time.Duration(n))
	}
	return best
}

// Scanning a line must cost in proportion to its length. The anchored rules
// once retried at every keyword with an unbounded repeat, so 4x longer lines
// took ~16x as long (320 KB: 23-27 s, near the hook's 30 s timeout). The test
// compares growth, not wall time, so it holds under -race and on slow
// machines: linear code grows ~4x; the threshold is 8x.
func TestScanStaysLinear(t *testing.T) {
	for _, unit := range []string{"password", "api_key", "aws", `token="x `} {
		short, long := fastest(keywordLines(unit, 2<<10)), fastest(keywordLines(unit, 8<<10))
		if ratio := float64(long) / float64(max(short, time.Nanosecond)); ratio > 8 {
			t.Errorf("%q: 4x longer lines took %.1fx as long (%v vs %v): scanning is no longer linear", unit, ratio, long, short)
		}
	}
}

func BenchmarkScanPathological(b *testing.B) {
	content := pathological()
	s := New()
	b.SetBytes(int64(len(content)))
	for b.Loop() {
		s.ScanFile("cfg.go", content)
	}
}
