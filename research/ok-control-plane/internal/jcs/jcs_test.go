package jcs

import (
	"strings"
	"testing"
)

func canon(t *testing.T, in string) string {
	t.Helper()
	out, err := Canonicalize([]byte(in))
	if err != nil {
		t.Fatalf("Canonicalize(%s): %v", in, err)
	}
	return string(out)
}

// RFC 8785 §3.2.3: keys sort by UTF-16 code units. U+1F600 (a surrogate pair,
// 0xD83D...) sorts before U+FB33 although its UTF-8 bytes sort after it.
func TestSortsKeysByUTF16CodeUnits(t *testing.T) {
	in := `{"\u20ac":"Euro Sign","\r":"Carriage Return","\ufb33":"Hebrew Letter Dalet With Dagesh","1":"One","\ud83d\ude00":"Emoji: Grinning Face","\u0080":"Control","\u00f6":"Latin Small Letter O With Diaeresis"}`
	want := "{\"\\r\":\"Carriage Return\",\"1\":\"One\",\"\u0080\":\"Control\",\"\u00f6\":\"Latin Small Letter O With Diaeresis\",\"\u20ac\":\"Euro Sign\",\"\U0001F600\":\"Emoji: Grinning Face\",\"\ufb33\":\"Hebrew Letter Dalet With Dagesh\"}"
	if got := canon(t, in); got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
}

// RFC 8785 §3.2.2.2 string escaping: no escaping of '/', '<', U+2028; lowercase
// \u00xx for other control characters.
func TestEscapesStringsLikeJSONStringify(t *testing.T) {
	in := `"\u20ac$\u000F\u000aA'\u0042\u0022\u005c\\\"\/<\u2028"`
	want := "\"\u20ac$\\u000f\\nA'B\\\"\\\\\\\\\\\"/<\u2028\""
	if got := canon(t, in); got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
}

func TestNormalizesWhitespaceAndNesting(t *testing.T) {
	got := canon(t, " { \"b\" : [ 3 , -0 , true , null ] , \"a\" : { \"d\" : \"x\" , \"c\" : 9007199254740991 } } ")
	if want := `{"a":{"c":9007199254740991,"d":"x"},"b":[3,0,true,null]}`; got != want {
		t.Fatalf("got %s want %s", got, want)
	}
}

func TestDigestIgnoresKeyOrder(t *testing.T) {
	a, err := Digest([]byte(`{"a":1,"b":{"x":"y","z":[1,2]}}`))
	if err != nil {
		t.Fatal(err)
	}
	b, err := Digest([]byte(`{"b":{"z":[1,2],"x":"y"},"a":1}`))
	if err != nil {
		t.Fatal(err)
	}
	if a != b || len(a) != 64 {
		t.Fatalf("digests differ or malformed: %s %s", a, b)
	}
	c, _ := Digest([]byte(`{"a":1,"b":{"x":"y","z":[2,1]}}`))
	if c == a {
		t.Fatal("array order must change the digest")
	}
}

func TestRejectsNonStrictInput(t *testing.T) {
	cases := map[string]struct{ in, reason string }{
		"duplicate key":        {`{"a":1,"a":1}`, "duplicate key"},
		"nested duplicate key": {`{"a":{"b":1,"b":2}}`, "duplicate key"},
		"fraction":             {`{"a":1.0}`, "not an integer"},
		"exponent":             {`{"a":1e3}`, "not an integer"},
		"too large":            {`{"a":9007199254740992}`, "outside"},
		"too small":            {`{"a":-9007199254740992}`, "outside"},
		"trailing value":       {`{"a":1} {"b":2}`, "trailing data"},
		"trailing garbage":     {`{"a":1}x`, ""},
		"invalid UTF-8":        {"{\"a\":\"\xff\"}", "invalid UTF-8"},
		"truncated":            {`{"a":`, ""},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := Canonicalize([]byte(c.in))
			if err == nil {
				t.Fatal("accepted")
			}
			if !strings.Contains(err.Error(), c.reason) {
				t.Fatalf("refused for another reason: %v", err)
			}
		})
	}
}
