package logs

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestNewServiceCreatesNestedDir(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(t.TempDir(), "a", "b", "logs")
	svc, err := NewService(dir)
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	defer svc.Close()
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		t.Errorf("log dir not created: %v", err)
	}
}

func TestNewServiceRejectsFileAsDir(t *testing.T) {
	t.Parallel()
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := NewService(file); err == nil {
		t.Error("NewService on a regular file should fail")
	}
	if _, err := NewService(filepath.Join(file, "child")); err == nil {
		t.Error("NewService below a regular file should fail")
	}
}

func TestLogKeepsSpecialCharactersOnOneLine(t *testing.T) {
	t.Parallel()
	svc := newTestService(t)
	content := "line1\nline2 \"quoted\" \x00 日本語"
	if err := svc.Log(StatusInfo, "", "", content); err != nil {
		t.Fatalf("Log: %v", err)
	}
	result, err := svc.Query(QueryOptions{})
	if err != nil || len(result.Logs) != 1 {
		t.Fatalf("Query = %+v, %v", result, err)
	}
	if result.Logs[0].Content != content {
		t.Errorf("content round-trip = %q", result.Logs[0].Content)
	}
}

func TestLogConcurrentWritesAreWholeLines(t *testing.T) {
	t.Parallel()
	svc := newTestService(t)
	const writers, perWriter = 20, 25
	var wg sync.WaitGroup
	for w := 0; w < writers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < perWriter; i++ {
				_ = svc.Log(StatusInfo, "10.0.0.1", "usr", strings.Repeat("x", 200))
			}
		}()
	}
	wg.Wait()

	f, err := os.Open(filepath.Join(svc.dir, time.Now().Format("2006-01-02")+".log"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	lines := 0
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		var r Record
		if err := json.Unmarshal(sc.Bytes(), &r); err != nil {
			t.Fatalf("line %d is not valid JSON: %v", lines+1, err)
		}
		lines++
	}
	if lines != writers*perWriter {
		t.Errorf("got %d lines, want %d", lines, writers*perWriter)
	}
}

func TestLogReportsUnwritableDir(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	svc, err := NewService(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer svc.Close()
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	// No file is open yet, so Log must create one in a directory that's gone.
	if err := svc.Log(StatusInfo, "", "", "x"); err == nil {
		t.Error("Log into a deleted directory should return an error")
	}
}

func TestLogReopensAfterClose(t *testing.T) {
	t.Parallel()
	svc := newTestService(t)
	if err := svc.Log(StatusInfo, "", "", "before"); err != nil {
		t.Fatal(err)
	}
	if err := svc.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if err := svc.Close(); err != nil {
		t.Errorf("second Close: %v", err)
	}
	if err := svc.Log(StatusInfo, "", "", "after"); err != nil {
		t.Fatalf("Log after Close: %v", err)
	}
	result, _ := svc.Query(QueryOptions{})
	if result.Total != 2 {
		t.Errorf("Total = %d, want 2", result.Total)
	}
}

func TestFileForDateLockedRotatesDaily(t *testing.T) {
	t.Parallel()
	svc := newTestService(t)
	today := time.Now()
	yesterday := today.AddDate(0, 0, -1)

	svc.mu.Lock()
	defer svc.mu.Unlock()
	f1, err := svc.fileForDateLocked(yesterday)
	if err != nil {
		t.Fatal(err)
	}
	same, _ := svc.fileForDateLocked(yesterday)
	if same != f1 {
		t.Error("same day should reuse the open file")
	}
	f2, err := svc.fileForDateLocked(today)
	if err != nil {
		t.Fatal(err)
	}
	if f2 == f1 || svc.dateKey != today.Format("2006-01-02") {
		t.Error("a new day should rotate to a new file")
	}
	for _, d := range []time.Time{yesterday, today} {
		if _, err := os.Stat(filepath.Join(svc.dir, d.Format("2006-01-02")+".log")); err != nil {
			t.Errorf("missing file for %s", d.Format("2006-01-02"))
		}
	}
}

func TestCleanupIgnoresInvalidNames(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	// Matches the filename pattern but isn't a real date.
	writeEmptyLogFile(t, dir, "2020-13-45.log")
	if err := os.Mkdir(filepath.Join(dir, "2000-01-01.log"), 0o755); err != nil {
		t.Fatal(err)
	}
	svc, err := NewService(dir)
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	defer svc.Close()
	for _, name := range []string{"2020-13-45.log", "2000-01-01.log"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Errorf("cleanup removed %s", name)
		}
	}
}

func TestCleanupReportsMissingDir(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	svc, err := NewService(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer svc.Close()
	os.RemoveAll(dir)
	if err := svc.Cleanup(); err == nil {
		t.Error("Cleanup on a deleted directory should return an error")
	}
}

func TestStartRetentionLoopStops(t *testing.T) {
	t.Parallel()
	svc := newTestService(t)
	stop := make(chan struct{})
	svc.StartRetentionLoop(stop)
	close(stop)
	// Closing again would panic, so the loop must own nothing but the read side;
	// a second loop on a fresh channel must also start cleanly.
	stop2 := make(chan struct{})
	svc.StartRetentionLoop(stop2)
	close(stop2)
}
