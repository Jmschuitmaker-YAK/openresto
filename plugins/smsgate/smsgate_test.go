package smsgate

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestSubmitPending(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/message" {
			t.Error("wrong endpoint")
		}
		u, p, ok := r.BasicAuth()
		if !ok || u != "sms" || p != "test-only" {
			t.Error("wrong authentication")
		}
		var b submission
		if err := json.NewDecoder(r.Body).Decode(&b); err != nil {
			t.Error(err)
		}
		if b.ID != "delivery-1" || len(b.PhoneNumbers) != 1 || b.PhoneNumbers[0] != "+12025550123" || b.TextMessage.Text != "Test" || b.ValidUntil.IsZero() {
			t.Error("incorrect request")
		}
		w.WriteHeader(201)
		w.Write([]byte(`{"id":"delivery-1","state":"Pending"}`))
	}))
	defer s.Close()
	c, err := New(s.URL, "sms", "test-only")
	if err != nil {
		t.Fatal(err)
	}
	m, err := c.Submit(context.Background(), "delivery-1", "+12025550123", "Test", time.Now().Add(time.Hour))
	if err != nil || m.State != "Pending" {
		t.Fatalf("unexpected result: %+v %v", m, err)
	}
}
func TestErrors(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		body   string
	}{{"auth", 401, ""}, {"unavailable", 503, ""}, {"bad JSON", 200, "oops"}, {"wrong ID", 200, `{"id":"wrong","state":"Pending"}`}} {
		t.Run(tc.name, func(t *testing.T) {
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(tc.status); w.Write([]byte(tc.body)) }))
			defer s.Close()
			c, _ := New(s.URL, "sms", "test-only")
			if _, err := c.Submit(context.Background(), "delivery-1", "+12025550123", "Test", time.Now().Add(time.Hour)); err == nil {
				t.Fatal("expected error")
			}
		})
	}
}
func TestValidation(t *testing.T) {
	if _, err := New("http://user:pass@example.com", "sms", "test-only"); err == nil {
		t.Fatal("URL credentials accepted")
	}
	c, _ := New("http://127.0.0.1:8080", "sms", "test-only")
	if _, err := c.Submit(context.Background(), "delivery-1", "0612345678", "Test", time.Now().Add(time.Hour)); err == nil {
		t.Fatal("invalid number accepted")
	}
}
func TestNoRedirect(t *testing.T) {
	dest := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { t.Error("redirect followed") }))
	defer dest.Close()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, dest.URL, 307) }))
	defer s.Close()
	c, _ := New(s.URL, "sms", "test-only")
	if _, err := c.Submit(context.Background(), "delivery-1", "+12025550123", "Test", time.Now().Add(time.Hour)); err == nil {
		t.Fatal("redirect accepted")
	}
}
