package smsgate

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
)

func inboxTestAgent(t *testing.T, handler http.HandlerFunc) *Agent {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	dir := t.TempDir()
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	a, err := NewAgent(Config{
		Server: "https://example.invalid", Gateway: server.URL, GatewayUser: "sms",
		StateDir: dir, TestRecipient: "+31600000001",
	}, "test-token", "test-password")
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func TestSTOPPersistsAcrossAgentRestart(t *testing.T) {
	var inbox string = `[{"sender":"0031 6 00000001","contentPreview":" stop please "}]`
	a := inboxTestAgent(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/inbox" {
			t.Error("unexpected gateway request")
		}
		w.Header().Set("X-Total-Count", "1")
		fmt.Fprint(w, inbox)
	})
	suppressed, err := a.checkSuppression(context.Background(), "+31600000001")
	if err != nil || !suppressed {
		t.Fatalf("STOP was not recorded: %v %v", suppressed, err)
	}
	restarted, err := NewAgent(a.cfg, "test-token", "test-password")
	if err != nil {
		t.Fatal(err)
	}
	suppressed, err = restarted.checkSuppression(context.Background(), "+31600000001")
	if err != nil || !suppressed {
		t.Fatalf("STOP was lost on restart: %v %v", suppressed, err)
	}
	if got := restarted.process(context.Background(), testClaim(), false, nil, nil); got.Reason != "skipped_recipient_stop" {
		t.Fatalf("queued test was not suppressed: %+v", got)
	}
}

func TestIncompleteInboxFailsClosed(t *testing.T) {
	a := inboxTestAgent(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("X-Total-Count", "501")
		fmt.Fprint(w, "[]")
	})
	if _, err := a.checkSuppression(context.Background(), "+31600000001"); err == nil {
		t.Fatal("incomplete inbox accepted")
	}
}

func TestStopCommandRequiresStandaloneFirstWord(t *testing.T) {
	for _, text := range []string{"STOP", " stop please ", "STOP\nno more"} {
		if !isStopCommand(text) {
			t.Errorf("missed STOP command: %q", text)
		}
	}
	for _, text := range []string{"", "stopwatch", "please STOP"} {
		if isStopCommand(text) {
			t.Errorf("unexpected STOP command: %q", text)
		}
	}
}
