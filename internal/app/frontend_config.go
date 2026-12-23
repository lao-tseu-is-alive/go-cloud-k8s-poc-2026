package app

import (
	"net/http"

	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/observability"
)

// frontendConfigHandler tells the SPA how to authenticate: "dev" mode expects a
// manually entered static token, "jwt" mode mints tokens from authBaseUrl,
// "demo" mode lists the demo users to sign in as (GLD-085). It also says
// whether an elimination destroys records or is only simulated, which base
// map the object pages show (GLD-080) and whether notifications are also
// mailed (by serve's SMTP relay, GLD-102, or by `goeland-server notify`, GLD-112),
// and whether a Word document can be read as PDF (GLD-119).
func frontendConfigHandler(config serverConfig) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		body := map[string]any{
			"authMode":          config.Auth.Mode,
			"authBaseUrl":       config.Auth.ServerURL,
			"disposalEnabled":   config.DisposalEnabled,
			"mapSource":         config.Frontend.MapSource,
			"notificationEmail": config.Notify.mailed(),
			"pdfConversion":     config.GotenbergURL != "",
		}
		if config.Demo.dataset != nil {
			body["demo"] = config.Demo.dataset.Frontend()
		}
		observability.WriteJSON(w, http.StatusOK, body)
	}
}
