package module

import (
	"bytes"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/blobstore"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/blobstore/filestore"
)

// largeUploadSize is above the 32 MiB r.FormFile keeps in memory, so the old
// handler needed a temporary file for it.
const largeUploadSize = 40 << 20

// multipartUpload builds a streamed multipart request: an optional text field,
// then, when size >= 0, the file field holding size bytes.
func multipartUpload(t *testing.T, size int64) *http.Request {
	t.Helper()
	body, writer := io.Pipe()
	form := multipart.NewWriter(writer)
	go func() {
		err := form.WriteField("note", "a field before the file")
		if err == nil && size >= 0 {
			var part io.Writer
			if part, err = form.CreateFormFile(uploadFormField, "large.bin"); err == nil {
				_, err = io.CopyN(part, zeroReader{}, size)
			}
		}
		if err == nil {
			err = form.Close()
		}
		_ = writer.CloseWithError(err)
	}()
	request := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/documents/upload", body)
	request.Header.Set("Content-Type", form.FormDataContentType())
	return request
}

// zeroReader yields zero bytes forever.
type zeroReader struct{}

func (zeroReader) Read(p []byte) (int, error) {
	clear(p)
	return len(p), nil
}

func TestUploadPartStreamsWithoutTemporaryDirectory(t *testing.T) {
	t.Setenv("TMPDIR", filepath.Join(t.TempDir(), "missing"))
	part, err := uploadPart(multipartUpload(t, largeUploadSize))
	if err != nil {
		t.Fatalf("uploadPart: %v", err)
	}
	defer part.Close()
	if part.FileName() != "large.bin" {
		t.Fatalf("filename = %q, want large.bin", part.FileName())
	}
	n, err := io.Copy(io.Discard, part)
	if err != nil || n != largeUploadSize {
		t.Fatalf("read %d bytes, err %v; want %d bytes", n, err, largeUploadSize)
	}
}

func TestUploadPartWithoutFile(t *testing.T) {
	if _, err := uploadPart(multipartUpload(t, -1)); !errors.Is(err, http.ErrMissingFile) {
		t.Fatalf("err = %v, want http.ErrMissingFile", err)
	}
	notMultipart := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/documents/upload", bytes.NewReader([]byte("{}")))
	notMultipart.Header.Set("Content-Type", "application/json")
	if _, err := uploadPart(notMultipart); err == nil {
		t.Fatal("a body that is not multipart must be refused")
	}
}

func TestWriteUploadError(t *testing.T) {
	cases := []struct {
		name   string
		err    error
		status int
		want   int
	}{
		{"missing file", http.ErrMissingFile, http.StatusInternalServerError, http.StatusBadRequest},
		{"too large while parsing", &http.MaxBytesError{Limit: 1}, http.StatusBadRequest, http.StatusRequestEntityTooLarge},
		{"too large while storing", &http.MaxBytesError{Limit: 1}, http.StatusInternalServerError, http.StatusRequestEntityTooLarge},
		{"malformed body", errors.New("multipart: bad part"), http.StatusBadRequest, http.StatusBadRequest},
		{"store failure", errors.New("disk full"), http.StatusInternalServerError, http.StatusInternalServerError},
	}
	for _, c := range cases {
		recorder := httptest.NewRecorder()
		writeUploadError(recorder, c.err, c.status)
		if recorder.Code != c.want {
			t.Errorf("%s: status %d, want %d", c.name, recorder.Code, c.want)
		}
	}
}

// TestFrontendConfigNotificationEmail checks that GET /config tells the SPA
// whether notifications are mailed, so it shows their preferences only then.

// TestMountHTTPNeedsItsSettings checks that the upload is never mounted
// without a body cap or a blob store, which would accept any size or fail at
// the first byte.
func TestMountHTTPNeedsItsSettings(t *testing.T) {
	for name, m := range map[string]*Module{
		"no body cap":   {deps: Deps{BlobStore: filestoreForTest(t)}},
		"no blob store": {cfg: Config{MaxUploadBytes: 1 << 20}},
	} {
		if err := m.MountHTTP(http.NewServeMux()); err == nil {
			t.Errorf("%s: MountHTTP must refuse", name)
		}
	}
}

// filestoreForTest is a blob store in a temporary directory.
func filestoreForTest(t *testing.T) blobstore.Store {
	t.Helper()
	store, err := filestore.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return store
}
