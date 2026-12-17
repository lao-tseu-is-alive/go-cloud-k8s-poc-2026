package core

import "testing"

func TestSubjectKindValid(t *testing.T) {
	valid := []SubjectKind{SubjectKindCase, SubjectKindDocument, SubjectKindThing, SubjectKindActor, SubjectKindUser, SubjectKindOrgUnit}
	for _, k := range valid {
		if !k.Valid() {
			t.Fatalf("%q should be valid", k)
		}
	}
	for _, k := range []SubjectKind{SubjectKindUnspecified, SubjectKind("BOGUS")} {
		if k.Valid() {
			t.Fatalf("%q should be invalid", k)
		}
	}
}
