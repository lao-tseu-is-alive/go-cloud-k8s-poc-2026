package httpserver

import (
	"net/http"
	"net/http/httptest"
)

// HandlerTransport is an http.RoundTripper serving each request with a
// handler of this process, as a server would after reading it: the requests
// of demo-seed and of the MCP tools never leave the process.
type HandlerTransport struct {
	// Handler serves the requests.
	Handler http.Handler
}

// RoundTrip serves req with the handler and returns the recorded response.
func (t HandlerTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	in := req.Clone(req.Context())
	in.RequestURI = req.URL.RequestURI()
	in.RemoteAddr = "127.0.0.1:0"
	if in.Body == nil {
		in.Body = http.NoBody
	}
	recorder := httptest.NewRecorder()
	t.Handler.ServeHTTP(recorder, in)
	resp := recorder.Result()
	resp.Request = req
	return resp, nil
}
