package module

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/gen/goeland/v1/goelandv1connect"
)

// TestConversionDeadline checks that a preview may outlast the write timeout of
// the server, which still bounds the other procedures.
func TestConversionDeadline(t *testing.T) {
	const writeTimeout = 100 * time.Millisecond
	m := &Module{deps: Deps{Logger: slog.New(slog.DiscardHandler)}}
	srv := httptest.NewUnstartedServer(m.withConversionDeadline(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(3 * writeTimeout)
		_, _ = io.WriteString(w, "done")
	})))
	srv.Config.WriteTimeout = writeTimeout
	srv.Start()
	defer srv.Close()
	for procedure, want := range map[string]string{
		goelandv1connect.LetterTemplateServicePreviewLetterProcedure: "done",
		goelandv1connect.LetterTemplateServiceOutlineLetterProcedure: "",
	} {
		got := ""
		if resp, err := http.Post(srv.URL+procedure, "application/json", http.NoBody); err == nil {
			body, _ := io.ReadAll(resp.Body)
			_ = resp.Body.Close()
			got = string(body)
		}
		if got != want {
			t.Errorf("%s: %q, want %q", procedure, got, want)
		}
	}
}
