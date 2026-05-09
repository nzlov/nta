package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

type fakeNotifier struct {
	called bool
	args   notifyArgs
	err    error
}

func (f *fakeNotifier) Notify(ctx context.Context, args notifyArgs) error {
	f.called = true
	f.args = args
	return f.err
}

func TestNotifyHandlerSendsNotification(t *testing.T) {
	fake := &fakeNotifier{}

	result, err := notifyHandler(context.Background(), fake, false, notifyArgs{
		Title:   "Build finished",
		Body:    "Tests passed",
		Urgency: "critical",
		Timeout: 3000,
	})

	if err != nil {
		t.Fatalf("notifyHandler returned protocol error: %v", err)
	}
	if result.IsError {
		t.Fatalf("notifyHandler returned tool error: %#v", result.Content)
	}
	if !fake.called {
		t.Fatal("notifier was not called")
	}
	if fake.args.AppName != appName {
		t.Fatalf("AppName = %q, want %q", fake.args.AppName, appName)
	}
	if fake.args.Urgency != "critical" {
		t.Fatalf("Urgency = %q, want critical", fake.args.Urgency)
	}
}

func TestNotifyHandlerDryRunSkipsNotifier(t *testing.T) {
	fake := &fakeNotifier{}

	result, err := notifyHandler(context.Background(), fake, true, notifyArgs{Title: "Check only"})

	if err != nil {
		t.Fatalf("notifyHandler returned protocol error: %v", err)
	}
	if result.IsError {
		t.Fatalf("notifyHandler returned tool error: %#v", result.Content)
	}
	if fake.called {
		t.Fatal("notifier should not be called in dry-run mode")
	}
}

func TestNotifyHandlerValidatesArguments(t *testing.T) {
	tests := []struct {
		name string
		args notifyArgs
	}{
		{name: "missing title", args: notifyArgs{}},
		{name: "bad urgency", args: notifyArgs{Title: "x", Urgency: "urgent"}},
		{name: "negative timeout", args: notifyArgs{Title: "x", Timeout: -1}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := &fakeNotifier{}

			result, err := notifyHandler(context.Background(), fake, false, tt.args)

			if err != nil {
				t.Fatalf("notifyHandler returned protocol error: %v", err)
			}
			if !result.IsError {
				t.Fatalf("notifyHandler returned success for invalid args: %#v", result.Content)
			}
			if fake.called {
				t.Fatal("notifier should not be called for invalid arguments")
			}
		})
	}
}

func TestNotifyHandlerReportsNotifierErrorAsToolError(t *testing.T) {
	fake := &fakeNotifier{err: errors.New("session bus unavailable")}

	result, err := notifyHandler(context.Background(), fake, false, notifyArgs{Title: "x"})

	if err != nil {
		t.Fatalf("notifyHandler returned protocol error: %v", err)
	}
	if !result.IsError {
		t.Fatal("notifyHandler should report notifier failures as tool errors")
	}
}

func TestBearerAuthMiddleware(t *testing.T) {
	called := false
	handler := bearerAuthMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusNoContent)
	}), "secret")

	tests := []struct {
		name       string
		authHeader string
		wantStatus int
		wantCalled bool
	}{
		{name: "missing token", wantStatus: http.StatusUnauthorized},
		{name: "wrong token", authHeader: "Bearer wrong", wantStatus: http.StatusUnauthorized},
		{name: "valid token", authHeader: "Bearer secret", wantStatus: http.StatusNoContent, wantCalled: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			called = false
			req := httptest.NewRequest(http.MethodPost, "/mcp", nil)
			if tt.authHeader != "" {
				req.Header.Set("Authorization", tt.authHeader)
			}
			rec := httptest.NewRecorder()

			handler.ServeHTTP(rec, req)

			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
			if called != tt.wantCalled {
				t.Fatalf("called = %v, want %v", called, tt.wantCalled)
			}
		})
	}
}

func TestNormalizePath(t *testing.T) {
	tests := map[string]string{
		"":        "/mcp",
		"mcp":     "/mcp",
		"/mcp":    "/mcp",
		"mcp/":    "/mcp",
		"/mcp/":   "/mcp",
		"/api/v1": "/api/v1",
		"/":       "/",
	}

	for input, want := range tests {
		if got := normalizePath(input); got != want {
			t.Fatalf("normalizePath(%q) = %q, want %q", input, got, want)
		}
	}
}
