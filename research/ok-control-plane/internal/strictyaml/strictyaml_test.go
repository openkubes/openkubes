package strictyaml

import (
	"strings"
	"testing"
)

func TestAcceptsPlainDocument(t *testing.T) {
	out, err := ToJSON([]byte("a: 1\nb:\n  - x\n  - {c: true}\n"))
	if err != nil {
		t.Fatal(err)
	}
	if string(out) != `{"a":1,"b":["x",{"c":true}]}` {
		t.Fatalf("unexpected JSON %s", out)
	}
}

func TestRejectsAmbiguousInput(t *testing.T) {
	cases := map[string]struct{ doc, reason string }{
		"duplicate key":    {"a: 1\na: 2\n", "duplicate key"},
		"nested duplicate": {"a:\n  b: 1\n  b: 1\n", "duplicate key"},
		"anchor":           {"a: &x 1\nb: 2\n", "anchor"},
		"alias":            {"a: &x 1\nb: *x\n", "anchor"},
		"merge key":        {"base: {a: 1}\nc:\n  <<: {a: 2}\n", "merge key"},
		"explicit tag":     {"a: !!str 1\n", "explicit tag"},
		"non-string key":   {"1: a\n", "non-string key"},
		"two documents":    {"a: 1\n---\nb: 2\n", "exactly one document"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := ToJSON([]byte(c.doc))
			if err == nil {
				t.Fatalf("ambiguous YAML accepted")
			}
			if !strings.Contains(err.Error(), c.reason) {
				t.Fatalf("refused for another reason: %v", err)
			}
		})
	}
}
