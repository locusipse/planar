package ledger

import (
	"os"
	"testing"
)

// The files embedded here are copies, because an embedded file must be inside
// its package's folder.
func TestCopiesMatchNative(t *testing.T) {
	for name, got := range map[string]string{"casefold.tsv": casefold, "setup.sh": setupScript} {
		want, err := os.ReadFile("../../native/" + name)
		must(t, err)
		if got != string(want) {
			t.Errorf("%s differs from native/%s", name, name)
		}
	}
}

func TestPathParts(t *testing.T) {
	for path, want := range map[string]string{"": "", "a": "", "/": "", "/a": "/", "a/b/": "a", "a//b": "a"} {
		if got, _ := dirname(path); got != want {
			t.Errorf("dirname(%q) = %q, want %q", path, got, want)
		}
	}
	if got := resolve("/a", "b/..", "/c", "", "d"); got != "/c/d" {
		t.Errorf("resolve = %q", got)
	}
}
