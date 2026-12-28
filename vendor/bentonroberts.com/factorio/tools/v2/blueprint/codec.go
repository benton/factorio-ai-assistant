// Package blueprint models Factorio 2.x blueprints and their exchange-string
// encoding: a version byte '0' followed by base64 of zlib-deflated JSON.
package blueprint

import (
	"bytes"
	"compress/zlib"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

// DecodeRaw converts an exchange string to its JSON payload. Bare JSON
// (leading '{') is accepted unchanged, as the game does since 2.0.
func DecodeRaw(s string) ([]byte, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, fmt.Errorf("empty input")
	}
	if s[0] == '{' {
		return []byte(s), nil
	}
	if s[0] != '0' {
		return nil, fmt.Errorf("unsupported exchange string version %q", s[0])
	}
	compressed, err := base64.StdEncoding.DecodeString(s[1:])
	if err != nil {
		return nil, fmt.Errorf("base64 decode: %w", err)
	}
	zr, err := zlib.NewReader(bytes.NewReader(compressed))
	if err != nil {
		return nil, fmt.Errorf("zlib: %w", err)
	}
	defer zr.Close()
	out, err := io.ReadAll(zr)
	if err != nil {
		return nil, fmt.Errorf("zlib read: %w", err)
	}
	return out, nil
}

// EncodeRaw converts a JSON payload to an exchange string.
func EncodeRaw(jsonBytes []byte) (string, error) {
	var buf bytes.Buffer
	zw, err := zlib.NewWriterLevel(&buf, zlib.BestCompression)
	if err != nil {
		return "", err
	}
	if _, err := zw.Write(jsonBytes); err != nil {
		return "", err
	}
	if err := zw.Close(); err != nil {
		return "", err
	}
	return "0" + base64.StdEncoding.EncodeToString(buf.Bytes()), nil
}

// Decode parses an exchange string (or bare JSON) into a typed Envelope.
func Decode(s string) (*Envelope, error) {
	raw, err := DecodeRaw(s)
	if err != nil {
		return nil, err
	}
	var env Envelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, fmt.Errorf("blueprint JSON: %w", err)
	}
	if env.Blueprint == nil && env.Book == nil {
		return nil, fmt.Errorf("input contains neither blueprint nor blueprint_book")
	}
	return &env, nil
}

// Encode serializes an Envelope to an exchange string.
func Encode(env *Envelope) (string, error) {
	raw, err := json.Marshal(env)
	if err != nil {
		return "", err
	}
	return EncodeRaw(raw)
}
