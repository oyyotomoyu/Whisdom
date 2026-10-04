package apis

import (
	"net/http"
	"testing"
	"time"

	"github.com/whisdom/server/system"
)

func TestTrainingJobHandlers(t *testing.T) {
	t.Parallel()
	app, handler := newTestApp(t)
	app.Store.SetTrainingRunner(instantRunner{})
	s := newSession(t, app, handler, system.RoleAdministrator)

	c := app.Store.CreateCorrection("q", "", "a", "", "", system.CorrectionUsageTraining, s.user.ID)
	approved := system.CorrectionApproved
	app.Store.UpdateCorrection(c.ID, system.CorrectionPatch{Status: &approved})

	rec := doJSON(t, handler, http.MethodPost, "/api/v1/training/jobs", s.token, createTrainingJobRequest{CorrectionIDs: []string{c.ID}})
	expectStatus(t, rec, http.StatusCreated, "create job")
	job := decodeBody[trainingJobResponse](t, rec)
	if job.ID == "" || len(job.CorrectionIDs) != 1 {
		t.Errorf("job = %+v", job)
	}

	waitFor(t, "job to finish", func() bool {
		j, err := app.Store.GetTrainingJob(job.ID)
		return err == nil && j.Status == system.TrainingJobSucceeded
	})
	rec = doJSON(t, handler, http.MethodGet, "/api/v1/training/jobs/"+job.ID, s.token, nil)
	expectStatus(t, rec, http.StatusOK, "get job")
	if got := decodeBody[trainingJobResponse](t, rec); got.Status != "succeeded" || got.StartedAt == nil || got.CompletedAt == nil {
		t.Errorf("finished job = %+v", got)
	}
	if list := decodeBody[[]trainingJobResponse](t, doJSON(t, handler, http.MethodGet, "/api/v1/training/jobs", s.token, nil)); len(list) != 1 {
		t.Errorf("listed %d jobs, want 1", len(list))
	}
}

func TestCreateTrainingJobRejectsInvalidInput(t *testing.T) {
	t.Parallel()
	app, handler := newTestApp(t)
	app.Store.SetTrainingRunner(instantRunner{})
	s := newSession(t, app, handler, system.RoleAdministrator)
	pending := app.Store.CreateCorrection("q", "", "a", "", "", system.CorrectionUsageTraining, s.user.ID)

	cases := []struct {
		name, body string
		want       int
	}{
		{"malformed json", `{"materialIds":`, 400},
		{"unknown field", `{"materialIds":[],"force":true}`, 400},
		{"nothing selected", `{}`, 400},
		{"empty lists", `{"materialIds":[],"correctionIds":[]}`, 400},
		{"wrong type", `{"materialIds":"mat_1"}`, 400},
		{"unknown material", `{"materialIds":["mat_missing"]}`, 404},
		{"unknown correction", `{"correctionIds":["cor_missing"]}`, 404},
		{"unapproved correction", `{"correctionIds":["` + pending.ID + `"]}`, 400},
	}
	for _, tc := range cases {
		if rec := doRaw(t, handler, http.MethodPost, "/api/v1/training/jobs", s.token, "application/json", tc.body); rec.Code != tc.want {
			t.Errorf("%s: status %d, want %d", tc.name, rec.Code, tc.want)
		}
	}
	expectStatus(t, doJSON(t, handler, http.MethodGet, "/api/v1/training/jobs/job_missing", s.token, nil), http.StatusNotFound, "get missing job")
	if n := len(app.Store.ListTrainingJobs()); n != 0 {
		t.Errorf("rejected requests created %d jobs", n)
	}
}

func TestToTrainingJobResponseOmitsZeroTimes(t *testing.T) {
	t.Parallel()
	r := toTrainingJobResponse(&system.TrainingJob{ID: "job_1", Status: system.TrainingJobPending})
	if r.StartedAt != nil || r.CompletedAt != nil {
		t.Errorf("zero times should be omitted: %+v", r)
	}
	now := time.Now()
	r = toTrainingJobResponse(&system.TrainingJob{ID: "job_2", StartedAt: now, CompletedAt: now, Error: "boom"})
	if r.StartedAt == nil || r.CompletedAt == nil || r.Error != "boom" {
		t.Errorf("set times should be present: %+v", r)
	}
}
