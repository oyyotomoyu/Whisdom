package apis

import (
	"math"
	"net/http"
	"os"
	"strconv"
	"testing"

	"github.com/whisdom/server/logs"
	"github.com/whisdom/server/system"
)

func TestListLogsWithFilters(t *testing.T) {
	t.Parallel()
	app, handler := newTestApp(t)
	s := newSession(t, app, handler, system.RoleAdministrator)
	app.Logs.Log(logs.StatusError, "1.2.3.4", "usr_z", "unique-needle failure")

	rec := doJSON(t, handler, http.MethodGet, "/api/v1/logs?keyword=unique-needle&status=error,warning&sort=status&order=asc&limit=5", s.token, nil)
	expectStatus(t, rec, http.StatusOK, "filtered logs")
	resp := decodeBody[logsResponse](t, rec)
	if len(resp.Logs) != 1 || resp.Logs[0].Content != "unique-needle failure" {
		t.Errorf("logs = %+v", resp.Logs)
	}

	rec = doJSON(t, handler, http.MethodGet, "/api/v1/logs?keyword=no-such-entry-anywhere", s.token, nil)
	expectStatus(t, rec, http.StatusOK, "no matches")
	if resp := decodeBody[logsResponse](t, rec); resp.Logs == nil {
		t.Error("no matches must return [] not null")
	}
}

func TestListLogsToleratesInvalidQueryParams(t *testing.T) {
	t.Parallel()
	app, handler := newTestApp(t)
	s := newSession(t, app, handler, system.RoleAdministrator)
	max := strconv.Itoa(math.MaxInt)
	for _, q := range []string{
		"start=yesterday&end=tomorrow",
		"start=2026-01-01T00:00:00Z&end=2026-12-31T00:00:00Z",
		"limit=abc&page=xyz&page_size=-",
		"limit=-1&page=-5&page_size=0",
		"cursor=-10",
		"page=" + max + "&page_size=" + max,
		"cursor=" + max,
		"limit=99999999999999999999999",
	} {
		rec := doJSON(t, handler, http.MethodGet, "/api/v1/logs?"+q, s.token, nil)
		if rec.Code != http.StatusOK {
			t.Errorf("?%s: status %d, want 200; body=%s", q, rec.Code, rec.Body.String())
		}
	}
}

func TestListLogsReadFailure(t *testing.T) {
	t.Parallel()
	app, handler := newTestApp(t)
	s := newSession(t, app, handler, system.RoleAdministrator)

	dir := t.TempDir()
	broken, err := logs.NewService(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer broken.Close()
	os.RemoveAll(dir)
	app.Logs = broken

	expectStatus(t, doJSON(t, handler, http.MethodGet, "/api/v1/logs", s.token, nil), http.StatusInternalServerError, "unreadable log dir")
}
