package apis

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/whisdom/server/system"
)

func stringsReader(s string) *strings.Reader { return strings.NewReader(s) }

func TestConversationLifecycle(t *testing.T) {
	t.Parallel()
	app, handler := newTestApp(t)
	s := newSession(t, app, handler, system.RoleUser)

	rec := doJSON(t, handler, http.MethodGet, "/api/v1/conversations", s.token, nil)
	expectStatus(t, rec, http.StatusOK, "empty list")
	if strings.TrimSpace(rec.Body.String()) != "[]" {
		t.Errorf("empty list body = %s, want []", rec.Body.String())
	}

	id := newConversation(t, handler, s.token)
	list := decodeBody[[]conversationSummaryResponse](t, doJSON(t, handler, http.MethodGet, "/api/v1/conversations", s.token, nil))
	if len(list) != 1 || list[0].ID != id {
		t.Errorf("list = %+v", list)
	}

	rec = doJSON(t, handler, http.MethodGet, "/api/v1/conversations/"+id, s.token, nil)
	expectStatus(t, rec, http.StatusOK, "get")
	if d := decodeBody[conversationDetailResponse](t, rec); d.ID != id || d.Messages == nil {
		t.Errorf("detail = %+v; messages must be [] not null", d)
	}

	expectStatus(t, doJSON(t, handler, http.MethodDelete, "/api/v1/conversations/"+id, s.token, nil), http.StatusOK, "delete")
	expectStatus(t, doJSON(t, handler, http.MethodGet, "/api/v1/conversations/"+id, s.token, nil), http.StatusNotFound, "get after delete")
	expectStatus(t, doJSON(t, handler, http.MethodDelete, "/api/v1/conversations/"+id, s.token, nil), http.StatusNotFound, "delete twice")
}

func TestConversationsAreIsolatedBetweenUsers(t *testing.T) {
	t.Parallel()
	app, handler := newTestApp(t)
	owner := newSession(t, app, handler, system.RoleUser)
	other := newSession(t, app, handler, system.RoleAdministrator)
	id := newConversation(t, handler, owner.token)

	expectStatus(t, doJSON(t, handler, http.MethodGet, "/api/v1/conversations/"+id, other.token, nil), http.StatusNotFound, "other user get")
	expectStatus(t, doJSON(t, handler, http.MethodDelete, "/api/v1/conversations/"+id, other.token, nil), http.StatusNotFound, "other user delete")
	if list := decodeBody[[]conversationSummaryResponse](t, doJSON(t, handler, http.MethodGet, "/api/v1/conversations", other.token, nil)); len(list) != 0 {
		t.Errorf("other user sees %d conversations", len(list))
	}
	if _, err := app.Store.GetConversation(owner.user.ID, id); err != nil {
		t.Error("other user's delete attempt removed the conversation")
	}
}

func TestConversationResponseMappers(t *testing.T) {
	t.Parallel()
	if toMessageSources(nil) != nil || toMessageSources([]system.MessageSource{}) != nil {
		t.Error("no sources should map to nil (omitted in JSON)")
	}
	src := toMessageSources([]system.MessageSource{{MaterialID: "m", Title: "t", ChunkID: "c", Score: 0.5}})
	if len(src) != 1 || src[0].MaterialID != "m" || src[0].ChunkID != "c" || src[0].Score != 0.5 {
		t.Errorf("sources = %+v", src)
	}

	now := time.Now()
	c := &system.Conversation{ID: "conv_1", Title: "T", UpdatedAt: now, Messages: []system.Message{
		{ID: "msg_1", Role: system.MessageRoleUser, Content: "q", CreatedAt: now},
	}}
	if s := toConversationSummary(c); s.ID != "conv_1" || s.Title != "T" || !s.UpdatedAt.Equal(now) {
		t.Errorf("summary = %+v", s)
	}
	d := toConversationDetail(c)
	if len(d.Messages) != 1 || d.Messages[0].Status != "complete" || d.Messages[0].Sources != nil {
		t.Errorf("detail = %+v", d)
	}
}
