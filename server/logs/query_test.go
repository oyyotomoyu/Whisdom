package logs

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

// writeRecords writes records into one daily file of svc's directory, with
// full control over timestamps.
func writeRecords(t *testing.T, svc *Service, day string, lines ...string) {
	t.Helper()
	f, err := os.OpenFile(filepath.Join(svc.dir, day+".log"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	for _, l := range lines {
		if _, err := f.WriteString(l + "\n"); err != nil {
			t.Fatal(err)
		}
	}
}

func recordLine(t *testing.T, ts time.Time, status, content string) string {
	t.Helper()
	b, err := json.Marshal(Record{Timestamp: ts.Format(timestampLayout), Status: status, IP: "1.2.3.4", UserID: "usr_q", Content: content})
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestQuerySkipsMalformedLinesAndForeignFiles(t *testing.T) {
	t.Parallel()
	svc := newTestService(t)
	day := time.Now().Format("2006-01-02")
	writeRecords(t, svc, day,
		recordLine(t, time.Now(), StatusInfo, "good"),
		"",
		"{not json",
		recordLine(t, time.Now(), StatusError, "also good"),
	)
	writeEmptyLogFile(t, svc.dir, "notes.txt")
	if err := os.Mkdir(filepath.Join(svc.dir, "subdir"), 0o755); err != nil {
		t.Fatal(err)
	}

	result, err := svc.Query(QueryOptions{})
	if err != nil {
		t.Fatalf("Query: %v", err)
	}
	if result.Total != 2 {
		t.Errorf("Total = %d, want 2 (malformed lines skipped)", result.Total)
	}
}

func TestQueryEmptyAndMissingDir(t *testing.T) {
	t.Parallel()
	svc := newTestService(t)
	result, err := svc.Query(QueryOptions{})
	if err != nil || result.Total != 0 || len(result.Logs) != 0 || result.NextCursor != "" {
		t.Errorf("empty Query = %+v, %v", result, err)
	}

	dir := t.TempDir()
	gone, err := NewService(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer gone.Close()
	os.RemoveAll(dir)
	if _, err := gone.Query(QueryOptions{}); err == nil {
		t.Error("Query on a deleted directory should return an error")
	}
}

func TestQueryTimeRange(t *testing.T) {
	t.Parallel()
	svc := newTestService(t)
	base := time.Now().Truncate(time.Second)
	writeRecords(t, svc, base.Format("2006-01-02"),
		recordLine(t, base.Add(-2*time.Hour), StatusInfo, "early"),
		recordLine(t, base, StatusInfo, "middle"),
		recordLine(t, base.Add(2*time.Hour), StatusInfo, "late"),
		`{"timestamp":"garbage","status":"info","content":"unparseable"}`,
	)

	start, end := base.Add(-time.Hour), base.Add(time.Hour)
	result, err := svc.Query(QueryOptions{Start: &start, End: &end})
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, r := range result.Logs {
		got[r.Content] = true
	}
	// Records whose timestamp can't be parsed are kept rather than dropped.
	if len(got) != 2 || !got["middle"] || !got["unparseable"] {
		t.Errorf("time filter kept %v, want middle + unparseable", got)
	}

	onlyStart := base.Add(time.Hour)
	result, _ = svc.Query(QueryOptions{Start: &onlyStart, Keyword: "late"})
	if result.Total != 1 {
		t.Errorf("start-only filter Total = %d, want 1", result.Total)
	}
}

func TestFilterRecords(t *testing.T) {
	t.Parallel()
	records := []Record{
		{Status: StatusInfo, Content: "Login OK", UserID: "usr_alice", IP: "10.0.0.1"},
		{Status: StatusError, Content: "model down", UserID: "usr_bob", IP: "10.0.0.2"},
	}
	cases := []struct {
		name string
		opts QueryOptions
		want int
	}{
		{"no filter", QueryOptions{}, 2},
		{"status", QueryOptions{Statuses: []string{StatusError}}, 1},
		{"unknown status", QueryOptions{Statuses: []string{"bogus"}}, 0},
		{"keyword case-insensitive", QueryOptions{Keyword: "LOGIN"}, 1},
		{"keyword matches user", QueryOptions{Keyword: "bob"}, 1},
		{"keyword matches ip", QueryOptions{Keyword: "10.0.0.1"}, 1},
		{"keyword no match", QueryOptions{Keyword: "zzz"}, 0},
	}
	for _, tc := range cases {
		in := append([]Record(nil), records...)
		if got := len(filterRecords(in, tc.opts)); got != tc.want {
			t.Errorf("%s: %d records, want %d", tc.name, got, tc.want)
		}
	}
}

func TestSortRecords(t *testing.T) {
	t.Parallel()
	mk := func() []Record {
		return []Record{
			{Timestamp: "2026-01-02 00:00:00 +00:00", Status: StatusWarning},
			{Timestamp: "2026-01-01 00:00:00 +00:00", Status: StatusError},
			{Timestamp: "2026-01-03 00:00:00 +00:00", Status: StatusInfo},
		}
	}
	r := mk()
	sortRecords(r, QueryOptions{})
	if r[0].Timestamp[:10] != "2026-01-03" {
		t.Errorf("default sort should be newest first, got %s", r[0].Timestamp)
	}
	r = mk()
	sortRecords(r, QueryOptions{Order: "asc"})
	if r[0].Timestamp[:10] != "2026-01-01" {
		t.Errorf("asc sort first = %s", r[0].Timestamp)
	}
	r = mk()
	sortRecords(r, QueryOptions{Sort: "status", Order: "asc"})
	if r[0].Status != StatusError || r[2].Status != StatusWarning {
		t.Errorf("status asc = %s,%s,%s", r[0].Status, r[1].Status, r[2].Status)
	}
	r = mk()
	sortRecords(r, QueryOptions{Sort: "unknown-field", Order: "sideways"})
	if r[0].Timestamp[:10] != "2026-01-03" {
		t.Error("unknown sort/order should fall back to timestamp desc")
	}
}

func TestResolvePagination(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name                  string
		opts                  QueryOptions
		wantOffset, wantLimit int
	}{
		{"defaults", QueryOptions{}, 0, 100},
		{"limit", QueryOptions{Limit: 5}, 0, 5},
		{"negative limit", QueryOptions{Limit: -5}, 0, 100},
		{"limit capped", QueryOptions{Limit: 5000}, 0, 1000},
		{"cursor", QueryOptions{Limit: 10, Cursor: "20"}, 20, 10},
		{"bad cursor", QueryOptions{Cursor: "abc"}, 0, 100},
		{"negative cursor", QueryOptions{Cursor: "-5"}, 0, 100},
		{"page", QueryOptions{Page: 3, PageSize: 10}, 20, 10},
		{"page only", QueryOptions{Page: 2}, 100, 100},
		{"page size only", QueryOptions{PageSize: 7}, 0, 7},
		{"negative page", QueryOptions{Page: -1, PageSize: 10}, 0, 10},
		{"page size capped", QueryOptions{Page: 1, PageSize: 5000}, 0, 1000},
	}
	for _, tc := range cases {
		off, lim := resolvePagination(tc.opts, 50)
		if off != tc.wantOffset || lim != tc.wantLimit {
			t.Errorf("%s: (%d, %d), want (%d, %d)", tc.name, off, lim, tc.wantOffset, tc.wantLimit)
		}
	}
}

func TestQueryPaginationExtremesDoNotPanic(t *testing.T) {
	t.Parallel()
	svc := newTestService(t)
	for i := 0; i < 3; i++ {
		if err := svc.Log(StatusInfo, "", "", "entry "+strconv.Itoa(i)); err != nil {
			t.Fatal(err)
		}
	}
	maxInt := strconv.Itoa(math.MaxInt)
	cases := map[string]QueryOptions{
		"huge page":       {Page: math.MaxInt, PageSize: 100},
		"huge page size":  {Page: 2, PageSize: math.MaxInt},
		"huge both":       {Page: math.MaxInt, PageSize: math.MaxInt},
		"huge cursor":     {Cursor: maxInt},
		"cursor past end": {Cursor: "999"},
		"page past end":   {Page: 10, PageSize: 10},
	}
	for name, opts := range cases {
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("%s: Query panicked: %v", name, r)
				}
			}()
			result, err := svc.Query(opts)
			if err != nil {
				t.Errorf("%s: %v", name, err)
			}
			if len(result.Logs) != 0 || result.Total != 3 || result.NextCursor != "" {
				t.Errorf("%s: got %d logs, total %d, cursor %q; want an empty last page", name, len(result.Logs), result.Total, result.NextCursor)
			}
		}()
	}
}

func TestQueryCursorWalksAllPages(t *testing.T) {
	t.Parallel()
	svc := newTestService(t)
	for i := 0; i < 5; i++ {
		svc.Log(StatusInfo, "", "", "e"+strconv.Itoa(i))
	}
	seen := 0
	cursor := ""
	for pages := 0; pages < 10; pages++ {
		r, err := svc.Query(QueryOptions{Limit: 2, Cursor: cursor})
		if err != nil {
			t.Fatal(err)
		}
		seen += len(r.Logs)
		if r.NextCursor == "" {
			break
		}
		cursor = r.NextCursor
	}
	if seen != 5 {
		t.Errorf("walked %d records, want 5", seen)
	}
}
