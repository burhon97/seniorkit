package audit

import (
	"bytes"
	"context"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/burhon97/senior-kit/cli/internal/scan"
)

// IsTestFile reports test code and fixtures, where checks are noisier and
// findings matter less.
func IsTestFile(p string) bool {
	base := path.Base(p)
	if strings.HasSuffix(base, "_test.go") || strings.Contains(base, ".test.") || strings.Contains(base, ".spec.") ||
		strings.HasSuffix(base, ".py") && (strings.HasPrefix(base, "test_") || strings.HasSuffix(base, "_test.py") || base == "conftest.py") {
		return true
	}
	// C and C++: foo_test.cc and foo_unittest.cpp (GoogleTest style), test_foo.c.
	if ext := path.Ext(base); slices.Contains([]string{".c", ".cc", ".cpp", ".cxx"}, ext) {
		stem := strings.TrimSuffix(base, ext)
		if strings.HasSuffix(stem, "_test") || strings.HasSuffix(stem, "_unittest") || strings.HasPrefix(stem, "test_") {
			return true
		}
	}
	// C#: FooTests.cs, and anything in a test project (Foo.Tests/, Foo.UnitTests/).
	if strings.HasSuffix(base, ".cs") {
		stem := strings.TrimSuffix(base, ".cs")
		if strings.HasSuffix(stem, "Tests") || strings.HasSuffix(stem, "Test") {
			return true
		}
		for _, seg := range strings.Split(path.Dir(p), "/") {
			if strings.HasSuffix(seg, "Tests") || strings.HasSuffix(seg, ".Test") || strings.HasSuffix(seg, ".Specs") {
				return true
			}
		}
	}
	// PHP: FooTest.php (PHPUnit and Pest); suites live in tests/.
	if strings.HasSuffix(base, "Test.php") {
		return true
	}
	// Swift and Objective-C: FooTests.swift, and test targets (AppTests/, AppUITests/, Tests/).
	if ext := path.Ext(base); ext == ".swift" || ext == ".m" || ext == ".mm" {
		stem := strings.TrimSuffix(base, ext)
		if strings.HasSuffix(stem, "Tests") || strings.HasSuffix(stem, "Test") {
			return true
		}
		for _, seg := range strings.Split(path.Dir(p), "/") {
			if strings.HasSuffix(seg, "Tests") {
				return true
			}
		}
	}
	// Shell: Bats suites and Pester tests (Foo.Tests.ps1).
	if strings.HasSuffix(base, ".bats") || strings.HasSuffix(base, ".Tests.ps1") {
		return true
	}
	// Dart: foo_test.dart under test/ or integration_test/.
	if strings.HasSuffix(base, "_test.dart") || strings.HasPrefix(p, "integration_test/") || strings.Contains(p, "/integration_test/") {
		return true
	}
	// Kotlin: FooTest.kt; Android and Multiplatform test source sets.
	if strings.HasSuffix(base, "Test.kt") || strings.HasSuffix(base, "Tests.kt") {
		return true
	}
	for _, set := range []string{"androidTest", "commonTest", "jvmTest", "androidUnitTest", "iosTest", "testFixtures"} {
		if strings.Contains(p, "/"+set+"/") || strings.HasPrefix(p, set+"/") {
			return true
		}
	}
	// Solidity: Foundry tests (Vault.t.sol); Hardhat tests live in test/.
	if strings.HasSuffix(base, ".t.sol") {
		return true
	}
	// Rust: a tests.rs module file and foo_test.rs; integration tests live in tests/.
	if strings.HasSuffix(base, ".rs") {
		stem := strings.TrimSuffix(base, ".rs")
		if stem == "tests" || strings.HasSuffix(stem, "_test") || strings.HasSuffix(stem, "_tests") {
			return true
		}
	}
	for _, dir := range []string{"__tests__", "testdata", "fixtures", "e2e", "tests", "test", "test_helpers", "test_utils", "test-utils", "testutil", "testutils"} {
		if strings.HasPrefix(p, dir+"/") || strings.Contains(p, "/"+dir+"/") {
			return true
		}
	}
	return false
}

// MatchAny reports whether p matches one of the globs.
func MatchAny(globs []string, p string) bool {
	for _, g := range globs {
		if scan.MatchGlob(g, p) {
			return true
		}
	}
	return false
}

// Files returns the indexed files matching include and not exclude, in
// index order. Test files are left out unless tests is true.
func Files(idx *scan.FileIndex, include, exclude []string, tests bool) []string {
	var out []string
	for _, f := range idx.Files() {
		if (!tests && IsTestFile(f.Path)) || !MatchAny(include, f.Path) || MatchAny(exclude, f.Path) {
			continue
		}
		out = append(out, f.Path)
	}
	return out
}

// Match is a regex hit with its 1-based line.
type Match struct {
	File string
	Line int
}

// Grep returns the lines of files matching re. Files above the read limit
// are skipped; ctx is checked between files. A group named "at" sets the
// reported line, so a pattern can look at the line before its finding.
func Grep(ctx context.Context, idx *scan.FileIndex, files []string, re *regexp.Regexp) ([]Match, error) {
	var out []Match
	at := re.SubexpIndex("at")
	for _, f := range files {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		data, err := idx.Read(f, 0)
		if err != nil {
			continue
		}
		for _, loc := range re.FindAllSubmatchIndex(data, -1) {
			start := loc[0]
			if at > 0 && loc[2*at] >= 0 {
				start = loc[2*at]
			}
			out = append(out, Match{File: f, Line: 1 + bytes.Count(data[:start], []byte("\n"))})
		}
	}
	return out, nil
}

// Contains reports whether file f matches re.
func Contains(idx *scan.FileIndex, f string, re *regexp.Regexp) bool {
	data, err := idx.Read(f, 0)
	return err == nil && re.Match(data)
}
