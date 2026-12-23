package ooxml

import (
	"encoding/xml"
	"fmt"
	"strings"
)

// externalKinds lists the kinds (the last step of their type URI) of the
// relationships of a .rels part whose target is outside the archive.
func externalKinds(raw []byte) ([]string, error) {
	var doc struct {
		Relationships []struct {
			Type string `xml:"Type,attr"`
			Mode string `xml:"TargetMode,attr"`
		} `xml:"Relationship"`
	}
	if err := xml.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("%w: relationships: %w", ErrInvalid, err)
	}
	var kinds []string
	for _, r := range doc.Relationships {
		if strings.EqualFold(r.Mode, "External") {
			kinds = append(kinds, r.Type[strings.LastIndex(r.Type, "/")+1:])
		}
	}
	return kinds, nil
}
