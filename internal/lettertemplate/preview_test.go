package lettertemplate

import (
	"strings"
	"testing"

	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/ooxml"
)

// TestSampleValues fills every field, so a preview is never refused.
func TestSampleValues(t *testing.T) {
	for _, long := range []bool{false, true} {
		values := sampleValues(long)
		for _, f := range catalogue {
			if f.List || f.ListCode() != "" {
				continue
			}
			if values.Texts[f.Code] == "" {
				t.Errorf("no example for %s", f.Code)
			}
		}
		for list, rows := range values.Lists {
			for i, row := range rows {
				for code, value := range row {
					if value == "" {
						t.Errorf("no example for %s, row %d of %s", code, i, list)
					}
				}
			}
		}
	}
}

func TestSampleFillsTheLetter(t *testing.T) {
	for long, rows := range map[bool]int{false: standardRows, true: longRows} {
		out, notices, err := fill(prepareFixture(t), sampleValues(long))
		if err != nil || len(notices) != 0 {
			t.Fatalf("long=%v: %v, notices %v", long, err, notices)
		}
		body := strings.Join(texts(t, out, ooxml.DocumentPart), "|")
		if got := strings.Count(body, "|900101|"); got != rows {
			t.Errorf("long=%v: %d rows, want %d", long, got, rows)
		}
		if strings.Contains(body, longText) != long {
			t.Errorf("long=%v: %q", long, body)
		}
	}
}
