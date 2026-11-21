package apis

import (
	"net/http"
	"os"

	"github.com/whisdom/server/logs"
	"github.com/whisdom/server/storage"
	"github.com/whisdom/server/system"
)

type configResponse struct {
	TrainingMaterialPath string `json:"training_material_path"`
}

// handleGetConfig implements GET /api/v1/config.
func (a *App) handleGetConfig(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, configResponse{TrainingMaterialPath: a.Store.TrainingMaterialPath()})
}

type updateConfigRequest struct {
	TrainingMaterialPath string `json:"training_material_path"`
}

// handleUpdateConfig implements PATCH /api/v1/config.
func (a *App) handleUpdateConfig(w http.ResponseWriter, r *http.Request) {
	var req updateConfigRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	logger := logs.FromContext(r.Context())
	user, ok := currentUser(r.Context())
	if !ok || user.Role != system.RoleAdministrator {
		writeError(w, http.StatusForbidden, "permission denied")
		return
	}
	if err := storage.ValidateDestinationPath(req.TrainingMaterialPath); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	updated := storage.NormalizeDestinationPath(req.TrainingMaterialPath)
	if err := os.MkdirAll(updated, 0o755); err != nil {
		writeError(w, http.StatusBadRequest, "library path cannot be created")
		return
	}
	previous := a.Store.TrainingMaterialPath()
	a.Config.TrainingMaterialPath = updated
	if err := a.Config.Save(); err != nil {
		a.Config.TrainingMaterialPath = previous
		writeError(w, http.StatusInternalServerError, "failed to save configuration")
		return
	}
	updated, err := a.Store.SetTrainingMaterialPath(updated)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	logger.Log("info", "training material path changed by "+user.ID+": "+previous+" -> "+updated)
	writeJSON(w, http.StatusOK, configResponse{TrainingMaterialPath: updated})
}
