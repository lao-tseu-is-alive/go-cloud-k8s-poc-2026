package coretest

import (
	"reflect"
	"strings"
	"testing"
	"unicode"
)

// AssertStateCovers fails unless every field of the update input (a struct
// value, embedded structs included) has a key in state, the full audit state
// of the record: a field people may edit is recorded by its *_UPDATED event
// (GLD-105). A field named FooBar is looked up as foo_bar unless aliases
// renames it; ignored lists the fields that are not record state (the
// operator, the reason, ...); ExpectedVersion, the version an edit is based
// on (GLD-106), is never record state.
func AssertStateCovers(t testing.TB, input any, state map[string]any, aliases map[string]string, ignored ...string) {
	t.Helper()
	skip := map[string]bool{"ExpectedVersion": true}
	for _, name := range ignored {
		skip[name] = true
	}
	for _, field := range inputFields(reflect.TypeOf(input)) {
		if skip[field] {
			continue
		}
		key, renamed := aliases[field]
		if !renamed {
			key = snakeCase(field)
		}
		if _, ok := state[key]; !ok {
			t.Errorf("the audit state misses %q (input field %s): an edited field must be recorded", key, field)
		}
	}
}

// inputFields lists the exported field names of a struct type, flattening
// embedded structs.
func inputFields(typ reflect.Type) []string {
	if typ.Kind() == reflect.Pointer {
		typ = typ.Elem()
	}
	var names []string
	for field := range typ.Fields() {
		if !field.IsExported() {
			continue
		}
		if field.Anonymous && field.Type.Kind() == reflect.Struct {
			names = append(names, inputFields(field.Type)...)
			continue
		}
		names = append(names, field.Name)
	}
	return names
}

// snakeCase turns a Go field name into a snake_case key (OfficialDate ->
// official_date, CHRegisterRef -> ch_register_ref).
func snakeCase(name string) string {
	runes := []rune(name)
	var b strings.Builder
	for i, r := range runes {
		if unicode.IsUpper(r) && i > 0 {
			prevLower := unicode.IsLower(runes[i-1])
			nextLower := i+1 < len(runes) && unicode.IsLower(runes[i+1])
			if prevLower || (nextLower && unicode.IsUpper(runes[i-1])) {
				b.WriteByte('_')
			}
		}
		b.WriteRune(unicode.ToLower(r))
	}
	return b.String()
}
