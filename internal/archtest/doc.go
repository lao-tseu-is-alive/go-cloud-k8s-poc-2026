// Package archtest holds no code: its test, TestImportLayers, enforces the
// layers of the repository's Go packages (GLD-113), so that internal/ keeps a
// structure. Every package under internal/ and cmd/ is classified in a layer;
// a package may import only packages of a lower layer, or of the same layer
// when that layer allows it, and an unclassified package fails the test.
package archtest
