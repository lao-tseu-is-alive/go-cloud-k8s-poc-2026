package mcpserver

import (
	"encoding/json"
	"testing"
)

func TestMCPCompactKeepsWhatAnAgentNeeds(t *testing.T) {
	api := &mcpAPI{publicURL: "https://demo.example.org"}
	answer := map[string]any{
		"case": map[string]any{
			"subjectRef":     map[string]any{"id": "c1", "kind": "SUBJECT_KIND_CASE", "displayLabel": "Permis", "createdAt": "2026-01-01T00:00:00Z"},
			"caseType":       map[string]any{"id": "t1", "code": "OPC_DEMANDE_PC", "label": "Permis de construire", "isActive": true},
			"recordMetadata": map[string]any{"version": 1},
			"description":    "",
			"outgoing":       false,
			"count":          float64(0),
		},
		"groups": []any{map[string]any{"relationshipType": map[string]any{"code": "CASE_HAS_ACTOR_REQUESTER", "label": "Affaire a demandeur", "roleLabel": "Requérant"}}},
	}
	got, err := json.Marshal(api.compact(answer))
	if err != nil {
		t.Fatal(err)
	}
	want := `{"case":{"caseType":"Permis de construire [OPC_DEMANDE_PC]","count":0,"outgoing":false,` +
		`"subjectRef":{"displayLabel":"Permis","id":"c1","kind":"SUBJECT_KIND_CASE","url":"https://demo.example.org/cases/c1"}},` +
		`"groups":[{"relationshipType":"Requérant [CASE_HAS_ACTOR_REQUESTER]"}]}`
	if string(got) != want {
		t.Fatalf("compact:\n got %s\nwant %s", got, want)
	}
	stable := api.subjectURL(map[string]any{"id": "c2", "kind": "SUBJECT_KIND_CASE", "businessRef": "2026-000087", "businessRefNamespace": "OPC"})
	if stable != "https://demo.example.org/cases/ref/OPC/2026-000087" {
		t.Errorf("a case with a reference links by reference, got %s", stable)
	}
	for in, out := range map[string]string{"open": "CASE_STATUS_OPEN", " CASE_STATUS_CLOSED ": "CASE_STATUS_CLOSED", "": ""} {
		if v := enumValue("CASE_STATUS_", in); v != out {
			t.Errorf("enumValue(%q) = %q, want %q", in, v, out)
		}
	}
}
