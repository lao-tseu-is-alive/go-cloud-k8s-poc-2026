package main

import (
	"io/fs"
	"os"
	"testing"
)

// TestEmbeddedFrontendIsComplete checks that every file of the built SPA is
// embedded: a plain //go:embed dir/* pattern silently drops the files whose
// names start with "_" or ".", such as Vite's _plugin-vue_export-helper chunk.
func TestEmbeddedFrontendIsComplete(t *testing.T) {
	embedded, err := fs.Sub(frontendFiles, "goeland-front/dist")
	if err != nil {
		t.Fatal(err)
	}
	err = fs.WalkDir(os.DirFS("goeland-front/dist"), ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		if _, statErr := fs.Stat(embedded, path); statErr != nil {
			t.Errorf("%s is built but not embedded: %v", path, statErr)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
