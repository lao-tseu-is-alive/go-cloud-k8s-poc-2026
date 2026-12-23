package gotenberg

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestConvertDOCX(t *testing.T) {
	answer := func(status int, body string) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(status)
			_, _ = io.WriteString(w, body)
		}
	}
	for name, tt := range map[string]struct {
		handler http.HandlerFunc
		want    string
	}{
		"converted": {func(w http.ResponseWriter, r *http.Request) {
			file, header, err := r.FormFile("files")
			if err != nil || r.URL.Path != "/forms/libreoffice/convert" || header.Filename != "document.docx" {
				http.Error(w, "bad request", http.StatusBadRequest)
				return
			}
			content, _ := io.ReadAll(file)
			_, _ = io.WriteString(w, "%PDF-1.7 "+string(content))
		}, "%PDF-1.7 lettre"},
		"refused":    {answer(http.StatusBadRequest, "no"), ""},
		"not a PDF":  {answer(http.StatusOK, "<html>"), ""},
		"redirected": {func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/elsewhere", http.StatusFound) }, ""},
	} {
		srv := httptest.NewServer(tt.handler)
		got, err := New(srv.URL+"/").ConvertDOCX(context.Background(), []byte("lettre"))
		srv.Close()
		if string(got) != tt.want || (tt.want == "") != errors.Is(err, ErrConversion) {
			t.Errorf("%s: %q %v", name, got, err)
		}
	}
}
