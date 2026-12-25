package jsontext

import "testing"

func TestAppendString(t *testing.T) {
	for _, c := range []struct {
		in    string
		ascii bool
		want  string
	}{
		{"a<b>&\"\\", false, `"a<b>&\"\\"`},
		{"\b\f\n\r\t\x01\x1f", false, `"\b\f\n\r\t\u0001\u001f"`},
		{"é\x7f\u2028", false, "\"é\x7f\u2028\""},
		{"é\x7f\u2028😀", true, `"\u00e9\u007f\u2028\ud83d\ude00"`},
		{"a\xff", false, `[97,255]`},
		{"", true, `""`},
	} {
		if got := string(AppendString(nil, c.in, c.ascii)); got != c.want {
			t.Errorf("AppendString(%q, %v) = %s, want %s", c.in, c.ascii, got, c.want)
		}
	}
}
