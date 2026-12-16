package main

// The citizen's plain HTTP endpoints of the portal (GLD-086), outside the
// proto contract like the employees' upload and download: a citizen uploads
// the files of an answer, then calls AnswerMyRequest with the returned
// content blob ids; it downloads only the document versions shared with it.
// Both carry their own bearer check (httpAuthMiddleware with
// core.ScopePortal) and resolve the caller as a citizen with an active portal
// account; an employee's token is refused.

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"connectrpc.com/connect"
	"github.com/google/uuid"

	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/blobstore"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/core"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/document"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/observability"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/requestid"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/portal"
)

// citizenResolver resolves the caller of a request as a citizen.
type citizenResolver interface {
	// Citizen resolves the caller of ctx; failures are Connect errors.
	Citizen(ctx context.Context) (*portal.Citizen, error)
}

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
func portalUploadHandler(docs *document.Service, citizens citizenResolver, log *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c, ok := portalCitizen(w, r, citizens)
		if !ok {
			return
		}
		res, ok := ingestUpload(w, r, docs, c.OperatorID(), log)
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
func portalContentHandler(service *portal.Service, citizens citizenResolver, store blobstore.Store, log *slog.Logger) http.HandlerFunc {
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
		if errors.Is(err, core.ErrNotFound) {
			observability.WriteJSON(w, http.StatusNotFound, map[string]string{"error": "document not found"})
			return
		}
		if err != nil {
			log.Error("portal download failed", "error", err)
			observability.WriteJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to read file"})
			return
		}
		serveStoredContent(w, r, store, storedContent{
			ref: content.StorageRef, mimeType: content.MimeType, filename: portal.DownloadName(content.Title, content.MimeType),
		}, log)
	}
}

// portalCitizen resolves the caller as a citizen, or answers 401 / 403.
func portalCitizen(w http.ResponseWriter, r *http.Request, citizens citizenResolver) (*portal.Citizen, bool) {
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
