package ooxml

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"
)

var (
	textEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")
	attrEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "\n", " ", "\r", " ", "\t", " ")

	namedReferences = map[string]string{"amp": "&", "lt": "<", "gt": ">", "quot": `"`, "apos": "'"}
)

// ValidText reports whether a value can be written in an XML document.
func ValidText(s string) bool {
	return utf8.ValidString(s) && !strings.ContainsFunc(s, func(r rune) bool {
		return r < 0x20 && r != '\t' && r != '\n' || r == 0xFFFE || r == 0xFFFF
	})
}

// unescape decodes character data, each reference giving one character, so the
// positions in the text and in the raw bytes correspond.
func unescape(raw string) (string, error) {
	if strings.Contains(raw, "<") {
		return "", fmt.Errorf("%w: a comment or a CDATA section inside a text", ErrInvalid)
	}
	var out strings.Builder
	for {
		before, after, found := strings.Cut(raw, "&")
		out.WriteString(before)
		if !found {
			return out.String(), nil
		}
		name, rest, _ := strings.Cut(after, ";")
		value, err := reference(name)
		if err != nil {
			return "", err
		}
		out.WriteString(value)
		raw = rest
	}
}

// reference decodes a character reference without its "&" and ";".
func reference(name string) (string, error) {
	if value, ok := namedReferences[name]; ok {
		return value, nil
	}
	if digits, ok := strings.CutPrefix(name, "#"); ok {
		base := 10
		if hex, ok := strings.CutPrefix(digits, "x"); ok {
			digits, base = hex, 16
		}
		if n, err := strconv.ParseInt(digits, base, 32); err == nil && utf8.ValidRune(rune(n)) {
			return string(rune(n)), nil
		}
	}
	return "", fmt.Errorf("%w: unknown character reference", ErrInvalid)
}

// encode writes a value inside a w:t; a line break or a tab becomes an element.
func (o *Outline) encode(value string) string {
	w := o.Prefix
	reopen := fmt.Sprintf(`<%s:t xml:space="preserve">`, w)
	return strings.NewReplacer(
		"\n", fmt.Sprintf("</%s:t><%s:br/>%s", w, w, reopen),
		"\t", fmt.Sprintf("</%s:t><%s:tab/>%s", w, w, reopen),
	).Replace(textEscaper.Replace(value))
}
