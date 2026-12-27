package anylab

import (
	"bytes"
	"testing"
)

func TestCanonicalBasics(t *testing.T) {
	// JSON text held in Go raw literals: backslashes stay literal, so the
	// escape sequences below are exactly what the JSON parser sees.
	cases := []struct{ name, input, want string }{
		{"sorted keys", `{"b":2,"a":1}`, `{"a":1,"b":2}`},
		{"nested sort", `{"z":{"y":1,"x":2},"a":[]}`, `{"a":[],"z":{"x":2,"y":1}}`},
		{"short forms", `{"s":"a\u0008b\u000cc\td\re\"f\\g"}`, `{"s":"a\bb\fc\td\re\"f\\g"}`},
		{"other control", `{"s":"\u0001"}`, `{"s":"\u0001"}`},
		{"unicode raw", `{"s":"Được"}`, `{"s":"Được"}`},
		{"empty structures", `{"a":{},"b":[]}`, `{"a":{},"b":[]}`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			parsed, err := parseJSONCanonical([]byte(c.input))
			if err != nil {
				t.Fatalf("parse: %v", err)
			}
			got, err := canonicalize(parsed)
			if err != nil {
				t.Fatalf("canonicalize: %v", err)
			}
			if string(got) != c.want {
				t.Fatalf("canonical mismatch:\n got %q\nwant %q", got, c.want)
			}
		})
	}
}

func TestCanonicalRejects(t *testing.T) {
	build := func(text string) (any, error) {
		parsed, err := parseJSONCanonical([]byte(text))
		if err != nil {
			return nil, err
		}
		return canonicalize(parsed)
	}
	if _, err := build(`{"price":1.5}`); err == nil {
		t.Fatal("floats must be rejected")
	}
	if _, err := build(`{"n":1e2}`); err == nil {
		t.Fatal("exponent notation must be rejected")
	}
	if _, err := build(`{"n":-0}`); err == nil {
		t.Fatal("-0 must be rejected")
	}
	if _, err := build(`{"n":9007199254740993}`); err == nil {
		t.Fatal("integers beyond 2^53-1 must be rejected")
	}
	if _, err := build(`{"s":"\uD800"}`); err == nil {
		t.Fatal("lone high surrogate escape must be rejected")
	}
	if _, err := build(`{"s":"\uDEAD"}`); err == nil {
		t.Fatal("lone low surrogate escape must be rejected")
	}
	if _, err := build(`{"ok":1} trailing`); err == nil {
		t.Fatal("trailing data must be rejected")
	}
	// A valid surrogate pair must be accepted and canonicalize to raw UTF-8.
	got, err := build(`{"emoji":"😀"}`)
	if err != nil {
		t.Fatalf("valid pair rejected: %v", err)
	}
	if gotBytes, ok := got.([]byte); !ok || !bytes.Contains(gotBytes, []byte{0xF0, 0x9F, 0x98, 0x80}) {
		t.Fatalf("expected raw UTF-8 output, got %v", got)
	}
}
