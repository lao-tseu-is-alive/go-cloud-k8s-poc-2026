package main

import (
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"strings"
	"unicode"
)

// defaultIndexPath is the documentation index (level 1) that must link every
// page of its directory.
const defaultIndexPath = "docs/README.md"

var (
	// inlineLinkPattern captures the target of a Markdown inline link or image.
	inlineLinkPattern = regexp.MustCompile(`\]\(([^()\s]+)(?:\s+"[^"]*")?\)`)
	// inlineCodePattern matches a code span, whose content is not a link.
	inlineCodePattern = regexp.MustCompile("`[^`]*`")
	// headingPattern captures the text of an ATX heading.
	headingPattern = regexp.MustCompile(`^#{1,6}\s+(.*?)\s*#*\s*$`)
)

// markdownFile is a parsed Markdown file: its links and the anchors of its
// headings.
type markdownFile struct {
	links   []markdownLink
	anchors map[string]bool
}

// markdownLink is one relative link and the line it is on.
type markdownLink struct {
	line   int
	target string
}

// checkLinks verifies that every relative link of every inventory Markdown file
// leads to an inventory file or directory, and to an existing heading when it
// names an anchor of a Markdown file; and that indexPath links every other
// Markdown page of its directory.
func checkLinks(source fs.FS, files []string, indexPath string) ([]finding, error) {
	inventory, directories := inventorySets(files)
	parsed := map[string]markdownFile{}
	for _, file := range files {
		if !strings.HasSuffix(file, ".md") {
			continue
		}
		content, err := fs.ReadFile(source, file)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", file, err)
		}
		parsed[file] = parseMarkdown(string(content))
	}
	var findings []finding
	for file, document := range parsed {
		for _, link := range document.links {
			if message := checkLink(file, link.target, inventory, directories, parsed); message != "" {
				findings = append(findings, finding{path: file, line: link.line, message: message})
			}
		}
	}
	return append(findings, checkIndex(indexPath, files, parsed)...), nil
}

// inventorySets returns the inventory files and every directory holding one.
func inventorySets(files []string) (map[string]bool, map[string]bool) {
	inventory := make(map[string]bool, len(files))
	directories := map[string]bool{}
	for _, file := range files {
		inventory[file] = true
		for dir := path.Dir(file); dir != "." && !directories[dir]; dir = path.Dir(dir) {
			directories[dir] = true
		}
	}
	return inventory, directories
}

// checkLink returns why the target of a link written in file is broken, or "".
func checkLink(file, target string, inventory, directories map[string]bool, parsed map[string]markdownFile) string {
	if isExternalTarget(target) {
		return ""
	}
	filePart, anchor, _ := strings.Cut(target, "#")
	resolved := file
	if filePart != "" {
		resolved = path.Clean(path.Join(path.Dir(file), filePart))
		if !inventory[resolved] && !directories[strings.TrimSuffix(resolved, "/")] {
			return fmt.Sprintf("link to %s: no such file in the repository", target)
		}
	}
	if anchor == "" {
		return ""
	}
	document, isMarkdown := parsed[resolved]
	if isMarkdown && !document.anchors[strings.ToLower(anchor)] {
		return fmt.Sprintf("link to %s: no heading with anchor #%s", target, anchor)
	}
	return ""
}

// isExternalTarget reports a link the checker does not resolve: a URL, an
// e-mail address or a path from the site root.
func isExternalTarget(target string) bool {
	if strings.HasPrefix(target, "/") {
		return true
	}
	scheme, _, found := strings.Cut(target, ":")
	return found && !strings.ContainsAny(scheme, "/#.")
}

// checkIndex reports every Markdown page of the index's directory that the
// index does not link.
func checkIndex(indexPath string, files []string, parsed map[string]markdownFile) []finding {
	index, found := parsed[indexPath]
	if !found {
		return []finding{{path: indexPath, message: "documentation index is missing"}}
	}
	linked := map[string]bool{}
	for _, link := range index.links {
		filePart, _, _ := strings.Cut(link.target, "#")
		if filePart != "" && !isExternalTarget(link.target) {
			linked[path.Clean(path.Join(path.Dir(indexPath), filePart))] = true
		}
	}
	var findings []finding
	for _, file := range files {
		if path.Dir(file) == path.Dir(indexPath) && strings.HasSuffix(file, ".md") && file != indexPath && !linked[file] {
			findings = append(findings, finding{path: indexPath, message: "the index does not link " + file})
		}
	}
	return findings
}

// parseMarkdown collects the links outside code and the heading anchors of a
// Markdown text.
func parseMarkdown(content string) markdownFile {
	document := markdownFile{anchors: map[string]bool{}}
	slugs := map[string]int{}
	inFence := false
	for number, line := range strings.Split(content, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		if match := headingPattern.FindStringSubmatch(line); match != nil {
			document.anchors[uniqueSlug(headingSlug(match[1]), slugs)] = true
		}
		for _, match := range inlineLinkPattern.FindAllStringSubmatch(inlineCodePattern.ReplaceAllString(line, ""), -1) {
			document.links = append(document.links, markdownLink{line: number + 1, target: match[1]})
		}
	}
	return document
}

// headingSlug is the anchor GitHub gives a heading: lower case, letters,
// digits, spaces, hyphens and underscores kept, spaces turned into hyphens.
func headingSlug(heading string) string {
	heading = inlineLinkPattern.ReplaceAllString(heading, "]")
	var slug strings.Builder
	for _, char := range strings.ToLower(heading) {
		switch {
		case char == ' ':
			slug.WriteRune('-')
		case char == '-' || char == '_' || unicode.IsLetter(char) || unicode.IsDigit(char):
			slug.WriteRune(char)
		}
	}
	return slug.String()
}

// uniqueSlug numbers a repeated slug the way GitHub does (-1, -2, ...).
func uniqueSlug(slug string, seen map[string]int) string {
	count := seen[slug]
	seen[slug] = count + 1
	if count == 0 {
		return slug
	}
	return fmt.Sprintf("%s-%d", slug, count)
}
