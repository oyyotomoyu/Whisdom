package apis

import "net/http"

type healthResponse struct {
	Status         string `json:"status"`
	Database       string `json:"database"`
	Storage        string `json:"storage"`
	Model          string `json:"model"`
	VectorDatabase string `json:"vector_database"`
}

// handleHealth reports basic liveness. The in-memory store and local disk
// storage can't meaningfully fail independently of the process itself yet,
// so they report "ok" whenever the handler runs. Model and RAG dependencies
// are configured by main before the HTTP server starts.
func (a *App) handleHealth(w http.ResponseWriter, r *http.Request) {
	modelStatus := "not_configured"
	if a.Model != nil {
		modelStatus = "ok"
	}
	vectorStatus := "not_configured"
	if a.RAG != nil {
		vectorStatus = "ok"
	}
	writeJSON(w, http.StatusOK, healthResponse{
		Status:         "ok",
		Database:       "ok",
		Storage:        "ok",
		Model:          modelStatus,
		VectorDatabase: vectorStatus,
	})
}
