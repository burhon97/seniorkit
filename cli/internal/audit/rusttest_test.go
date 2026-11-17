package audit

import (
	"reflect"
	"testing"
)

func TestRustTestLines(t *testing.T) {
	src := `fn real() { let s = "}"; let c = '}'; }

#[cfg(test)]
fn helper<'a>(x: &'a str) -> &'a str {
    // a } in a comment
    x
}

fn also_real() {}

#[cfg(test)]
use std::fmt;

#[cfg(test)]
mod tests {
    #[cfg(test)]
    fn nested() { /* } */ }

    #[test]
    fn t() { assert_eq!(format!("{}", 1), "1"); }
}
`
	got := RustTestLines([]byte(src))
	want := [][2]int{{3, 7}, {11, 12}, {14, 21}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("RustTestLines = %v, want %v", got, want)
	}
	for line, in := range map[int]bool{1: false, 5: true, 9: false, 12: true, 20: true} {
		if InRanges(got, line) != in {
			t.Errorf("line %d in test code = %v, want %v", line, !in, in)
		}
	}
}
