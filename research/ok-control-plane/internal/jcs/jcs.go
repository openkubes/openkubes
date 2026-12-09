// Package jcs implements the ok-jcs-v1 canonicalization profile (spec/engine.md
// §2): strict JSON decoding followed by RFC 8785 (JCS) serialization and a
// lowercase-hex sha256 digest.
//
// Strict decoding rejects invalid UTF-8, duplicate object keys, trailing data,
// and numbers that are not integers within ±(2^53−1). Because only integers are
// accepted, RFC 8785 number serialization reduces to plain decimal notation.
package jcs

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strconv"
	"unicode/utf16"
	"unicode/utf8"
)

// Profile is recorded beside every digest produced by this package.
const Profile = "ok-jcs-v1"

const maxSafeInteger = 1<<53 - 1

var integerSyntax = regexp.MustCompile(`^-?(0|[1-9][0-9]*)$`)

// Canonicalize decodes data strictly and returns its RFC 8785 serialization.
func Canonicalize(data []byte) ([]byte, error) {
	if !utf8.Valid(data) {
		return nil, errors.New("jcs: invalid UTF-8")
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	v, err := parseValue(dec, "$")
	if err != nil {
		return nil, err
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("jcs: trailing data after the JSON value")
	}
	var buf bytes.Buffer
	write(&buf, v)
	return buf.Bytes(), nil
}

// Digest returns sha256(Canonicalize(data)) as lowercase hex.
func Digest(data []byte) (string, error) {
	c, err := Canonicalize(data)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(c)
	return hex.EncodeToString(sum[:]), nil
}

type object struct {
	keys   []string
	values map[string]any
}

func parseValue(dec *json.Decoder, path string) (any, error) {
	tok, err := dec.Token()
	if err != nil {
		return nil, fmt.Errorf("jcs: %s: %w", path, err)
	}
	switch t := tok.(type) {
	case json.Delim:
		switch t {
		case '{':
			o := object{values: map[string]any{}}
			for dec.More() {
				kt, err := dec.Token()
				if err != nil {
					return nil, fmt.Errorf("jcs: %s: %w", path, err)
				}
				key, ok := kt.(string)
				if !ok {
					return nil, fmt.Errorf("jcs: %s: non-string key", path)
				}
				if _, dup := o.values[key]; dup {
					return nil, fmt.Errorf("jcs: %s: duplicate key %q", path, key)
				}
				v, err := parseValue(dec, path+"."+key)
				if err != nil {
					return nil, err
				}
				o.keys = append(o.keys, key)
				o.values[key] = v
			}
			if _, err := dec.Token(); err != nil {
				return nil, fmt.Errorf("jcs: %s: %w", path, err)
			}
			return o, nil
		case '[':
			arr := []any{}
			for i := 0; dec.More(); i++ {
				v, err := parseValue(dec, fmt.Sprintf("%s[%d]", path, i))
				if err != nil {
					return nil, err
				}
				arr = append(arr, v)
			}
			if _, err := dec.Token(); err != nil {
				return nil, fmt.Errorf("jcs: %s: %w", path, err)
			}
			return arr, nil
		}
		return nil, fmt.Errorf("jcs: %s: unexpected %v", path, t)
	case json.Number:
		if !integerSyntax.MatchString(string(t)) {
			return nil, fmt.Errorf("jcs: %s: number %s is not an integer", path, t)
		}
		n, err := strconv.ParseInt(string(t), 10, 64)
		if err != nil || n > maxSafeInteger || n < -maxSafeInteger {
			return nil, fmt.Errorf("jcs: %s: integer %s is outside ±(2^53-1)", path, t)
		}
		return n, nil
	case string, bool, nil:
		return t, nil
	}
	return nil, fmt.Errorf("jcs: %s: unexpected token %T", path, tok)
}

func write(buf *bytes.Buffer, v any) {
	switch t := v.(type) {
	case object:
		keys := slices.Clone(t.keys)
		// RFC 8785 §3.2.3: sort by UTF-16 code units, not by UTF-8 bytes.
		slices.SortFunc(keys, func(a, b string) int { return slices.Compare(utf16.Encode([]rune(a)), utf16.Encode([]rune(b))) })
		buf.WriteByte('{')
		for i, k := range keys {
			if i > 0 {
				buf.WriteByte(',')
			}
			writeString(buf, k)
			buf.WriteByte(':')
			write(buf, t.values[k])
		}
		buf.WriteByte('}')
	case []any:
		buf.WriteByte('[')
		for i, e := range t {
			if i > 0 {
				buf.WriteByte(',')
			}
			write(buf, e)
		}
		buf.WriteByte(']')
	case int64:
		buf.WriteString(strconv.FormatInt(t, 10))
	case string:
		writeString(buf, t)
	case bool:
		buf.WriteString(strconv.FormatBool(t))
	case nil:
		buf.WriteString("null")
	}
}

// writeString follows RFC 8785 §3.2.2.2 (ECMAScript JSON.stringify): only the
// quote, the backslash and control characters are escaped.
func writeString(buf *bytes.Buffer, s string) {
	buf.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			buf.WriteString(`\"`)
		case '\\':
			buf.WriteString(`\\`)
		case '\b':
			buf.WriteString(`\b`)
		case '\f':
			buf.WriteString(`\f`)
		case '\n':
			buf.WriteString(`\n`)
		case '\r':
			buf.WriteString(`\r`)
		case '\t':
			buf.WriteString(`\t`)
		default:
			if r < 0x20 {
				fmt.Fprintf(buf, `\u%04x`, r)
			} else {
				buf.WriteRune(r)
			}
		}
	}
	buf.WriteByte('"')
}
