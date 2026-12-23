// Package ooxml reads and edits Word documents (DOCX) at the byte level
// (GLD-119): an edit replaces the exact bytes it targets and every other byte,
// every other part included, is copied as it was. Nothing is parsed into an
// object model and written back, so a letter keeps the layout Word gave it.
//
// Open reads an archive within decompression limits, Scan outlines one
// WordprocessingML part (paragraphs, runs, tables, content controls) with byte
// positions, and the Outline methods return Splices, applied by Apply. Text
// positions are counted in characters (runes) inside a paragraph. The package
// knows nothing about templates; internal/lettertemplate builds on it.
package ooxml
