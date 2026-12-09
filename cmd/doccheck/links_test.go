package main

import (
	"strings"
	"testing"
	"testing/fstest"
)

const validIndex = "# Index\n\n- [Guide](GUIDE.md)\n- [Back](../README.md#getting-started)\n"

func linkFixture(readme, index, guide string) (fstest.MapFS, []string) {
	source := fstest.MapFS{
		"README.md":      {Data: []byte(readme)},
		"docs/README.md": {Data: []byte(index)},
		"docs/GUIDE.md":  {Data: []byte(guide)},
		"scripts/run.sh": {Data: []byte("#!/bin/sh\n")},
	}
	return source, []string{"README.md", "docs/GUIDE.md", "docs/README.md", "scripts/run.sh"}
}

func TestCheckLinksAcceptsValidLinks(t *testing.T) {
	t.Parallel()

	readme := "# Project\n\n## Getting started\n\nSee [the index](docs/README.md), [scripts](scripts/), " +
		"[run](scripts/run.sh), [a site](https://example.org/x) and [mail](mailto:a@example.org).\n" +
		"Code is not a link: `[x](missing.md)`.\n\n```text\n[y](missing.md)\n```\n\n## Getting started\n\n[Second](#getting-started-1)\n"
	guide := "# Guide — overview\n\n[Self](#guide--overview) and [index](README.md).\n"
	source, files := linkFixture(readme, validIndex, guide)
	findings, err := checkLinks(source, files, defaultIndexPath)
	if err != nil {
		t.Fatalf("checkLinks() error = %v", err)
	}
	if len(findings) != 0 {
		t.Fatalf("checkLinks() findings = %v", findings)
	}
}

func TestCheckLinksRejectsBrokenLinks(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		readme   string
		index    string
		wantText string
	}{
		{
			name:     "missing file",
			readme:   "# Project\n\n[Gone](docs/GONE.md)\n",
			index:    validIndex,
			wantText: "link to docs/GONE.md: no such file",
		},
		{
			name:     "missing anchor",
			readme:   "# Project\n\n[Guide](docs/GUIDE.md#nowhere)\n",
			index:    validIndex,
			wantText: "no heading with anchor #nowhere",
		},
		{
			name:     "missing local anchor",
			readme:   "# Project\n\n[Here](#elsewhere)\n",
			index:    validIndex,
			wantText: "no heading with anchor #elsewhere",
		},
		{
			name:     "page left out of the index",
			readme:   "# Project\n\n## Getting started\n",
			index:    "# Index\n\n- [Back](../README.md)\n",
			wantText: "the index does not link docs/GUIDE.md",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			source, files := linkFixture(test.readme, test.index, "# Guide\n")
			findings, err := checkLinks(source, files, defaultIndexPath)
			if err != nil {
				t.Fatalf("checkLinks() error = %v", err)
			}
			if !findFinding(findings, test.wantText) {
				t.Fatalf("checkLinks() findings = %v, want text %q", findings, test.wantText)
			}
		})
	}
}

func TestCheckLinksRequiresTheIndex(t *testing.T) {
	t.Parallel()

	source, files := linkFixture("# Project\n", validIndex, "# Guide\n")
	findings, err := checkLinks(source, files, "docs/INDEX.md")
	if err != nil {
		t.Fatalf("checkLinks() error = %v", err)
	}
	if !findFinding(findings, "documentation index is missing") {
		t.Fatalf("checkLinks() findings = %v", findings)
	}
}

func TestHeadingSlugFollowsGitHub(t *testing.T) {
	t.Parallel()

	for heading, want := range map[string]string{
		"Key paths": "key-paths",
		"API routing — two surfaces (REST + RPC)": "api-routing--two-surfaces-rest--rpc",
		"Scripts (`scripts/`)":                    "scripts-scripts",
		"Déploiement en production":               "déploiement-en-production",
	} {
		if got := headingSlug(heading); got != want {
			t.Errorf("headingSlug(%q) = %q, want %q", heading, got, want)
		}
	}
	if !strings.HasPrefix(uniqueSlug("a", map[string]int{"a": 1}), "a-1") {
		t.Error("uniqueSlug() does not number a repeated slug")
	}
}
