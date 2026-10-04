package ai

import (
	"context"
	"strings"
	"testing"
)

func TestStubModelGenerate(t *testing.T) {
	t.Parallel()
	m := NewStubModel()

	resp, err := m.Generate(context.Background(), GenerateRequest{Message: "anything"})
	if err != nil || resp.Answer != libraryOnlyRefusal {
		t.Errorf("no context = %q, %v; want the library-only refusal", resp.Answer, err)
	}

	resp, err = m.Generate(context.Background(), GenerateRequest{
		Message: "q",
		Context: []ContextChunk{{Name: "policy.md"}, {Name: "faq.txt"}},
	})
	if err != nil || !strings.Contains(resp.Answer, "- policy.md") || !strings.Contains(resp.Answer, "- faq.txt") {
		t.Errorf("with context = %q, %v", resp.Answer, err)
	}

	if _, err := m.Generate(canceledContext(), GenerateRequest{}); err == nil {
		t.Error("canceled context should fail")
	}
}

func TestStubModelSummarize(t *testing.T) {
	t.Parallel()
	m := NewStubModel()
	got, err := m.Summarize(context.Background(), "  How do refunds work? Tell me.  ")
	if err != nil || got != "How do refunds work" {
		t.Errorf("Summarize = %q, %v", got, err)
	}
	if _, err := m.Summarize(canceledContext(), "x"); err == nil {
		t.Error("canceled context should fail")
	}
}

func TestTruncateSummary(t *testing.T) {
	t.Parallel()
	cases := []struct {
		in   string
		max  int
		want string
	}{
		{"", 60, ""},
		{"   ", 60, ""},
		{"Short title", 60, "Short title"},
		{"First sentence. Second.", 60, "First sentence"},
		{"Line one\nline two", 60, "Line one"},
		{"?leading punctuation", 60, "?leading punctuation"},
		{strings.Repeat("a", 70), 60, strings.Repeat("a", 60) + "…"},
		{strings.Repeat("語", 70), 60, strings.Repeat("語", 60) + "…"},
		{strings.Repeat("b", 70) + ". end", 60, strings.Repeat("b", 60) + "…"},
	}
	for _, tc := range cases {
		if got := truncateSummary(tc.in, tc.max); got != tc.want {
			t.Errorf("truncateSummary(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
