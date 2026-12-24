package module

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"

	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/gen/goeland/v1/goelandv1connect"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/authadapter"
	documentmodule "github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/document/module"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/lettertemplate"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/apperr"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/gotenberg"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/httpserver"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/observability"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/rights"
)

const (
	// conversionDeadline bounds the answer of a PDF conversion; the server's
	// WriteTimeout (30 s) is too short for a long letter on a busy converter.
	conversionDeadline = 2 * time.Minute
	// conversionTimeout bounds the conversion itself, its wait for a turn
	// included, and leaves the time to answer an error.
	conversionTimeout = conversionDeadline - 10*time.Second
)

// MountHTTP mounts the routes outside the transcoder on mux: the letter of a
// template version (template managers) and the PDF of a DOCX document (its readers).
func (m *Module) MountHTTP(mux *http.ServeMux) {
	log := m.deps.Logger
	mux.Handle("GET /api/letter-templates/{id}/versions/{version_no}/content",
		httpserver.BearerAuth(m.deps.Verifier, log, rights.ScopeTemplates, http.HandlerFunc(m.serveVersion)))
	mux.Handle("GET /api/documents/{id}/pdf",
		httpserver.BearerAuth(m.deps.Verifier, log, rights.ScopeRead, http.HandlerFunc(m.servePDF)))
}

// serveVersion streams the working copy of a version, to edit in Word, or with
// ?source=true the letter as it was uploaded.
func (m *Module) serveVersion(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	no, noErr := strconv.ParseInt(r.PathValue("version_no"), 10, 32)
	query := r.URL.Query()
	source := query.Get("source")
	if err != nil || noErr != nil || !onlyParameter(query, "source") || (source != "" && source != "true") {
		writeError(w, http.StatusBadRequest, "invalid template id, version or query parameter")
		return
	}
	blobID, ref, filename, err := m.service.VersionContent(r.Context(), id, int32(no), source == "true")
	if err != nil {
		writeLetterError(w, m.deps.Logger, err)
		return
	}
	documentmodule.ServeStoredContent(w, r, m.deps.BlobStore, documentmodule.StoredContent{
		Ref: ref, MimeType: lettertemplate.MimeDOCX, Filename: filename, BlobID: blobID,
	}, m.deps.Logger)
}

// servePDF converts the current version of a DOCX document, or ?versionId=.
func (m *Module) servePDF(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	query := r.URL.Query()
	if err != nil || !onlyParameter(query, "versionId") {
		writeError(w, http.StatusBadRequest, "invalid document id or unknown query parameter")
		return
	}
	var versionID *uuid.UUID
	if raw := query.Get("versionId"); raw != "" {
		parsed, err := uuid.Parse(raw)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid versionId")
			return
		}
		versionID = &parsed
	}
	m.allowConversion(w)
	ctx, cancel := context.WithTimeout(r.Context(), conversionTimeout)
	defer cancel()
	user, _ := authadapter.UserFromContext(ctx)
	pdf, err := m.service.PDF(ctx, rights.OperatorID(user), id, versionID)
	if err != nil {
		writeLetterError(w, m.deps.Logger, err)
		return
	}
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Length", strconv.Itoa(len(pdf)))
	if _, err := w.Write(pdf); err != nil {
		m.deps.Logger.Warn("PDF conversion: answer interrupted", "error", err, "document_id", id)
	}
}

// allowConversion gives an answer the time of a PDF conversion.
func (m *Module) allowConversion(w http.ResponseWriter) {
	if err := http.NewResponseController(w).SetWriteDeadline(time.Now().Add(conversionDeadline)); err != nil {
		m.deps.Logger.Warn("PDF conversion: cannot extend the write deadline", "error", err)
	}
}

// withConversionDeadline gives PreviewLetter, which may answer a PDF, the time
// of a conversion.
func (m *Module) withConversionDeadline(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == goelandv1connect.LetterTemplateServicePreviewLetterProcedure {
			m.allowConversion(w)
		}
		next.ServeHTTP(w, r)
	})
}

// onlyParameter reports whether a query holds no parameter but name.
func onlyParameter(query map[string][]string, name string) bool {
	_, has := query[name]
	return len(query) == 0 || has && len(query) == 1
}

// writeError answers an error as JSON.
func writeError(w http.ResponseWriter, status int, message string) {
	observability.WriteJSON(w, status, map[string]string{"error": message})
}

// writeLetterError maps a service error to an HTTP answer.
func writeLetterError(w http.ResponseWriter, log *slog.Logger, err error) {
	switch {
	case errors.Is(err, lettertemplate.ErrNoConverter):
		writeError(w, http.StatusNotImplemented, err.Error())
	case errors.Is(err, apperr.ErrNotFound):
		writeError(w, http.StatusNotFound, "not found")
	case errors.Is(err, apperr.ErrPermissionDenied):
		writeError(w, http.StatusForbidden, "permission denied")
	case errors.Is(err, apperr.ErrInvalidInput):
		writeError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, apperr.ErrInvalidState):
		writeError(w, http.StatusConflict, err.Error())
	case errors.Is(err, gotenberg.ErrConversion):
		log.Error("PDF conversion failed", "error", err)
		writeError(w, http.StatusBadGateway, "the PDF conversion failed")
	default:
		log.Error("letter request failed", "error", err)
		writeError(w, http.StatusInternalServerError, "internal error")
	}
}
