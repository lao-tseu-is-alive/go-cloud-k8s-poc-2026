// Package lettertemplate turns Word letters into templates and produces the
// letters of the cases from them (GLD-119).
//
// An employee holding the TEMPLATE_MANAGER role uploads an existing letter and
// says which pieces of its text are fields of the server's catalogue
// (catalogue.go). The letter itself stays the layout: a template version holds
// it as it was uploaded, and a working copy where each field is a Word content
// control tagged with the field's code. The working copy opens in Word; edited
// there and uploaded again, its controls tell where the fields are. A template
// belongs to one case type; its versions are numbered and immutable.
//
// A column of a list ("trees[].name") is placed on one table row, repeated for
// each element; the rows below that look like it are examples and are removed
// from the produced letter.
//
// GenerateLetter fills the last version with the data of an open case the
// caller may contribute to, reading only what the caller may read, and
// deposits the DOCX on the case as a draft document. A required field without
// a value refuses the letter. The PDF of a DOCX document is converted on
// request by Gotenberg, an optional service (pdf.go).
package lettertemplate
