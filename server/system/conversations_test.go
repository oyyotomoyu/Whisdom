package system

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestCreateConversation(t *testing.T) {
	t.Parallel()
	s := newTestStore(t)
	c := s.CreateConversation("usr_owner")
	if !strings.HasPrefix(c.ID, "conv_") || c.UserID != "usr_owner" || c.Title != "" || len(c.Messages) != 0 {
		t.Errorf("unexpected new conversation: %+v", c)
	}
	if c.CreatedAt.IsZero() || !c.UpdatedAt.Equal(c.CreatedAt) {
		t.Errorf("timestamps = %v / %v", c.CreatedAt, c.UpdatedAt)
	}
}

func TestListConversationsScopedAndOrdered(t *testing.T) {
	t.Parallel()
	s := newTestStore(t)
	older := s.CreateConversation("usr_a")
	newer := s.CreateConversation("usr_a")
	s.CreateConversation("usr_b")

	base := time.Now()
	older.UpdatedAt = base
	newer.UpdatedAt = base.Add(time.Second)

	got := s.ListConversations("usr_a")
	if len(got) != 2 || got[0].ID != newer.ID || got[1].ID != older.ID {
		t.Fatalf("ListConversations = %v, want [newer, older]", ids(got))
	}

	if got := s.ListConversations("usr_nobody"); got == nil || len(got) != 0 {
		t.Errorf("unknown user should get an empty, non-nil list, got %v", got)
	}
}

func TestGetConversationScopedToOwner(t *testing.T) {
	t.Parallel()
	s := newTestStore(t)
	c := s.CreateConversation("usr_owner")

	if got, err := s.GetConversation("usr_owner", c.ID); err != nil || got.ID != c.ID {
		t.Errorf("owner Get = %v, %v", got, err)
	}
	for name, args := range map[string][2]string{
		"other user": {"usr_intruder", c.ID},
		"missing id": {"usr_owner", "conv_missing"},
		"empty":      {"", ""},
	} {
		if _, err := s.GetConversation(args[0], args[1]); !errors.Is(err, ErrNotFound) {
			t.Errorf("%s: err = %v, want ErrNotFound", name, err)
		}
	}
}

func TestDeleteConversationScopedToOwner(t *testing.T) {
	t.Parallel()
	s := newTestStore(t)
	c := s.CreateConversation("usr_owner")

	if err := s.DeleteConversation("usr_intruder", c.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("other user delete: err = %v, want ErrNotFound", err)
	}
	if _, err := s.GetConversation("usr_owner", c.ID); err != nil {
		t.Fatal("other user's delete attempt must not remove the conversation")
	}
	if err := s.DeleteConversation("usr_owner", c.ID); err != nil {
		t.Fatalf("owner delete: %v", err)
	}
	if err := s.DeleteConversation("usr_owner", c.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("second delete: err = %v, want ErrNotFound", err)
	}
}

func TestAppendMessageSetsTitleFromFirstUserMessage(t *testing.T) {
	t.Parallel()
	s := newTestStore(t)
	c := s.CreateConversation("usr_owner")

	if _, err := s.AppendMessage("usr_owner", c.ID, MessageRoleAssistant, "assistant first", nil); err != nil {
		t.Fatalf("AppendMessage: %v", err)
	}
	if c.Title != "" {
		t.Errorf("assistant message set title to %q", c.Title)
	}

	sources := []MessageSource{{MaterialID: "mat_1", Title: "doc"}}
	msg, err := s.AppendMessage("usr_owner", c.ID, MessageRoleUser, "What is the refund policy?", sources)
	if err != nil {
		t.Fatalf("AppendMessage: %v", err)
	}
	if !strings.HasPrefix(msg.ID, "msg_") || msg.ConversationID != c.ID || len(msg.Sources) != 1 {
		t.Errorf("unexpected message: %+v", msg)
	}
	if c.Title != "What is the refund policy?" {
		t.Errorf("Title = %q", c.Title)
	}
	if !c.UpdatedAt.Equal(msg.CreatedAt) {
		t.Error("AppendMessage should bump UpdatedAt")
	}

	if _, err := s.AppendMessage("usr_owner", c.ID, MessageRoleUser, "second question", nil); err != nil {
		t.Fatalf("AppendMessage: %v", err)
	}
	if c.Title != "What is the refund policy?" {
		t.Errorf("later message overwrote title with %q", c.Title)
	}
	if len(c.Messages) != 3 {
		t.Errorf("len(Messages) = %d, want 3", len(c.Messages))
	}
}

func TestAppendMessageRejectsWrongOwnerOrMissing(t *testing.T) {
	t.Parallel()
	s := newTestStore(t)
	c := s.CreateConversation("usr_owner")

	if _, err := s.AppendMessage("usr_intruder", c.ID, MessageRoleUser, "hi", nil); !errors.Is(err, ErrNotFound) {
		t.Errorf("wrong owner: err = %v, want ErrNotFound", err)
	}
	if _, err := s.AppendMessage("usr_owner", "conv_missing", MessageRoleUser, "hi", nil); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing conversation: err = %v, want ErrNotFound", err)
	}
	if len(c.Messages) != 0 {
		t.Error("rejected appends must not add messages")
	}
}

func TestSetConversationTitle(t *testing.T) {
	t.Parallel()
	s := newTestStore(t)
	c := s.CreateConversation("usr_owner")

	got, err := s.SetConversationTitle("usr_owner", c.ID, "Refund policy")
	if err != nil || got.Title != "Refund policy" {
		t.Fatalf("SetConversationTitle = %v, %v", got, err)
	}
	if _, err := s.SetConversationTitle("usr_intruder", c.ID, "hijacked"); !errors.Is(err, ErrNotFound) {
		t.Errorf("wrong owner: err = %v, want ErrNotFound", err)
	}
	if _, err := s.SetConversationTitle("usr_owner", "conv_missing", "x"); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing: err = %v, want ErrNotFound", err)
	}
	if c.Title != "Refund policy" {
		t.Errorf("rejected update changed title to %q", c.Title)
	}
}

func TestDeriveTitle(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("a", 61)
	cases := map[string]string{
		"":                      "",
		"short":                 "short",
		strings.Repeat("b", 60): strings.Repeat("b", 60),
		long:                    strings.Repeat("a", 60) + "…",
		strings.Repeat("日", 70): strings.Repeat("日", 60) + "…",
	}
	for in, want := range cases {
		if got := deriveTitle(in); got != want {
			t.Errorf("deriveTitle(len %d) = %q, want %q", len(in), got, want)
		}
	}
}

func ids(convs []*Conversation) []string {
	out := make([]string, len(convs))
	for i, c := range convs {
		out[i] = c.ID
	}
	return out
}
