package model

import (
	"slices"
	"testing"
)

func TestExprEval(t *testing.T) {
	facets := map[string][]string{
		"framework": {"next", "react"},
		"orm":       {"prisma"},
		"script":    {"test", "test:e2e"},
	}
	tests := []struct {
		src  string
		want bool
	}{
		{``, true},
		{`orm`, true},
		{`auth`, false},
		{`!auth`, true},
		{`framework == "next"`, true},
		{`framework == "vite"`, false},
		{`framework != "vite"`, true},
		{`framework != "next"`, false},
		{`orm in ["drizzle", "prisma"]`, true},
		{`orm in ["drizzle"]`, false},
		{`framework == "next" && orm == "prisma"`, true},
		{`framework == "vite" || orm == "prisma"`, true},
		{`framework == "vite" || orm == "drizzle" && auth`, false},
		{`!(framework == "next" && orm == "prisma")`, false},
		{`script == "test:e2e"`, true},
		{`(framework == "vite" || framework == "next") && !auth`, true},
	}
	for _, tt := range tests {
		e, err := Compile(tt.src)
		if err != nil {
			t.Fatalf("Compile(%q): %v", tt.src, err)
		}
		if got := e.Eval(facets); got != tt.want {
			t.Errorf("%q = %v, want %v", tt.src, got, tt.want)
		}
	}
}

func TestExprPrecedenceAndBindsTighter(t *testing.T) {
	// a || b && c must parse as a || (b && c).
	e, err := Compile(`a || b && c`)
	if err != nil {
		t.Fatal(err)
	}
	if !e.Eval(map[string][]string{"a": {"x"}}) {
		t.Fatal("a alone should satisfy a || (b && c)")
	}
}

func TestExprErrors(t *testing.T) {
	for _, src := range []string{
		`framework ==`,
		`framework == next`,
		`orm in []`,
		`orm in ["a"`,
		`(orm`,
		`orm == "a" extra`,
		`"str"`,
		`orm = "a"`,
		`framework == "unterminated`,
		`&& orm`,
	} {
		if _, err := Compile(src); err == nil {
			t.Errorf("Compile(%q) should fail", src)
		}
	}
}

func TestFacetNames(t *testing.T) {
	e, err := Compile(`!(framework == "next" || orm in ["a"]) && auth`)
	if err != nil {
		t.Fatal(err)
	}
	if got := FacetNames(e); !slices.Equal(got, []string{"auth", "framework", "orm"}) {
		t.Fatalf("got %v", got)
	}
}
