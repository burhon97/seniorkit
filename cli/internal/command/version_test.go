package command

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/burhon97/senior-kit/cli/internal/buildinfo"
)

func TestVersion(t *testing.T) {
	tests := []struct {
		name  string
		args  []string
		check func(t *testing.T, out string)
	}{
		{
			name: "text",
			args: []string{"version"},
			check: func(t *testing.T, out string) {
				if !strings.HasPrefix(out, "seniorkit dev ") {
					t.Fatalf("unexpected output %q", out)
				}
			},
		},
		{
			name: "json",
			args: []string{"version", "--json"},
			check: func(t *testing.T, out string) {
				var got buildinfo.Info
				if err := json.Unmarshal([]byte(out), &got); err != nil {
					t.Fatalf("invalid JSON %q: %v", out, err)
				}
				if got != buildinfo.Get() {
					t.Fatalf("got %+v, want %+v", got, buildinfo.Get())
				}
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			root := NewRoot()
			root.SetOut(&buf)
			root.SetArgs(tt.args)
			if err := root.Execute(); err != nil {
				t.Fatalf("execute: %v", err)
			}
			tt.check(t, buf.String())
		})
	}
}
