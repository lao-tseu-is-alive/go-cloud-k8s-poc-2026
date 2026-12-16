package module

import (
	"net/http"
	"testing"
)

// TestMountHTTPNeedsItsDependencies checks that the citizen's routes are never
// mounted without the document service, the blob store and a body cap.
func TestMountHTTPNeedsItsDependencies(t *testing.T) {
	if err := (&Module{cfg: Config{MaxUploadBytes: 1 << 20}}).MountHTTP(http.NewServeMux()); err == nil {
		t.Error("MountHTTP must refuse without Documents and BlobStore")
	}
}
