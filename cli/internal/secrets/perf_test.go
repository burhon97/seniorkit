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

// The scan of ~320 KB of keyword-dense lines must stay linear: it took
// 23-27 s (near the hook's 30 s timeout) before the repeats were capped.
func TestScanStaysLinear(t *testing.T) {
	content := pathological()
	start := time.Now()
	New().ScanFile("cfg.go", content)
	if d := time.Since(start); d > 2*time.Second {
		t.Fatalf("scanning %d KB of keyword-dense lines took %v", len(content)>>10, d)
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
