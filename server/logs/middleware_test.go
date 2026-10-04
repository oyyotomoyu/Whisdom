package logs

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRequestLoggerIsNilSafe(t *testing.T) {
	t.Parallel()
	var nilLogger *RequestLogger
	nilLogger.Log(StatusInfo, "ignored")
	(&RequestLogger{}).Log(StatusInfo, "ignored")
}

func TestRequestLoggerWritesBoundFields(t *testing.T) {
	t.Parallel()
	svc := newTestService(t)
	rl := &RequestLogger{svc: svc, ip: "9.9.9.9", userID: "usr_bound"}
	rl.Log(StatusWarning, "something")
	rl.Log("not-a-status", "reported to stderr, not written")

	result, err := svc.Query(QueryOptions{})
	if err != nil || result.Total != 1 {
		t.Fatalf("Query = %+v, %v", result, err)
	}
	r := result.Logs[0]
	if r.IP != "9.9.9.9" || r.UserID != "usr_bound" || r.Status != StatusWarning || r.Content != "something" {
		t.Errorf("record = %+v", r)
	}
}

func TestMiddlewareBindsLogger(t *testing.T) {
	t.Parallel()
	svc := newTestService(t)
	var got *RequestLogger
	h := Middleware(svc, func(*http.Request) string { return "usr_mw" })(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = FromContext(r.Context())
		got.Log(StatusInfo, "inside handler")
	}))

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "192.0.2.10:5555"
	h.ServeHTTP(httptest.NewRecorder(), req)

	if got == nil || got.ip != "192.0.2.10" || got.userID != "usr_mw" {
		t.Fatalf("bound logger = %+v", got)
	}
	if result, _ := svc.Query(QueryOptions{}); result.Total != 1 {
		t.Errorf("Total = %d, want 1", result.Total)
	}
}

func TestMiddlewareWithNilUserFunc(t *testing.T) {
	t.Parallel()
	var got *RequestLogger
	h := Middleware(nil, nil)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = FromContext(r.Context())
		got.Log(StatusInfo, "no service: must be a no-op")
	}))
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
	if got == nil || got.userID != "" {
		t.Errorf("logger = %+v", got)
	}
}

func TestFromContextWithoutMiddleware(t *testing.T) {
	t.Parallel()
	if FromContext(context.Background()) != nil {
		t.Error("FromContext without middleware should be nil")
	}
	ctx := context.WithValue(context.Background(), contextKey{}, "wrong type")
	if FromContext(ctx) != nil {
		t.Error("FromContext with a wrong-typed value should be nil")
	}
}

func TestClientIP(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name, remote, xff, want string
	}{
		{"remote with port", "203.0.113.5:1234", "", "203.0.113.5"},
		{"ipv6 with port", "[2001:db8::1]:443", "", "2001:db8::1"},
		{"remote without port", "203.0.113.5", "", "203.0.113.5"},
		{"empty remote", "", "", ""},
		{"forwarded single", "10.0.0.1:1", "198.51.100.7", "198.51.100.7"},
		{"forwarded chain", "10.0.0.1:1", "198.51.100.7, 10.0.0.2", "198.51.100.7"},
		{"forwarded blank parts", "10.0.0.1:1", " , ,198.51.100.8", "198.51.100.8"},
		{"forwarded all blank", "10.0.0.1:1", " , ", "10.0.0.1"},
	}
	for _, tc := range cases {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.RemoteAddr = tc.remote
		if tc.xff != "" {
			req.Header.Set("X-Forwarded-For", tc.xff)
		}
		if got := ClientIP(req); got != tc.want {
			t.Errorf("%s: ClientIP = %q, want %q", tc.name, got, tc.want)
		}
	}
}
