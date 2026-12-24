// Package gotenberg converts Word documents to PDF through a Gotenberg server
// (its LibreOffice route), an optional service run beside Goéland (GLD-119).
package gotenberg

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"strings"
	"time"
)

const (
	// requestTimeout bounds one conversion.
	requestTimeout = time.Minute
	// maxPDFBytes bounds the PDF read back.
	maxPDFBytes = 100 << 20
	// maxConcurrent bounds the conversions this process runs at once: LibreOffice
	// is slow and the server converts one after the other anyway.
	maxConcurrent = 2
)

// ErrConversion is returned when the server refused or failed a conversion.
var ErrConversion = errors.New("PDF conversion failed")

// Client calls one Gotenberg server; safe for concurrent use.
type Client struct {
	url   string
	http  *http.Client
	slots chan struct{}
}

// New returns a client of the server at baseURL (its root, e.g.
// http://127.0.0.1:3000). Redirects are refused: a letter goes to that server only.
func New(baseURL string) *Client {
	return &Client{
		url: strings.TrimRight(baseURL, "/") + "/forms/libreoffice/convert",
		http: &http.Client{Timeout: requestTimeout, CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}},
		slots: make(chan struct{}, maxConcurrent),
	}
}

// ConvertDOCX returns the PDF of a DOCX.
func (c *Client) ConvertDOCX(ctx context.Context, docx []byte) ([]byte, error) {
	select {
	case c.slots <- struct{}{}:
		defer func() { <-c.slots }()
	case <-ctx.Done():
		return nil, fmt.Errorf("%w: no turn in time: %w", ErrConversion, ctx.Err())
	}
	body, contentType, err := form(docx)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.url, body)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrConversion, err)
	}
	req.Header.Set("Content-Type", contentType)
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrConversion, err)
	}
	defer func() { _ = resp.Body.Close() }()
	out, err := io.ReadAll(io.LimitReader(resp.Body, maxPDFBytes+1))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrConversion, err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%w: status %d", ErrConversion, resp.StatusCode)
	}
	if len(out) > maxPDFBytes || !bytes.HasPrefix(out, []byte("%PDF-")) {
		return nil, fmt.Errorf("%w: the answer is not a PDF of an acceptable size", ErrConversion)
	}
	return out, nil
}

// form is the multipart request body. The file name is fixed: the title of a
// document stays in Goéland.
func form(docx []byte) (*bytes.Buffer, string, error) {
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	part, err := mw.CreateFormFile("files", "document.docx")
	if err != nil {
		return nil, "", fmt.Errorf("conversion form: %w", err)
	}
	if _, err := part.Write(docx); err != nil {
		return nil, "", fmt.Errorf("conversion form: %w", err)
	}
	if err := mw.Close(); err != nil {
		return nil, "", fmt.Errorf("conversion form: %w", err)
	}
	return &body, mw.FormDataContentType(), nil
}
