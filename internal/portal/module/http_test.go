package module

import (
	"net/http"
	"testing"

	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/blobstore/filestore"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/document"
)

// TestMountHTTPNeedsItsDependencies checks that the citizen's routes are never
// mounted without the document service, the blob store and a body cap.
func TestMountHTTPNeedsItsDependencies(t *testing.T) {
	store, err := filestore.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	deps := Deps{Documents: &document.Service{}, BlobStore: store}
	for name, m := range map[string]*Module{
		"no documents":  {deps: Deps{BlobStore: store}, cfg: Config{MaxUploadBytes: 1 << 20}},
		"no blob store": {deps: Deps{Documents: &document.Service{}}, cfg: Config{MaxUploadBytes: 1 << 20}},
		"no body cap":   {deps: deps},
	} {
		if err := m.MountHTTP(http.NewServeMux()); err == nil {
			t.Errorf("%s: MountHTTP must refuse", name)
		}
	}
}
