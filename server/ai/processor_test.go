package ai

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/whisdom/server/system"
)

func writeFile(t *testing.T, name string, data []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestProcessTextFile(t *testing.T) {
	t.Parallel()
	p := NewMaterialProcessor(NewHashEmbedder())
	m := &system.Material{ID: "mat_1", Filename: "policy.md", StoragePath: writeFile(t, "policy.md", []byte("Refunds take 5 days."))}
	chunks, err := p.Process(context.Background(), m)
	if err != nil {
		t.Fatalf("Process: %v", err)
	}
	if len(chunks) != 1 || chunks[0].Text != "Refunds take 5 days." || len(chunks[0].Embedding) != hashEmbeddingDims {
		t.Errorf("chunks = %+v", chunks)
	}
}

func TestProcessFallsBackToName(t *testing.T) {
	t.Parallel()
	p := NewMaterialProcessor(NewHashEmbedder())
	cases := map[string]*system.Material{
		"binary file":  {ID: "m", Filename: "photo.png", StoragePath: writeFile(t, "photo.png", []byte{0x89, 'P', 'N', 'G', 0, 1})},
		"missing file": {ID: "m", Filename: "gone.txt", StoragePath: filepath.Join(t.TempDir(), "gone.txt")},
		"no file":      {ID: "m", Filename: "", SourceLocation: "https://wiki.local/page"},
		"empty file":   {ID: "m", Filename: "empty.txt", StoragePath: writeFile(t, "empty.txt", nil)},
	}
	want := map[string]string{"binary file": "photo.png", "missing file": "gone.txt", "no file": "https://wiki.local/page", "empty file": "empty.txt"}
	for name, m := range cases {
		chunks, err := p.Process(context.Background(), m)
		if err != nil || len(chunks) != 1 || chunks[0].Text != want[name] {
			t.Errorf("%s: chunks = %+v, err = %v; want one chunk %q", name, chunks, err, want[name])
		}
	}
}

func TestProcessWhitespaceOnlyFileUsesFallback(t *testing.T) {
	t.Parallel()
	p := NewMaterialProcessor(NewHashEmbedder())
	m := &system.Material{ID: "m", Filename: "blank.txt", StoragePath: writeFile(t, "blank.txt", []byte("  \n\t "))}
	chunks, err := p.Process(context.Background(), m)
	if err != nil || len(chunks) != 1 || chunks[0].Text != "blank.txt" {
		t.Errorf("chunks = %+v, %v", chunks, err)
	}
}

func TestProcessEmbedderFailures(t *testing.T) {
	t.Parallel()
	m := &system.Material{ID: "mat_x", Filename: "a.txt"}
	if _, err := NewMaterialProcessor(&fakeEmbedder{err: errors.New("down")}).Process(context.Background(), m); err == nil || !strings.Contains(err.Error(), "mat_x") {
		t.Errorf("embedder error = %v", err)
	}
	if _, err := NewMaterialProcessor(&fakeEmbedder{vectors: [][]float64{}}).Process(context.Background(), m); err == nil {
		t.Error("vector count mismatch should fail")
	}
}

func TestProcessRejectsNilInputs(t *testing.T) {
	t.Parallel()
	assertNoPanic(t, "Process(nil material)", func() {
		if _, err := NewMaterialProcessor(NewHashEmbedder()).Process(context.Background(), nil); err == nil {
			t.Error("nil material should be an error")
		}
	})
	assertNoPanic(t, "Process with nil embedder", func() {
		if _, err := NewMaterialProcessor(nil).Process(context.Background(), &system.Material{ID: "m", Filename: "f"}); err == nil {
			t.Error("nil embedder should be an error")
		}
	})
}

func TestLooksLikeText(t *testing.T) {
	t.Parallel()
	big := []byte(strings.Repeat("a", 9000))
	big[8500] = 0 // NUL beyond the sniffed prefix is ignored.
	cases := map[string]struct {
		data []byte
		want bool
	}{
		"empty":          {nil, false},
		"ascii":          {[]byte("hello"), true},
		"utf8":           {[]byte("日本語テキスト"), true},
		"invalid utf8":   {[]byte{0xff, 0xfe, 'a'}, false},
		"nul byte":       {[]byte("ab\x00cd"), false},
		"nul after 8000": {big, true},
	}
	for name, tc := range cases {
		if got := looksLikeText(tc.data); got != tc.want {
			t.Errorf("%s: looksLikeText = %v, want %v", name, got, tc.want)
		}
	}
}

func TestChunkText(t *testing.T) {
	t.Parallel()
	if got := chunkText("   "); got != nil {
		t.Errorf("blank text = %v, want nil", got)
	}
	if got := chunkText(" short "); len(got) != 1 || got[0] != "short" {
		t.Errorf("short text = %v", got)
	}
	exact := strings.Repeat("x", chunkRuneSize)
	if got := chunkText(exact); len(got) != 1 {
		t.Errorf("exactly %d runes gave %d chunks", chunkRuneSize, len(got))
	}

	long := strings.Repeat("語", 2000)
	chunks := chunkText(long)
	step := chunkRuneSize - chunkRuneOverlap
	if want := (2000-chunkRuneSize+step-1)/step + 1; len(chunks) != want {
		t.Errorf("got %d chunks, want %d", len(chunks), want)
	}
	for i, c := range chunks {
		if !utf8.ValidString(c) {
			t.Errorf("chunk %d split a multi-byte character", i)
		}
		if n := utf8.RuneCountInString(c); n > chunkRuneSize {
			t.Errorf("chunk %d has %d runes", i, n)
		}
	}
	// Consecutive chunks overlap by chunkRuneOverlap runes.
	a, b := []rune(chunks[0]), []rune(chunks[1])
	if string(a[len(a)-chunkRuneOverlap:]) != string(b[:chunkRuneOverlap]) {
		t.Error("chunks don't overlap as configured")
	}
}

func TestExtractAndFallbackText(t *testing.T) {
	t.Parallel()
	m := &system.Material{Filename: "f.txt", StoragePath: writeFile(t, "f.txt", []byte("body"))}
	if got := extractText(m); got != "body" {
		t.Errorf("extractText = %q", got)
	}
	if got := fallbackText(&system.Material{Filename: "", SourceLocation: ""}); got != "" {
		t.Errorf("fallbackText of empty material = %q", got)
	}
}
