package main

import (
	"bufio"
	"errors"
	"io"
	"log/slog"
	"mime"
	"mime/multipart"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/authadapter"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/blobstore"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/core"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/document"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/observability"
)

// uploadFormField is the multipart form field carrying the file bytes.
const uploadFormField = "file"

// httpAuthMiddleware guards a plain HTTP handler (one that is NOT served through
// the Connect/Vanguard transcoder, and therefore misses the Connect auth
// interceptor) with the same bearer-token verifier used everywhere else, and
// requires scope (e.g. core.ScopeWrite for uploads, which register content). On
// success the authenticated user is stored in the request context.
func httpAuthMiddleware(verifier authadapter.TokenVerifier, log *slog.Logger, scope string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if verifier == nil {
			observability.WriteJSON(w, http.StatusInternalServerError, map[string]string{"error": "token verifier is not configured"})
			return
		}
		parts := strings.Fields(r.Header.Get("Authorization"))
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") || parts[1] == "" {
			observability.WriteJSON(w, http.StatusUnauthorized, map[string]string{"error": "valid bearer token is required"})
			return
		}
		user, err := verifier.VerifyBearerToken(r.Context(), parts[1])
		if err != nil || user == nil || user.AppUserID <= 0 {
			log.Warn("bearer token verification failed", "error", err, "path", r.URL.Path)
			observability.WriteJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid bearer token"})
			return
		}
		if !user.HasScope(scope) {
			observability.WriteJSON(w, http.StatusForbidden, map[string]string{"error": "required scope is missing"})
			return
		}
		next.ServeHTTP(w, r.WithContext(authadapter.ContextWithUser(r.Context(), user)))
	})
}

// uploadResponse describes the registered content; the client passes
// ContentBlobID to CreateDocument or AddDocumentVersion. Field names are
// camelCase to match the JSON shape produced by the Vanguard REST transcoder.
type uploadResponse struct {
	// ContentBlobID is the registered content_blob, the trusted content reference.
	ContentBlobID string `json:"contentBlobId"`
	// Reused is true when identical content was already known: the upload was
	// deduplicated and the existing blob returned (accepted existence-oracle
	// risk, IMPLEMENTATION_STATUS §3g).
	Reused bool `json:"reused"`
	// SHA256 is the server-computed lower-case hex digest of the bytes.
	SHA256 string `json:"sha256"`
	// FileSizeBytes is the server-measured size of the bytes.
	FileSizeBytes int64 `json:"fileSizeBytes"`
	// MimeType is the client-declared type unless absent or generic, else the
	// type implied by the file extension, else one sniffed from the first bytes.
	MimeType string `json:"mimeType"`
	// Filename is the original client filename, informational only.
	Filename string `json:"filename"`
}

// uploadHandler ingests an uploaded file through the document service: the
// bytes are stored, the SHA-256 and size are computed server-side and the
// content is registered as a content_blob, deduplicated globally. It does NOT
// create a document: the client follows up with CreateDocument or
// AddDocumentVersion (which own validation, governance and audit) using the
// returned contentBlobId. The request body size is capped by the caller via
// http.MaxBytesHandler.
func uploadHandler(docs *document.Service, log *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user, _ := authadapter.UserFromContext(r.Context())
		res, ok := ingestUpload(w, r, docs, core.OperatorID(user), log)
		if !ok {
			return
		}
		log.Info("document content uploaded",
			"content_blob_id", res.Blob.ID,
			"size", res.Blob.FileSizeBytes,
			"mime", res.Blob.MimeType,
			"reused", res.Reused,
			"request_id", core.RequestIDFromContext(r.Context()),
		)
		status := http.StatusCreated
		if res.Reused {
			status = http.StatusOK
		}
		observability.WriteJSON(w, status, uploadResponse{
			ContentBlobID: res.Blob.ID.String(),
			Reused:        res.Reused,
			SHA256:        res.Blob.SHA256,
			FileSizeBytes: res.Blob.FileSizeBytes,
			MimeType:      res.Blob.MimeType,
			Filename:      res.Filename,
		})
	}
}

// contentHandler streams the bytes of a document version, the current one or
// the one named by ?versionId= (GLD-049): the caller needs READ on the
// document, so content is reached through its governed document and never by a
// raw storage reference. Seekable objects are served with http.ServeContent
// (range requests); others are streamed.
func contentHandler(docs *document.Service, store blobstore.Store, log *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		documentID, versionID, err := contentRequest(r)
		if err != nil {
			observability.WriteJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		user, _ := authadapter.UserFromContext(r.Context())
		blob, err := docs.Content(r.Context(), core.OperatorID(user), documentID, versionID)
		if err != nil {
			writeContentError(w, log, err)
			return
		}
		serveStoredContent(w, r, store, storedContent{ref: blob.StorageRef, mimeType: blob.MimeType, blobID: blob.ID}, log)
	}
}

// storedContent names bytes to serve: where they are, their type, the blob id
// for the logs and, when set, the filename the browser saves them as.
type storedContent struct {
	ref, mimeType, filename string
	blobID                  uuid.UUID
}

// serveStoredContent streams stored bytes: seekable objects with
// http.ServeContent (range requests), others copied.
func serveStoredContent(w http.ResponseWriter, r *http.Request, store blobstore.Store, c storedContent, log *slog.Logger) {
	obj, err := store.Get(r.Context(), c.ref)
	if errors.Is(err, blobstore.ErrInvalidRef) || errors.Is(err, blobstore.ErrNotFound) {
		observability.WriteJSON(w, http.StatusNotFound, map[string]string{"error": "content not found"})
		return
	}
	if err != nil {
		log.Error("download: open blob failed", "error", err, "content_blob_id", c.blobID)
		observability.WriteJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to read file"})
		return
	}
	defer obj.Close()
	contentType := c.mimeType
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	w.Header().Set("Content-Type", contentType)
	if c.filename != "" {
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": c.filename}))
	}
	info := obj.Info()
	if seeker, ok := obj.(io.ReadSeeker); ok {
		http.ServeContent(w, r, info.Name, info.ModTime, seeker)
		return
	}
	if _, err := io.Copy(w, obj); err != nil {
		log.Warn("download: stream interrupted", "error", err, "content_blob_id", c.blobID)
	}
}

// contentRequest reads the document id (path) and the optional version id
// (?versionId=) of a content download; any other query parameter is refused.
func contentRequest(r *http.Request) (uuid.UUID, *uuid.UUID, error) {
	documentID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		return uuid.Nil, nil, errors.New("invalid document id")
	}
	query := r.URL.Query()
	for name := range query {
		if name != "versionId" {
			return uuid.Nil, nil, errors.New("unknown query parameter " + strconv.Quote(name))
		}
	}
	raw := query.Get("versionId")
	if raw == "" {
		return documentID, nil, nil
	}
	versionID, err := uuid.Parse(raw)
	if err != nil {
		return uuid.Nil, nil, errors.New("invalid version id")
	}
	return documentID, &versionID, nil
}

// writeContentError answers a refused or failed content download: an unknown
// document, version or content and an unreadable document are told apart as
// 404 and 403, like the Connect API.
func writeContentError(w http.ResponseWriter, log *slog.Logger, err error) {
	switch {
	case errors.Is(err, core.ErrNotFound):
		observability.WriteJSON(w, http.StatusNotFound, map[string]string{"error": "document content not found"})
	case errors.Is(err, core.ErrPermissionDenied):
		observability.WriteJSON(w, http.StatusForbidden, map[string]string{"error": "permission denied"})
	case errors.Is(err, core.ErrInvalidInput):
		observability.WriteJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
	default:
		log.Error("download: read content failed", "error", err)
		observability.WriteJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to read file"})
	}
}

// frontendConfigHandler tells the SPA how to authenticate: "dev" mode expects a
// manually entered static token, "jwt" mode mints tokens from authBaseUrl,
// "demo" mode lists the demo users to sign in as (GLD-085). It also says
// whether an elimination destroys records or is only simulated, which base
// map the object pages show (GLD-080) and whether notifications are also
// mailed (by serve's SMTP relay, GLD-102, or by `goeland-server notify`, GLD-112).
func frontendConfigHandler(config serverConfig) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		body := map[string]any{
			"authMode":          config.AuthMode,
			"authBaseUrl":       config.AuthServerURL,
			"disposalEnabled":   config.DisposalEnabled,
			"mapSource":         config.MapSource,
			"notificationEmail": config.notificationsMailed(),
		}
		if config.demo != nil {
			body["demo"] = config.demo.frontend()
		}
		observability.WriteJSON(w, http.StatusOK, body)
	}
}

// ingestUpload reads the multipart file field of r and stores it through the
// document service as operatorID; on failure it writes the error answer and
// reports false.
func ingestUpload(w http.ResponseWriter, r *http.Request, docs *document.Service, operatorID string, log *slog.Logger) (document.IngestResult, bool) {
	part, err := uploadPart(r)
	if err != nil {
		writeUploadError(w, err, http.StatusBadRequest)
		return document.IngestResult{}, false
	}
	defer part.Close()

	// Peek the first bytes for content sniffing without consuming the stream,
	// then hand the buffered reader to the service.
	buffered := bufio.NewReader(part)
	peek, _ := buffered.Peek(512)
	mimeType := detectMimeType(part.FileName(), part.Header.Get("Content-Type"), peek)
	res, err := docs.IngestContent(r.Context(), buffered, part.FileName(), mimeType, operatorID)
	if err != nil {
		if _, tooLarge := errors.AsType[*http.MaxBytesError](err); !tooLarge {
			log.Error("upload: ingest content failed", "error", err)
		}
		writeUploadError(w, err, http.StatusInternalServerError)
		return document.IngestResult{}, false
	}
	return res, true
}

// uploadPart returns the part of the file field, read as a stream: r.FormFile
// would copy a file above 32 MiB into a temporary file, and the container image
// (FROM scratch, read-only) has no temporary directory (GLD-104). Parts before
// it are skipped.
func uploadPart(r *http.Request) (*multipart.Part, error) {
	reader, err := r.MultipartReader()
	if err != nil {
		return nil, err
	}
	for {
		part, err := reader.NextPart()
		if errors.Is(err, io.EOF) {
			return nil, http.ErrMissingFile
		}
		if err != nil {
			return nil, err
		}
		if part.FormName() == uploadFormField && part.FileName() != "" {
			return part, nil
		}
	}
}

// writeUploadError answers a failed upload: a missing file field is told as
// such, a body above the limit is 413 (http.MaxBytesReader surfaces it whenever
// the body is read), any other failure answers status: 400 while the request
// is parsed, 500 once the bytes are being stored.
func writeUploadError(w http.ResponseWriter, err error, status int) {
	if errors.Is(err, http.ErrMissingFile) {
		observability.WriteJSON(w, http.StatusBadRequest, map[string]string{"error": "missing form file field \"" + uploadFormField + "\""})
		return
	}
	if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
		observability.WriteJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "uploaded file is too large"})
		return
	}
	if status == http.StatusBadRequest {
		observability.WriteJSON(w, status, map[string]string{"error": "invalid multipart upload"})
		return
	}
	observability.WriteJSON(w, status, map[string]string{"error": "failed to store uploaded file"})
}

// detectMimeType prefers a meaningful client-provided Content-Type, then the
// file extension, then a content sniff of the leading bytes.
func detectMimeType(filename, declared string, peek []byte) string {
	if declared != "" && declared != "application/octet-stream" {
		return declared
	}
	if ext := filepath.Ext(filename); ext != "" {
		if byExt := mime.TypeByExtension(ext); byExt != "" {
			return byExt
		}
	}
	return http.DetectContentType(peek)
}
