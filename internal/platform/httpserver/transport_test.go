package httpserver

import (
	"io"
	"net/http"
	"testing"
)

// TestHandlerTransportServesInProcess checks that a request reaches the
// handler as a server would pass it (request URI, remote address, body) and
// that the recorded answer comes back to the client.
func TestHandlerTransportServesInProcess(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.RequestURI != "/api/cases?q=x" || r.RemoteAddr == "" || r.Body == nil {
			t.Errorf("request as a server sees it: uri %q, remote %q", r.RequestURI, r.RemoteAddr)
		}
		w.WriteHeader(http.StatusTeapot)
		_, _ = io.WriteString(w, "served")
	})
	client := &http.Client{Transport: HandlerTransport{Handler: handler}}
	resp, err := client.Get("http://in-process.invalid/api/cases?q=x")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusTeapot || string(body) != "served" {
		t.Fatalf("answer: %d %q", resp.StatusCode, body)
	}
}
