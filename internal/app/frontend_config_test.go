package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestFrontendConfigNotificationEmail(t *testing.T) {
	for _, host := range []string{"", "127.0.0.1"} {
		cfg := serverConfig{Auth: authSettings{Mode: "dev"}}
		cfg.Notify.SMTP.Host = host
		rec := httptest.NewRecorder()
		frontendConfigHandler(cfg)(rec, httptest.NewRequest(http.MethodGet, "/config", nil))
		var body map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if got, want := body["notificationEmail"], host != ""; got != want {
			t.Errorf("smtp host %q: notificationEmail = %v, want %v", host, got, want)
		}
	}
}
