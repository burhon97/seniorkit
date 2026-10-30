package model

import "testing"

// FuzzCompile checks that the facet-expression parser never panics and that
// a compiled expression evaluates without panicking.
func FuzzCompile(f *testing.F) {
	for _, s := range []string{
		``, `orm`, `!orm`, `framework == "next"`, `framework != "next"`,
		`orm in ["prisma", "drizzle"]`, `(a || b) && !c`, `a == `, `in [`, `((((`,
		`a in ["x",]`, `"unterminated`, `a && || b`,
	} {
		f.Add(s)
	}
	facets := map[string][]string{"framework": {"next"}, "orm": {"prisma"}, "a": {"x"}}
	f.Fuzz(func(_ *testing.T, src string) {
		e, err := Compile(src)
		if err != nil {
			return
		}
		e.Eval(facets)
		e.Eval(nil)
		FacetNames(e)
	})
}
