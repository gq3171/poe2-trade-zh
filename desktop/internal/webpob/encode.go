package webpob

import (
	"bytes"
	"compress/zlib"
	"encoding/base64"
	"fmt"
	"io"
	"strings"
)

const maxInflatedBytes = 8 * 1024 * 1024

// EncodePobCode compresses XML with zlib and encodes it as a PoB share code (Base64URL, no padding).
func EncodePobCode(xml string) (string, error) {
	var buf bytes.Buffer
	w := zlib.NewWriter(&buf)
	if _, err := w.Write([]byte(xml)); err != nil {
		_ = w.Close()
		return "", err
	}
	if err := w.Close(); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf.Bytes()), nil
}

// DecodePobCode inflates a PoB share code back to XML.
func DecodePobCode(code string) (string, error) {
	normalized := strings.TrimSpace(code)
	normalized = strings.ReplaceAll(normalized, "\n", "")
	normalized = strings.ReplaceAll(normalized, " ", "")
	raw, err := base64.RawURLEncoding.DecodeString(normalized)
	if err != nil {
		return "", fmt.Errorf("pob code: %w", err)
	}
	r, err := zlib.NewReader(bytes.NewReader(raw))
	if err != nil {
		return "", fmt.Errorf("pob zlib: %w", err)
	}
	defer r.Close()
	body, err := io.ReadAll(io.LimitReader(r, maxInflatedBytes+1))
	if err != nil {
		return "", fmt.Errorf("pob inflate: %w", err)
	}
	if len(body) > maxInflatedBytes {
		return "", fmt.Errorf("pob xml too large")
	}
	return string(body), nil
}
