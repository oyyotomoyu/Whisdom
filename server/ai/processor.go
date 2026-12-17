package ai

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ledongthuc/pdf"
	"github.com/whisdom/server/system"
)

// ocrTimeout bounds how long a single image's OCR pass may run, so a
// corrupt or adversarial image can't hang material processing forever.
const ocrTimeout = 30 * time.Second

// chunkRuneSize and chunkRuneOverlap bound each chunk handed to the
// embedder. Sized in runes (not bytes) so multi-byte text isn't split
// mid-character.
const (
	chunkRuneSize    = 800
	chunkRuneOverlap = 100
)

// ChunkEmbedProcessor implements system.MaterialProcessor: it extracts text
// from a material's stored file, splits it into overlapping chunks, and
// embeds each chunk.
//
// Extraction understands PDF and DOCX (see extractText) plus plain-text-shaped
// files (source code, markdown, csv, json, yaml, logs, ...). Other binary
// formats and remote sources with no local file (wiki/git/url) fall back to a
// single chunk built from the material's name, which keeps them searchable
// by title even though their body isn't indexed.
type ChunkEmbedProcessor struct {
	Embedder Embedder
}

// NewMaterialProcessor returns a system.MaterialProcessor that extracts,
// chunks, and embeds a material's content using embedder.
func NewMaterialProcessor(embedder Embedder) *ChunkEmbedProcessor {
	return &ChunkEmbedProcessor{Embedder: embedder}
}

// Process implements system.MaterialProcessor.
func (p *ChunkEmbedProcessor) Process(ctx context.Context, m *system.Material) ([]system.ProcessedChunk, error) {
	if m == nil {
		return nil, errors.New("material is required")
	}
	if p.Embedder == nil {
		return nil, errors.New("no embedder configured")
	}
	text := extractText(m)
	pieces := chunkText(text)
	if len(pieces) == 0 {
		pieces = []string{fallbackText(m)}
	}

	embeddings, err := p.Embedder.Embed(ctx, pieces)
	if err != nil {
		return nil, fmt.Errorf("embed material %s: %w", m.ID, err)
	}
	if len(embeddings) != len(pieces) {
		return nil, fmt.Errorf("embedder returned %d vectors for %d chunks", len(embeddings), len(pieces))
	}

	out := make([]system.ProcessedChunk, len(pieces))
	for i, text := range pieces {
		out[i] = system.ProcessedChunk{Text: text, Embedding: embeddings[i]}
	}
	return out, nil
}

// extractText reads and returns a material's text content, falling back to
// its name when there's no local file or its content can't be extracted.
func extractText(m *system.Material) string {
	if m.StoragePath == "" {
		return fallbackText(m)
	}

	switch strings.ToLower(filepath.Ext(m.Filename)) {
	case ".pdf":
		if text, err := extractPDFText(m.StoragePath); err == nil && strings.TrimSpace(text) != "" {
			return text
		}
		return fallbackText(m)
	case ".docx":
		if text, err := extractDOCXText(m.StoragePath); err == nil && strings.TrimSpace(text) != "" {
			return text
		}
		return fallbackText(m)
	case ".png", ".jpg", ".jpeg", ".bmp", ".tif", ".tiff", ".gif", ".webp":
		if text, err := extractImageText(m.StoragePath); err == nil && strings.TrimSpace(text) != "" {
			return text
		}
		return fallbackText(m)
	}

	data, err := os.ReadFile(m.StoragePath)
	if err != nil || !looksLikeText(data) {
		return fallbackText(m)
	}
	return string(data)
}

// extractPDFText reads every page's plain text out of a PDF file.
func extractPDFText(path string) (string, error) {
	f, r, err := pdf.Open(path)
	if err != nil {
		return "", fmt.Errorf("open pdf: %w", err)
	}
	defer f.Close()

	reader, err := r.GetPlainText()
	if err != nil {
		return "", fmt.Errorf("read pdf text: %w", err)
	}
	var buf bytes.Buffer
	if _, err := buf.ReadFrom(reader); err != nil {
		return "", fmt.Errorf("read pdf text: %w", err)
	}
	return buf.String(), nil
}

// extractImageText OCRs an image file via the tesseract CLI, if it's
// installed and on PATH. There is no pure-Go OCR engine, and bundling the
// native Tesseract library would mean a cgo build, so this shells out
// instead; a missing binary is treated like any other extraction failure
// (extractText falls back to the material's filename).
func extractImageText(path string) (string, error) {
	bin, err := exec.LookPath("tesseract")
	if err != nil {
		return "", fmt.Errorf("tesseract not available: %w", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), ocrTimeout)
	defer cancel()

	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, bin, path, "stdout")
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("tesseract: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	return stdout.String(), nil
}

// extractDOCXText reads the paragraph text out of a DOCX file's
// word/document.xml part. DOCX is a zip archive of XML parts; this only
// needs the body text, not styling, so it walks the raw XML token stream
// rather than pulling in a full OOXML library.
func extractDOCXText(path string) (string, error) {
	zr, err := zip.OpenReader(path)
	if err != nil {
		return "", fmt.Errorf("open docx: %w", err)
	}
	defer zr.Close()

	var docPart *zip.File
	for _, f := range zr.File {
		if f.Name == "word/document.xml" {
			docPart = f
			break
		}
	}
	if docPart == nil {
		return "", errors.New("docx has no word/document.xml")
	}

	rc, err := docPart.Open()
	if err != nil {
		return "", fmt.Errorf("open document.xml: %w", err)
	}
	defer rc.Close()

	var text strings.Builder
	inRunText := false
	dec := xml.NewDecoder(rc)
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", fmt.Errorf("parse document.xml: %w", err)
		}
		switch el := tok.(type) {
		case xml.StartElement:
			if el.Name.Local == "t" {
				inRunText = true
			}
		case xml.EndElement:
			switch el.Name.Local {
			case "t":
				inRunText = false
			case "p":
				text.WriteByte('\n')
			}
		case xml.CharData:
			if inRunText {
				text.Write(el)
			}
		}
	}
	return text.String(), nil
}

func fallbackText(m *system.Material) string {
	if m.Filename != "" {
		return m.Filename
	}
	return m.SourceLocation
}

func looksLikeText(data []byte) bool {
	if len(data) == 0 {
		return false
	}
	const sniffLen = 8000
	sample := data
	if len(sample) > sniffLen {
		sample = sample[:sniffLen]
	}
	if !utf8.Valid(sample) {
		return false
	}
	for _, b := range sample {
		if b == 0 {
			return false
		}
	}
	return true
}

// chunkText splits text into overlapping, rune-bounded chunks.
func chunkText(text string) []string {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil
	}
	runes := []rune(text)
	if len(runes) <= chunkRuneSize {
		return []string{string(runes)}
	}

	step := chunkRuneSize - chunkRuneOverlap
	var chunks []string
	for start := 0; start < len(runes); start += step {
		end := min(start+chunkRuneSize, len(runes))
		chunks = append(chunks, strings.TrimSpace(string(runes[start:end])))
		if end == len(runes) {
			break
		}
	}
	return chunks
}
