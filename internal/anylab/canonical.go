// Package anylab is the thin Go SDK for the AnyLab platform contract v1:
// license, activation grant and release manifest verification (Ed25519,
// offline), plus the RFC 8628 device login client. See
// docs/platform-contract/v1/ for the binding specification.
package anylab

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

// CanonicalError reports a value that cannot be canonicalized under the
// contract rules (floats, out-of-range integers, lone surrogates, …).
type CanonicalError struct{ Msg string }

func (e *CanonicalError) Error() string { return "canonical: " + e.Msg }

const safeIntLimit = int64(9007199254740991) // 2^53 - 1, matching the TS SDK

// canonicalize renders a parsed JSON value exactly as the contract's
// canonical form (subset of RFC 8785): keys sorted by UTF-8 bytes, no
// whitespace, integers only, raw UTF-8 strings. It must agree byte for byte
// with the TypeScript implementation in sdk/ts/anylab/src/canonical.ts.
func canonicalize(v any) ([]byte, error) {
	var buf bytes.Buffer
	if err := writeCanonical(&buf, v); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func writeCanonical(buf *bytes.Buffer, v any) error {
	switch t := v.(type) {
	case nil:
		buf.WriteString("null")
	case bool:
		if t {
			buf.WriteString("true")
		} else {
			buf.WriteString("false")
		}
	case string:
		writeCanonicalString(buf, t)
	case json.Number:
		if err := writeCanonicalNumber(buf, string(t)); err != nil {
			return err
		}
	case float64, float32, int, int32, int64:
		return &CanonicalError{Msg: "numbers must be decoded as json.Number"}
	case []any:
		buf.WriteByte('[')
		for i, item := range t {
			if i > 0 {
				buf.WriteByte(',')
			}
			if err := writeCanonical(buf, item); err != nil {
				return err
			}
		}
		buf.WriteByte(']')
	case map[string]any:
		keys := make([]string, 0, len(t))
		for key := range t {
			keys = append(keys, key)
		}
		sort.Slice(keys, func(i, j int) bool {
			return bytes.Compare([]byte(keys[i]), []byte(keys[j])) < 0
		})
		buf.WriteByte('{')
		for i, key := range keys {
			if i > 0 {
				buf.WriteByte(',')
			}
			writeCanonicalString(buf, key)
			buf.WriteByte(':')
			if err := writeCanonical(buf, t[key]); err != nil {
				return err
			}
		}
		buf.WriteByte('}')
	default:
		return &CanonicalError{Msg: fmt.Sprintf("unsupported type %T", v)}
	}
	return nil
}

func writeCanonicalNumber(buf *bytes.Buffer, token string) error {
	if token == "-0" {
		return &CanonicalError{Msg: "-0 is not allowed"}
	}
	if strings.ContainsAny(token, ".eE") {
		return &CanonicalError{Msg: "floats are not allowed"}
	}
	n, err := strconv.ParseInt(token, 10, 64)
	if err != nil || n > safeIntLimit || n < -safeIntLimit {
		return &CanonicalError{Msg: "integer out of safe range: " + token}
	}
	buf.WriteString(token)
	return nil
}

func writeCanonicalString(buf *bytes.Buffer, s string) {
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

// parseJSONCanonical parses JSON text the way both SDKs must: reject invalid
// UTF-8 and lone surrogate escapes (encoding/json would silently repair both),
// decode numbers as json.Number so canonicalization stays exact.
func parseJSONCanonical(data []byte) (any, error) {
	if !utf8.Valid(data) {
		return nil, &CanonicalError{Msg: "input is not valid UTF-8"}
	}
	if err := rejectLoneSurrogateEscapes(data); err != nil {
		return nil, err
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	// Reject trailing content so signers and verifiers see one document.
	if dec.More() {
		return nil, errors.New("trailing data after JSON document")
	}
	return v, nil
}

// rejectLoneSurrogateEscapes scans raw JSON text for \uD800-\uDFFF escapes
// that are not part of a valid UTF-16 pair, which encoding/json would
// otherwise replace with U+FFFD.
func rejectLoneSurrogateEscapes(data []byte) error {
	for i := 0; i < len(data)-5; i++ {
		if data[i] != '\\' || data[i+1] != 'u' {
			continue
		}
		hi, ok := parseHex4(data[i+2 : i+6])
		if !ok {
			continue // not a \uXXXX escape; JSON parser will handle it
		}
		if hi < 0xD800 {
			i += 5
			continue
		}
		if hi <= 0xDBFF { // high surrogate: must pair with a following low
			if i+11 < len(data) && data[i+6] == '\\' && data[i+7] == 'u' {
				lo, ok := parseHex4(data[i+8 : i+12])
				if ok && lo >= 0xDC00 && lo <= 0xDFFF {
					i += 11
					continue
				}
			}
			return &CanonicalError{Msg: "lone high surrogate escape"}
		}
		if hi <= 0xDFFF {
			return &CanonicalError{Msg: "lone low surrogate escape"}
		}
		i += 5
	}
	return nil
}

func parseHex4(b []byte) (rune, bool) {
	if len(b) != 4 {
		return 0, false
	}
	v, err := strconv.ParseUint(string(b), 16, 32)
	if err != nil {
		return 0, false
	}
	return rune(v), true
}

// artifactDigestMessage binds artifact signatures to their digest.
var artifactDigestPrefix = []byte("anylab-artifact-v1:")

// artifactSignedBytes builds the exact byte string an artifact signature
// covers: "anylab-artifact-v1:" + the 32-byte SHA-256 digest.
func artifactSignedBytes(data []byte) []byte {
	digest := sha256.Sum256(data)
	return append(append([]byte{}, artifactDigestPrefix...), digest[:]...)
}

var b64 = base64.StdEncoding // padded, matching the TS SDK
