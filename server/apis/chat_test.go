package apis

import (
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/whisdom/server/system"
)

func newConversation(t *testing.T, handler http.Handler, token string) string {
	t.Helper()
	rec := doJSON(t, handler, http.MethodPost, "/api/v1/conversations", token, nil)
	expectStatus(t, rec, http.StatusCreated, "create conversation")
	return decodeBody[conversationSummaryResponse](t, rec).ID
}

func TestSendMessageRejectsInvalidInput(t *testing.T) {
	t.Parallel()
	app, handler := newTestApp(t)
	owner := newSession(t, app, handler, system.RoleUser)
	other := newSession(t, app, handler, system.RoleUser)
	convID := newConversation(t, handler, owner.token)
	path := "/api/v1/conversations/" + convID + "/messages"

	cases := []struct {
		name, token, path, body string
		want                    int
	}{
		{"malformed json", owner.token, path, `{"message":`, http.StatusBadRequest},
		{"unknown field", owner.token, path, `{"message":"hi","role":"system"}`, http.StatusBadRequest},
		{"missing message", owner.token, path, `{}`, http.StatusBadRequest},
		{"wrong type", owner.token, path, `{"message":42}`, http.StatusBadRequest},
		{"unknown conversation", owner.token, "/api/v1/conversations/conv_missing/messages", `{"message":"hi"}`, http.StatusNotFound},
		{"another user's conversation", other.token, path, `{"message":"hi"}`, http.StatusNotFound},
	}
	for _, tc := range cases {
		rec := doRaw(t, handler, http.MethodPost, tc.path, tc.token, "application/json", tc.body)
		if rec.Code != tc.want {
			t.Errorf("%s: status %d, want %d", tc.name, rec.Code, tc.want)
		}
	}
	conv, _ := app.Store.GetConversation(owner.user.ID, convID)
	if len(conv.Messages) != 0 {
		t.Errorf("rejected requests stored %d messages", len(conv.Messages))
	}
}

func TestSendMessageReturnsSourcesFromLibrary(t *testing.T) {
	t.Parallel()
	app, handler := newTestApp(t)
	s := newSession(t, app, handler, system.RoleUser)

	id := system.NewID("mat")
	app.Store.CreateMaterialFromSource(id, "refund-policy", "wiki_url", "u", "U", "/rag/", "wiki_url", "https://wiki.local/refund-policy", "")
	waitMaterialStatus(t, app, id, system.MaterialReady)

	convID := newConversation(t, handler, s.token)
	rec := doJSON(t, handler, http.MethodPost, "/api/v1/conversations/"+convID+"/messages", s.token, sendMessageRequest{Message: "refund-policy"})
	expectStatus(t, rec, http.StatusOK, "send")
	resp := decodeBody[chatResponse](t, rec)
	if len(resp.Sources) == 0 || resp.Sources[0].MaterialID != id || resp.MessageID == "" {
		t.Errorf("chat response = %+v", resp)
	}
}

func TestSendMessageModelFailureReturns502(t *testing.T) {
	t.Parallel()
	app, handler := newTestApp(t)
	app.Model = &scriptedModel{genErr: errors.New("gpu on fire"), title: "t"}
	s := newSession(t, app, handler, system.RoleUser)
	convID := newConversation(t, handler, s.token)

	rec := doJSON(t, handler, http.MethodPost, "/api/v1/conversations/"+convID+"/messages", s.token, sendMessageRequest{Message: "hi"})
	expectStatus(t, rec, http.StatusBadGateway, "model failure")
	if strings.Contains(rec.Body.String(), "gpu on fire") {
		t.Error("internal model error leaked to the client")
	}
}

func TestSendMessageSurvivesRAGAndTitleFailures(t *testing.T) {
	t.Parallel()
	app, handler := newTestApp(t)
	app.Model = &scriptedModel{answer: "fallback answer", sumErr: errors.New("summarizer down")}
	app.RAG = failingRAG{}
	s := newSession(t, app, handler, system.RoleUser)
	convID := newConversation(t, handler, s.token)

	rec := doJSON(t, handler, http.MethodPost, "/api/v1/conversations/"+convID+"/messages", s.token, sendMessageRequest{Message: "first question"})
	expectStatus(t, rec, http.StatusOK, "send with failing RAG and summarizer")
	resp := decodeBody[chatResponse](t, rec)
	if resp.Answer != "fallback answer" || resp.Sources == nil || len(resp.Sources) != 0 {
		t.Errorf("response = %+v; want answer with an empty, non-null sources list", resp)
	}
	conv, _ := app.Store.GetConversation(s.user.ID, convID)
	if conv.Title != "first question" {
		t.Errorf("title = %q, want the naive title kept after summarizer failure", conv.Title)
	}
}

func TestSendMessageUsesSummarizedTitleOnlyForFirstMessage(t *testing.T) {
	t.Parallel()
	app, handler := newTestApp(t)
	model := &scriptedModel{answer: "a", title: "  Refund Question  "}
	app.Model = model
	s := newSession(t, app, handler, system.RoleUser)
	convID := newConversation(t, handler, s.token)
	path := "/api/v1/conversations/" + convID + "/messages"

	doJSON(t, handler, http.MethodPost, path, s.token, sendMessageRequest{Message: "how do refunds work"})
	model.title = "Should Not Replace"
	doJSON(t, handler, http.MethodPost, path, s.token, sendMessageRequest{Message: "and exchanges?"})

	conv, _ := app.Store.GetConversation(s.user.ID, convID)
	if conv.Title != "Refund Question" {
		t.Errorf("title = %q", conv.Title)
	}
	if len(conv.Messages) != 4 {
		t.Errorf("messages = %d, want 4", len(conv.Messages))
	}

	// A blank summary keeps the naive title.
	model.title = "   "
	conv2 := newConversation(t, handler, s.token)
	doJSON(t, handler, http.MethodPost, "/api/v1/conversations/"+conv2+"/messages", s.token, sendMessageRequest{Message: "naive title"})
	c2, _ := app.Store.GetConversation(s.user.ID, conv2)
	if c2.Title != "naive title" {
		t.Errorf("blank summary replaced title with %q", c2.Title)
	}
}
