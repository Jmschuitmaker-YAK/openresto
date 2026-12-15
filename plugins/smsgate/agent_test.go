package smsgate

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func testAgent(t *testing.T, gateway http.HandlerFunc) *Agent {
	t.Helper()
	s := httptest.NewServer(gateway)
	t.Cleanup(s.Close)
	dir := t.TempDir()
	if err := os.Chmod(dir,0700); err != nil { t.Fatal(err) }
	a,err:=NewAgent(Config{Server:"https://openresto.example.org",Gateway:s.URL,
		GatewayUser:"sms",StateDir:dir,TestRecipient:"+12025550123"},"test-token","test-password")
	if err!=nil {t.Fatal(err)}
	return a
}

func testClaim() claim {
	return claim{DeliveryRef:strings.Repeat("a",32),Lease:strings.Repeat("b",64),
		Expires:time.Now().Add(2*time.Minute),Occurred:time.Now(),Event:"plugin.test"}
}

func TestAgentTestDeliveryAndJournal(t *testing.T) {
	calls:=0
	a:=testAgent(t,func(w http.ResponseWriter,r *http.Request){
		calls++
		var b submission
		if err:=json.NewDecoder(r.Body).Decode(&b);err!=nil {t.Error(err)}
		if b.ID!=strings.Repeat("a",32)||len(b.PhoneNumbers)!=1||b.PhoneNumbers[0]!="+12025550123" {t.Error("wrong test delivery")}
		json.NewEncoder(w).Encode(Message{ID:b.ID,State:"Pending"})
	})
	d:=testClaim()
	r:=a.process(context.Background(),d,false,nil)
	if r.Status!="sent"||r.Reason!="gateway_pending" {t.Fatalf("unexpected result %+v",r)}
	// Simulate redelivery after result acknowledgement is lost.
	if got:=a.process(context.Background(),d,false,nil);got!=r {t.Fatalf("journal lost: %+v",got)}
	if calls!=1 {t.Fatalf("sent %d requests",calls)}
}

func TestAgentAmbiguousAttemptNeverResends(t *testing.T) {
	calls:=0
	a:=testAgent(t,func(w http.ResponseWriter,r *http.Request){
		calls++
		w.WriteHeader(http.StatusServiceUnavailable)
	})
	d:=testClaim()
	r:=a.process(context.Background(),d,false,nil)
	if r.Status!="uncertain" {t.Fatalf("unexpected result %+v",r)}
	if err:=os.Remove(filepath.Join(a.cfg.StateDir,d.DeliveryRef+".result"));err!=nil {t.Fatal(err)}
	if r:=a.process(context.Background(),d,false,nil);r.Status!="uncertain" {t.Fatalf("unexpected crash recovery %+v",r)}
	if calls!=1 {t.Fatalf("sent %d requests",calls)}
}

func TestAgentSkipsDisabledAndStale(t *testing.T) {
	a:=testAgent(t,func(w http.ResponseWriter,r *http.Request){t.Error("unexpected SMS")})
	d:=testClaim()
	d.Event="booking.created"
	if r:=a.process(context.Background(),d,true,map[string]bool{"booking.created":true});r.Reason!="skipped_disabled" {t.Fatalf("%+v",r)}
	d.Event="plugin.test"
	d.Occurred=time.Now().Add(-time.Hour)
	if r:=a.process(context.Background(),d,false,nil);r.Reason!="skipped_stale" {t.Fatalf("%+v",r)}
}

func TestAgentPullProtocol(t *testing.T) {
	a:=testAgent(t,func(w http.ResponseWriter,r *http.Request){
		json.NewEncoder(w).Encode(Message{ID:strings.Repeat("a",32),State:"Pending"})
	})
	d:=testClaim()
	reported:=false
	server:=httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
		if r.Header.Get("X-API-Key")!="test-token" {t.Error("missing plugin authentication")}
		switch r.URL.Path {
		case "/api/plugins/v1/self":
			w.Write([]byte(`{"transport":"pull","enabled":false}`))
		case "/api/plugins/v1/claim":
			json.NewEncoder(w).Encode(d)
		case "/api/plugins/v1/result":
			var result struct {
				DeliveryRef string `json:"deliveryRef"`
				Lease string `json:"lease"`
				Status string `json:"status"`
				Reason string `json:"reason"`
			}
			if err:=json.NewDecoder(r.Body).Decode(&result);err!=nil {t.Error(err)}
			if result.DeliveryRef!=d.DeliveryRef||result.Lease!=d.Lease||result.Status!="sent"||result.Reason!="gateway_pending" {t.Errorf("wrong result %+v",result)}
			reported=true
			w.WriteHeader(http.StatusNoContent)
		default: t.Error("unexpected endpoint")
		}
	}))
	defer server.Close()
	a.cfg.Server=server.URL
	a.http=server.Client()
	if err:=a.Tick(context.Background());err!=nil {t.Fatal(err)}
	if !reported {t.Fatal("missing result")}
}
