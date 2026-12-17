package ai

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/whisdom/server/system"
)

// buildMinimalPDF returns a tiny, hand-assembled single-page PDF whose
// content stream draws text, with a correct xref table so real PDF readers
// (not just this app's) can parse it.
func buildMinimalPDF(t *testing.T, text string) []byte {
	t.Helper()
	var buf bytes.Buffer
	var offsets []int

	buf.WriteString("%PDF-1.4\n")
	writeObj := func(n int, body string) {
		offsets = append(offsets, buf.Len())
		fmt.Fprintf(&buf, "%d 0 obj\n%s\nendobj\n", n, body)
	}

	writeObj(1, "<< /Type /Catalog /Pages 2 0 R >>")
	writeObj(2, "<< /Type /Pages /Kids [3 0 R] /Count 1 >>")
	writeObj(3, "<< /Type /Page /Parent 2 0 R /Resources << /Font << /F1 4 0 R >> >> "+
		"/MediaBox [0 0 300 300] /Contents 5 0 R >>")
	writeObj(4, "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>")

	content := fmt.Sprintf("BT /F1 12 Tf 10 100 Td (%s) Tj ET", text)
	writeObj(5, fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(content), content))

	xrefOffset := buf.Len()
	fmt.Fprintf(&buf, "xref\n0 %d\n", len(offsets)+1)
	buf.WriteString("0000000000 65535 f \n")
	for _, off := range offsets {
		fmt.Fprintf(&buf, "%010d 00000 n \n", off)
	}
	fmt.Fprintf(&buf, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF", len(offsets)+1, xrefOffset)

	return buf.Bytes()
}

// buildMinimalDOCX returns a DOCX (a zip archive) containing just enough of
// word/document.xml for text extraction: one paragraph per given string.
func buildMinimalDOCX(t *testing.T, paragraphs ...string) []byte {
	t.Helper()
	var body strings.Builder
	body.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
		`<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>`)
	for _, p := range paragraphs {
		body.WriteString("<w:p><w:r><w:t>" + p + "</w:t></w:r></w:p>")
	}
	body.WriteString("</w:body></w:document>")

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create("word/document.xml")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte(body.String())); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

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

func TestExtractPDFText(t *testing.T) {
	t.Parallel()
	pdfBytes := buildMinimalPDF(t, "Refund policy test")
	m := &system.Material{Filename: "policy.pdf", StoragePath: writeFile(t, "policy.pdf", pdfBytes)}

	got := extractText(m)
	if !strings.Contains(got, "Refund policy test") {
		t.Errorf("extractText(pdf) = %q, want it to contain %q", got, "Refund policy test")
	}
}

func TestExtractPDFTextFallsBackOnCorruptFile(t *testing.T) {
	t.Parallel()
	m := &system.Material{Filename: "broken.pdf", StoragePath: writeFile(t, "broken.pdf", []byte("not a pdf"))}
	if got := extractText(m); got != "broken.pdf" {
		t.Errorf("extractText(corrupt pdf) = %q, want fallback to filename", got)
	}
}

func TestExtractDOCXText(t *testing.T) {
	t.Parallel()
	docxBytes := buildMinimalDOCX(t, "First paragraph.", "Second paragraph.")
	m := &system.Material{Filename: "notes.docx", StoragePath: writeFile(t, "notes.docx", docxBytes)}

	got := extractText(m)
	if !strings.Contains(got, "First paragraph.") || !strings.Contains(got, "Second paragraph.") {
		t.Errorf("extractText(docx) = %q, want both paragraphs", got)
	}
}

func TestExtractDOCXTextFallsBackOnCorruptFile(t *testing.T) {
	t.Parallel()
	m := &system.Material{Filename: "broken.docx", StoragePath: writeFile(t, "broken.docx", []byte("not a zip"))}
	if got := extractText(m); got != "broken.docx" {
		t.Errorf("extractText(corrupt docx) = %q, want fallback to filename", got)
	}
}

func TestProcessIndexesPDFContent(t *testing.T) {
	t.Parallel()
	p := NewMaterialProcessor(NewHashEmbedder())
	pdfBytes := buildMinimalPDF(t, "Hello PDF text")
	m := &system.Material{ID: "mat_pdf", Filename: "doc.pdf", StoragePath: writeFile(t, "doc.pdf", pdfBytes)}

	chunks, err := p.Process(context.Background(), m)
	if err != nil {
		t.Fatalf("Process: %v", err)
	}
	if len(chunks) != 1 || !strings.Contains(chunks[0].Text, "Hello PDF text") {
		t.Errorf("chunks = %+v, want text containing %q", chunks, "Hello PDF text")
	}
}

func TestExtractImageTextOCR(t *testing.T) {
	if _, err := exec.LookPath("tesseract"); err != nil {
		t.Skip("tesseract not installed; skipping OCR test")
	}
	t.Parallel()

	data, err := os.ReadFile(filepath.Join("testdata", "ocr_sample.png"))
	if err != nil {
		t.Fatal(err)
	}
	m := &system.Material{Filename: "sample.png", StoragePath: writeFile(t, "sample.png", data)}

	got := extractText(m)
	if !strings.Contains(got, "Hello OCR Test") {
		t.Errorf("extractText(ocr image) = %q, want it to contain %q", got, "Hello OCR Test")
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
