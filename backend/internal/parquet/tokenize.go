package parquet

import (
	"strings"
	"unicode"
)

const (
	// minTokenLen drops single-character noise tokens.
	minTokenLen = 2
	// maxTokenLen drops long blobs (base64, hashes embedded in text) that never get searched.
	maxTokenLen = 64
	// maxTokensPerRecord bounds per-row column growth for very large log bodies.
	maxTokensPerRecord = 128
)

// TokenizeBody splits a log body into distinct lowercase alphanumeric tokens in first-seen order.
// Queries must use the same normalization: lower(term) matched with list_contains(body_tokens, term).
func TokenizeBody(body string) []string {
	if body == "" {
		return nil
	}
	seen := make(map[string]struct{})
	var tokens []string
	fields := strings.FieldsFunc(body, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	for _, f := range fields {
		if len(f) < minTokenLen || len(f) > maxTokenLen {
			continue
		}
		f = strings.ToLower(f)
		if _, ok := seen[f]; ok {
			continue
		}
		seen[f] = struct{}{}
		tokens = append(tokens, f)
		if len(tokens) >= maxTokensPerRecord {
			break
		}
	}
	return tokens
}
