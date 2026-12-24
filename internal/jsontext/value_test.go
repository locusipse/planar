package jsontext

import (
	"errors"
	"testing"
)

func TestParseAndAppend(t *testing.T) {
	v, err := Parse([]byte(` {"b":[1,-0,1.5,99999999999999999999,null,true],"a":"é<\u00e9\ud83d\ude00>","c":{},"d":[]} `))
	if err != nil {
		t.Fatal(err)
	}
	want := `{"b":[1,-0,1.5,99999999999999999999,null,true],"a":"é<é😀>","c":{},"d":[]}`
	if got := string(Append(nil, v)); got != want {
		t.Errorf("Append = %s", got)
	}
	v, _ = Parse([]byte(`{"a":[1,{"b":null}],"c":{}}`))
	want = "{\n  \"a\": [\n    1,\n    {\n      \"b\": null\n    }\n  ],\n  \"c\": {}\n}"
	if got := string(AppendIndented(nil, v)); got != want {
		t.Errorf("AppendIndented = %s", got)
	}
}

func TestParseRefuses(t *testing.T) {
	for text, want := range map[string]error{
		"": ErrEnd, "{": ErrEnd, `"a`: ErrEnd, "tru": ErrEnd, "[1,": ErrEnd,
		"x": ErrSyntax, "01": ErrSyntax, "1 2": ErrSyntax, "[1,]": ErrSyntax, "{a:1}": ErrSyntax,
		"\"\x01\"": ErrSyntax, "\"\xff\"": ErrSyntax, `"\ud800"`: ErrSyntax, "\ufeff{}": ErrSyntax,
		`{"a":1,"a":2}`: ErrDuplicate,
	} {
		if _, err := Parse([]byte(text)); !errors.Is(err, want) {
			t.Errorf("Parse(%q) = %v, want %v", text, err, want)
		}
	}
	v, err := ParseLoose([]byte(`{"a":1,"a":2}`))
	if err != nil || v.Get("a").Int != 1 || len(v.Repeated) != 1 {
		t.Errorf("ParseLoose = %+v, %v", v, err)
	}
}
