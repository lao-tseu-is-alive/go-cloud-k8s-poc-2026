package module

// The citizen's plain HTTP endpoints of the portal (GLD-086), outside the
// proto contract like the employees' upload and download: a citizen uploads
// the files of an answer, then calls AnswerMyRequest with the returned
// content blob ids; it downloads only the document versions shared with it.
// Both carry their own bearer check (httpserver.BearerAuth with
// rights.ScopePortal) and resolve the caller as a citizen with an active portal
// account; an employee's token is refused.

import (
	"errors"
	"log/slog"
	"net/http"

	"connectrpc.com/connect"
	"github.com/google/uuid"

	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/blobstore"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/document"
	documentmodule "github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/document/module"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/apperr"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/httpserver"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/observability"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/requestid"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/portal"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/rights"
)

// portalUploadResponse is what a citizen learns of its upload: never the
// storage reference, the digest nor whether identical content was known.
type portalUploadResponse struct {
	// ContentBlobID is the content to attach to the answer.
	ContentBlobID string `json:"contentBlobId"`
	// Filename is the client filename, proposed as the document title.
	Filename string `json:"filename"`
	// MimeType is the detected content type.
	MimeType string `json:"mimeType"`
	// FileSizeBytes is the size, as a string like the proto3 JSON int64.
	FileSizeBytes int64 `json:"fileSizeBytes,string"`
}

// portalUploadHandler stores a file a citizen sends with an answer.
func portalUploadHandler(docs *document.Service, citizens *Module, log *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c, ok := portalCitizen(w, r, citizens)
		if !ok {
			return
		}
		res, ok := documentmodule.IngestUpload(w, r, docs, c.OperatorID(), log)
		if !ok {
			return
		}
		log.Info("portal content uploaded", "content_blob_id", res.Blob.ID, "size", res.Blob.FileSizeBytes,
			"mime", res.Blob.MimeType, "request_id", requestid.FromContext(r.Context()))
		observability.WriteJSON(w, http.StatusCreated, portalUploadResponse{
			ContentBlobID: res.Blob.ID.String(), Filename: res.Filename, MimeType: res.Blob.MimeType, FileSizeBytes: res.Blob.FileSizeBytes,
		})
	}
}

// portalContentHandler streams a document version shared with the citizen;
// the download is recorded in the access log first.
func portalContentHandler(service *portal.Service, citizens *Module, store blobstore.Store, log *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		versionID, err := uuid.Parse(r.PathValue("version_id"))
		if err != nil || len(r.URL.Query()) > 0 {
			observability.WriteJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid document version"})
			return
		}
		c, ok := portalCitizen(w, r, citizens)
		if !ok {
			return
		}
		content, err := service.SharedContent(r.Context(), c, versionID)
		if errors.Is(err, apperr.ErrNotFound) {
			observability.WriteJSON(w, http.StatusNotFound, map[string]string{"error": "document not found"})
			return
		}
		if err != nil {
			log.Error("portal download failed", "error", err)
			observability.WriteJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to read file"})
			return
		}
		documentmodule.ServeStoredContent(w, r, store, documentmodule.StoredContent{
			Ref: content.StorageRef, MimeType: content.MimeType, Filename: portal.DownloadName(content.Title, content.MimeType),
		}, log)
	}
}

// portalCitizen resolves the caller as a citizen, or answers 401 / 403.
func portalCitizen(w http.ResponseWriter, r *http.Request, citizens *Module) (*portal.Citizen, bool) {
	c, err := citizens.Citizen(r.Context())
	if err == nil {
		return c, true
	}
	status := http.StatusForbidden
	if connect.CodeOf(err) == connect.CodeUnauthenticated {
		status = http.StatusUnauthorized
	}
	observability.WriteJSON(w, status, map[string]string{"error": "the portal is for citizens with an active account"})
	return nil, false
}

// MountHTTP mounts the citizen's upload (body capped at Config.MaxUploadBytes)
// and download on mux, both for a portal token only (rights.ScopePortal); it
// needs Deps.Documents and Deps.BlobStore.
func (m *Module) MountHTTP(mux *http.ServeMux) error {
	if m.deps.Documents == nil || m.deps.BlobStore == nil {
		return errors.New("portal module: Documents and BlobStore are required to mount the upload and download routes")
	}
	if m.cfg.MaxUploadBytes <= 0 {
		return errors.New("portal module: MaxUploadBytes must be positive to mount the upload")
	}
	log := m.deps.Logger
	mux.Handle("POST /api/portal/uploads", httpserver.BearerAuth(m.deps.Verifier, log, rights.ScopePortal,
		http.MaxBytesHandler(portalUploadHandler(m.deps.Documents, m, log), m.cfg.MaxUploadBytes)))
	mux.Handle("GET /api/portal/documents/{version_id}/content", httpserver.BearerAuth(m.deps.Verifier, log, rights.ScopePortal,
		portalContentHandler(m.service, m, m.deps.BlobStore, log)))
	return nil
}
