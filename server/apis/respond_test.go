package apis

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/whisdom/server/system"
)

func TestWriteJSON(t *testing.T) {
	t.Parallel()
	rec := httptest.NewRecorder()
	writeJSON(rec, http.StatusCreated, map[string]int{"n": 1})
	if rec.Code != http.StatusCreated || rec.Header().Get("Content-Type") != "application/json" || strings.TrimSpace(rec.Body.String()) != `{"n":1}` {
		t.Errorf("writeJSON = %d %q %q", rec.Code, rec.Header().Get("Content-Type"), rec.Body.String())
	}
	rec = httptest.NewRecorder()
	writeJSON(rec, http.StatusOK, nil)
	if rec.Body.Len() != 0 {
		t.Errorf("nil body wrote %q", rec.Body.String())
	}
	rec = httptest.NewRecorder()
	assertNoPanicAPI(t, "unencodable value", func() { writeJSON(rec, http.StatusOK, make(chan int)) })
}

func TestWriteError(t *testing.T) {
	t.Parallel()
	rec := httptest.NewRecorder()
	writeError(rec, http.StatusTeapot, "short and stout")
	if rec.Code != http.StatusTeapot || strings.TrimSpace(rec.Body.String()) != `{"error":"short and stout"}` {
		t.Errorf("writeError = %d %q", rec.Code, rec.Body.String())
	}
}

func TestWriteSystemError(t *testing.T) {
	t.Parallel()
	cases := []struct {
		err  error
		want int
	}{
		{system.ErrNotFound, 404},
		{fmt.Errorf("%w: role", system.ErrNotFound), 404},
		{system.ErrPermissionDenied, 403},
		{system.ErrInvalidCredentials, 401},
		{system.ErrInvalidToken, 401},
		{system.ErrUserDisabled, 403},
		{fmt.Errorf("%w: email taken", system.ErrConflict), 409},
		{errors.New("validation failed"), 400},
	}
	for _, tc := range cases {
		rec := httptest.NewRecorder()
		writeSystemError(rec, tc.err)
		if rec.Code != tc.want {
			t.Errorf("writeSystemError(%v) = %d, want %d", tc.err, rec.Code, tc.want)
		}
	}
}

func TestDecodeJSON(t *testing.T) {
	t.Parallel()
	type body struct {
		Name string `json:"name"`
	}
	ok := []string{`{"name":"x"}`, `{}`, ` {"name":"x"} `}
	bad := []string{``, `{`, `{"name":1}`, `{"other":1}`, `"string"`, `[1]`}
	for _, in := range ok {
		var v body
		if err := decodeJSON(httptest.NewRequest(http.MethodPost, "/", strings.NewReader(in)), &v); err != nil {
			t.Errorf("decodeJSON(%q): %v", in, err)
		}
	}
	for _, in := range bad {
		var v body
		if err := decodeJSON(httptest.NewRequest(http.MethodPost, "/", strings.NewReader(in)), &v); err == nil {
			t.Errorf("decodeJSON(%q) should fail", in)
		}
	}
}
