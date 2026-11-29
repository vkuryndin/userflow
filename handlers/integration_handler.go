package handlers

import "net/http"

// health reports process liveness; MinIO connectivity is checked at startup.
func health(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`{"status":"UP"}`))
}
