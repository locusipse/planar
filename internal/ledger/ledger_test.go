package ledger

import "testing"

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
