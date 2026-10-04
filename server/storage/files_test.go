package storage

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// memFile is an in-memory multipart.File.
type memFile struct {
	*bytes.Reader
}

func (memFile) Close() error { return nil }

func newMemFile(content string) memFile { return memFile{bytes.NewReader([]byte(content))} }

// failingFile is a multipart.File whose reads always fail. It deliberately
// doesn't embed bytes.Reader, whose WriteTo would let io.Copy skip Read.
type failingFile struct{}

var errDiskOnFire = errors.New("disk on fire")

func (failingFile) Read([]byte) (int, error)          { return 0, errDiskOnFire }
func (failingFile) ReadAt([]byte, int64) (int, error) { return 0, errDiskOnFire }
func (failingFile) Seek(int64, int) (int64, error)    { return 0, errDiskOnFire }
func (failingFile) Close() error                      { return nil }

func TestMaterialsDir(t *testing.T) {
	t.Parallel()
	got := MaterialsDir("/data", "mat_1")
	if got != filepath.Join("/data", "materials", "mat_1") {
		t.Errorf("MaterialsDir = %q", got)
	}
}

func TestSaveMaterialFile(t *testing.T) {
	t.Parallel()
	dataDir := t.TempDir()
	dest, err := SaveMaterialFile(dataDir, "mat_abc", "Report 2026.txt", newMemFile("hello"))
	if err != nil {
		t.Fatalf("SaveMaterialFile: %v", err)
	}
	if dest != filepath.Join(dataDir, "materials", "mat_abc", "Report_2026.txt") {
		t.Errorf("dest = %q", dest)
	}
	if b, _ := os.ReadFile(dest); string(b) != "hello" {
		t.Errorf("content = %q", b)
	}

	// Saving again overwrites instead of appending or failing.
	if _, err := SaveMaterialFile(dataDir, "mat_abc", "Report 2026.txt", newMemFile("v2")); err != nil {
		t.Fatalf("second save: %v", err)
	}
	if b, _ := os.ReadFile(dest); string(b) != "v2" {
		t.Errorf("content after overwrite = %q", b)
	}
}

func TestSaveMaterialFileKeepsTraversalFilenameInsideDir(t *testing.T) {
	t.Parallel()
	dataDir := t.TempDir()
	dest, err := SaveMaterialFile(dataDir, "mat_x", "../../../etc/passwd", newMemFile("x"))
	if err != nil {
		t.Fatalf("SaveMaterialFile: %v", err)
	}
	if filepath.Dir(dest) != MaterialsDir(dataDir, "mat_x") {
		t.Errorf("file escaped its material directory: %q", dest)
	}
}

func TestSaveMaterialFileRejectsInvalidInput(t *testing.T) {
	t.Parallel()
	dataDir := t.TempDir()

	for _, id := range []string{"", ".", "..", "../escape", "a/b", `a\b`, "nul\x00id"} {
		if _, err := SaveMaterialFile(dataDir, id, "f.txt", newMemFile("x")); err == nil {
			t.Errorf("material ID %q should be rejected", id)
		}
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(dataDir), "escape")); err == nil {
		t.Error("a file was written outside the data directory")
	}

	assertNoPanic(t, "nil source", func() {
		if _, err := SaveMaterialFile(dataDir, "mat_nil", "f.txt", nil); err == nil {
			t.Error("nil source should be rejected")
		}
	})

	if _, err := SaveMaterialFile(dataDir, "mat_fail", "f.txt", failingFile{}); err == nil {
		t.Error("a failing source read should be reported")
	}
}

func TestSaveMaterialFileReportsDiskErrors(t *testing.T) {
	t.Parallel()
	// dataDir is a regular file, so the material directory can't be created.
	blocker := filepath.Join(t.TempDir(), "not-a-dir")
	if err := os.WriteFile(blocker, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := SaveMaterialFile(blocker, "mat_1", "f.txt", newMemFile("x")); err == nil {
		t.Error("expected an error when the data dir is a file")
	}

	// The destination name is taken by a directory, so the file can't be opened.
	dataDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(MaterialsDir(dataDir, "mat_2"), "f.txt"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := SaveMaterialFile(dataDir, "mat_2", "f.txt", newMemFile("x")); err == nil {
		t.Error("expected an error when the destination is a directory")
	}
}

func TestDeleteMaterialDir(t *testing.T) {
	t.Parallel()
	dataDir := t.TempDir()
	if _, err := SaveMaterialFile(dataDir, "mat_del", "f.txt", newMemFile("x")); err != nil {
		t.Fatal(err)
	}
	if err := DeleteMaterialDir(dataDir, "mat_del"); err != nil {
		t.Fatalf("DeleteMaterialDir: %v", err)
	}
	if _, err := os.Stat(MaterialsDir(dataDir, "mat_del")); !os.IsNotExist(err) {
		t.Error("material directory still exists")
	}
	if err := DeleteMaterialDir(dataDir, "mat_never_existed"); err != nil {
		t.Errorf("deleting a missing directory should succeed: %v", err)
	}
}

func TestDeleteMaterialDirRejectsUnsafeIDs(t *testing.T) {
	t.Parallel()
	dataDir := t.TempDir()
	if _, err := SaveMaterialFile(dataDir, "mat_keep", "f.txt", newMemFile("x")); err != nil {
		t.Fatal(err)
	}
	sentinel := filepath.Join(dataDir, "sentinel")
	if err := os.WriteFile(sentinel, nil, 0o644); err != nil {
		t.Fatal(err)
	}

	for _, id := range []string{"", ".", "..", "../..", "mat_keep/../.."} {
		if err := DeleteMaterialDir(dataDir, id); err == nil {
			t.Errorf("DeleteMaterialDir(%q) should be rejected", id)
		}
	}
	if _, err := os.Stat(MaterialsDir(dataDir, "mat_keep")); err != nil {
		t.Error("an unsafe ID deleted other materials")
	}
	if _, err := os.Stat(sentinel); err != nil {
		t.Error("an unsafe ID deleted files outside the materials directory")
	}
}

func TestSanitizeFilenameEdgeCases(t *testing.T) {
	t.Parallel()
	cases := map[string]string{
		"":             "upload",
		"/":            "_",
		".":            "upload",
		"..":           "upload",
		"日本語.pdf":      "_.pdf",
		"a b\tc.txt":   "a_b_c.txt",
		`C:\dir\x.txt`: "C_dir_x.txt",
		"nul\x00.txt":  "nul_.txt",
		"keep-me_1.MD": "keep-me_1.MD",
	}
	for in, want := range cases {
		if got := SanitizeFilename(in); got != want {
			t.Errorf("SanitizeFilename(%q) = %q, want %q", in, got, want)
		}
		if got := SanitizeFilename(in); strings.ContainsAny(got, `/\`) {
			t.Errorf("SanitizeFilename(%q) = %q still has a separator", in, got)
		}
	}
}

func assertNoPanic(t *testing.T, name string, fn func()) {
	t.Helper()
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("%s panicked: %v", name, r)
		}
	}()
	fn()
}
