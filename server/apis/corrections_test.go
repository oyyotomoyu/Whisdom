package apis

import (
	"net/http"
	"strings"
	"testing"

	"github.com/whisdom/server/system"
)

func TestCorrectionLifecycle(t *testing.T) {
	t.Parallel()
	app, handler := newTestApp(t)
	s := newSession(t, app, handler, system.RoleManager)

	rec := doJSON(t, handler, http.MethodPost, "/api/v1/corrections", s.token, createCorrectionRequest{Question: "Q", CorrectedAnswer: "A"})
	expectStatus(t, rec, http.StatusCreated, "create")
	c := decodeBody[correctionResponse](t, rec)
	if c.Usage != "all" || c.Status != "pending" || c.CreatedBy != s.user.ID {
		t.Errorf("created = %+v; usage should default to all", c)
	}

	rec = doJSON(t, handler, http.MethodPost, "/api/v1/messages/msg_x/corrections", s.token, createCorrectionRequest{Question: "Q2", CorrectedAnswer: "A2", Usage: "rag"})
	expectStatus(t, rec, http.StatusCreated, "create via message route")

	list := decodeBody[[]correctionResponse](t, doJSON(t, handler, http.MethodGet, "/api/v1/corrections", s.token, nil))
	if len(list) != 2 {
		t.Errorf("list has %d corrections, want 2", len(list))
	}
	expectStatus(t, doJSON(t, handler, http.MethodGet, "/api/v1/corrections/"+c.ID, s.token, nil), http.StatusOK, "get")

	rec = doRaw(t, handler, http.MethodPatch, "/api/v1/corrections/"+c.ID, s.token, "application/json", `{"status":"approved","usage":"training","note":"ok","correctedAnswer":"A+"}`)
	expectStatus(t, rec, http.StatusOK, "update")
	if u := decodeBody[correctionResponse](t, rec); u.Status != "approved" || u.Usage != "training" || u.Note != "ok" || u.CorrectedAnswer != "A+" {
		t.Errorf("updated = %+v", u)
	}

	expectStatus(t, doJSON(t, handler, http.MethodDelete, "/api/v1/corrections/"+c.ID, s.token, nil), http.StatusOK, "delete")
	expectStatus(t, doJSON(t, handler, http.MethodGet, "/api/v1/corrections/"+c.ID, s.token, nil), http.StatusNotFound, "get after delete")
	expectStatus(t, doJSON(t, handler, http.MethodDelete, "/api/v1/corrections/"+c.ID, s.token, nil), http.StatusNotFound, "delete twice")
}

func TestCreateCorrectionRejectsInvalidInput(t *testing.T) {
	t.Parallel()
	app, handler := newTestApp(t)
	s := newSession(t, app, handler, system.RoleTrainer)
	for name, body := range map[string]string{
		"malformed json":   `{"question":`,
		"unknown field":    `{"question":"q","correctedAnswer":"a","status":"approved"}`,
		"missing question": `{"correctedAnswer":"a"}`,
		"missing answer":   `{"question":"q"}`,
		"invalid usage":    `{"question":"q","correctedAnswer":"a","usage":"everything"}`,
		"wrong type":       `{"question":1,"correctedAnswer":"a"}`,
	} {
		if rec := doRaw(t, handler, http.MethodPost, "/api/v1/corrections", s.token, "application/json", body); rec.Code != http.StatusBadRequest {
			t.Errorf("%s: status %d, want 400", name, rec.Code)
		}
	}
	if n := len(app.Store.ListCorrections()); n != 0 {
		t.Errorf("rejected requests created %d corrections", n)
	}
}

func TestUpdateCorrectionRejectsInvalidInput(t *testing.T) {
	t.Parallel()
	app, handler := newTestApp(t)
	s := newSession(t, app, handler, system.RoleManager)
	c := app.Store.CreateCorrection("q", "", "a", "", "", system.CorrectionUsageRAG, s.user.ID)
	path := "/api/v1/corrections/" + c.ID

	for name, body := range map[string]string{
		"malformed json": `{"status":`,
		"unknown field":  `{"question":"changed"}`,
		"invalid usage":  `{"usage":"nope"}`,
		"invalid status": `{"status":"deleted"}`,
	} {
		if rec := doRaw(t, handler, http.MethodPatch, path, s.token, "application/json", body); rec.Code != http.StatusBadRequest {
			t.Errorf("%s: status %d, want 400", name, rec.Code)
		}
	}
	if rec := doRaw(t, handler, http.MethodPatch, "/api/v1/corrections/cor_missing", s.token, "application/json", `{"status":"approved"}`); rec.Code != http.StatusNotFound {
		t.Errorf("missing correction: status %d, want 404", rec.Code)
	}
	got, _ := app.Store.GetCorrection(c.ID)
	if got.Status != system.CorrectionPending || got.Usage != system.CorrectionUsageRAG {
		t.Errorf("rejected updates changed the correction: %+v", got)
	}
}

func TestToCorrectionResponse(t *testing.T) {
	t.Parallel()
	r := toCorrectionResponse(&system.Correction{ID: "cor_1", Usage: system.CorrectionUsageAll, Status: system.CorrectionApproved, CreatedByID: "usr_1"})
	if r.ID != "cor_1" || r.Usage != "all" || r.Status != "approved" || r.CreatedBy != "usr_1" {
		t.Errorf("response = %+v", r)
	}
	if !strings.HasPrefix(r.ID, "cor_") {
		t.Error("id not mapped")
	}
}
