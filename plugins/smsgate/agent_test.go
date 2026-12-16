package smsgate

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func testAgent(t *testing.T, gateway http.HandlerFunc) *Agent {
	t.Helper()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/inbox" {
			w.Header().Set("X-Total-Count", "0")
			w.Write([]byte("[]"))
			return
		}
		gateway(w, r)
	}))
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
	var calls atomic.Int32
	a:=testAgent(t,func(w http.ResponseWriter,r *http.Request){
		if r.URL.Path=="/inbox" {
			w.Header().Set("X-Total-Count","0")
			w.Write([]byte("[]"))
			return
		}
		calls.Add(1)
		var b submission
		if err:=json.NewDecoder(r.Body).Decode(&b);err!=nil {t.Error(err)}
		if b.ID!=strings.Repeat("a",32)||len(b.PhoneNumbers)!=1||b.PhoneNumbers[0]!="+12025550123" {t.Error("wrong test delivery")}
		json.NewEncoder(w).Encode(Message{ID:b.ID,State:"Pending"})
	})
	d:=testClaim()
	r:=a.process(context.Background(),d,false,nil,nil)
	if r.Status!="sent"||r.Reason!="gateway_pending" {t.Fatalf("unexpected result %+v",r)}
	// Simulate redelivery after result acknowledgement is lost.
	if got:=a.process(context.Background(),d,false,nil,nil);got!=r {t.Fatalf("journal lost: %+v",got)}
	if calls.Load()!=1 {t.Fatalf("sent %d requests",calls.Load())}
}

func TestAgentAmbiguousAttemptNeverResends(t *testing.T) {
	var calls atomic.Int32
	a:=testAgent(t,func(w http.ResponseWriter,r *http.Request){
		if r.Method == http.MethodPost { calls.Add(1) }
		w.WriteHeader(http.StatusServiceUnavailable)
	})
	d:=testClaim()
	r:=a.process(context.Background(),d,false,nil,nil)
	if r.Status!="uncertain" {t.Fatalf("unexpected result %+v",r)}
	if err:=os.Remove(filepath.Join(a.cfg.StateDir,d.DeliveryRef+".result"));err!=nil {t.Fatal(err)}
	if r:=a.process(context.Background(),d,false,nil,nil);r.Status!="uncertain" {t.Fatalf("unexpected crash recovery %+v",r)}
	if calls.Load()!=1 {t.Fatalf("sent %d requests",calls.Load())}
}

func TestAgentSkipsDisabledAndStale(t *testing.T) {
	a:=testAgent(t,func(w http.ResponseWriter,r *http.Request){t.Error("unexpected SMS")})
	d:=testClaim()
	d.Event="booking.created"
	if r:=a.process(context.Background(),d,true,map[string]bool{"booking.created":true},nil);r.Reason!="skipped_disabled" {t.Fatalf("%+v",r)}
	d.Event="plugin.test"
	d.Occurred=time.Now().Add(-time.Hour)
	if r:=a.process(context.Background(),d,false,nil,nil);r.Reason!="skipped_stale" {t.Fatalf("%+v",r)}
}

func TestAgentPullProtocol(t *testing.T) {
	a:=testAgent(t,func(w http.ResponseWriter,r *http.Request){
		json.NewEncoder(w).Encode(Message{ID:strings.Repeat("a",32),State:"Pending"})
	})
	d:=testClaim()
	var reported atomic.Bool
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
			reported.Store(true)
			w.WriteHeader(http.StatusNoContent)
		default: t.Error("unexpected endpoint")
		}
	}))
	defer server.Close()
	a.cfg.Server=server.URL
	a.http=server.Client()
	if err:=a.Tick(context.Background());err!=nil {t.Fatal(err)}
	if !reported.Load() {t.Fatal("missing result")}
}

func TestAgentBookingUsesCurrentScopedRecipient(t *testing.T) {
	var calls atomic.Int32
	now:=time.Now().UTC()
	start:=now.Add(24*time.Hour)
	zone,err:=time.LoadLocation("Europe/Amsterdam")
	if err!=nil {t.Fatal(err)}
	expectedDate:=start.In(zone).Format("2006-01-02 15:04")
	a:=testAgent(t,func(w http.ResponseWriter,r *http.Request){
		if r.URL.Path=="/inbox" {
			w.Header().Set("X-Total-Count","0")
			w.Write([]byte("[]"))
			return
		}
		calls.Add(1)
		var b submission
		if err:=json.NewDecoder(r.Body).Decode(&b);err!=nil {t.Error(err)}
		if len(b.PhoneNumbers)!=1||b.PhoneNumbers[0]!="+12025550124" {t.Error("wrong booking recipient")}
		if !strings.Contains(b.TextMessage.Text,expectedDate) || !strings.Contains(b.TextMessage.Text,"2 guests") {t.Error("incorrect restaurant-local booking text")}
		json.NewEncoder(w).Encode(Message{ID:b.ID,State:"Pending"})
	})
	a.cfg.SendBookings=true
	a.cfg.TestRecipient="+12025550124"
	a.now=func()time.Time{return now}
	d:=testClaim()
	d.Event="booking.created"
	d.Occurred=a.now()
	d.Expires=a.now().Add(2*time.Minute)
	p:=&d.Payload.Data
	p.BookingID=12
	p.RestaurantID=3
	p.Ref="TEST-REF"
	p.Name="Example restaurant"
	p.Zone="Europe/Amsterdam"
	p.Date=start.Format(time.RFC3339Nano)
	p.Seats=2
	var changed atomic.Bool
	var otherRecipient atomic.Bool
 var disabled atomic.Bool
 var optedOut atomic.Bool
	server:=httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
		if r.URL.Path=="/api/plugins/v1/self" {
			json.NewEncoder(w).Encode(map[string]any{"enabled":!disabled.Load(),"config":map[string]bool{"sendConfirmation":true}})
			return
		}
		if r.URL.Path!="/api/bookings/12"||r.Header.Get("X-API-Key")!="test-token" {t.Error("incorrect scoped booking request")}
		b:=booking{ID:12,RestaurantID:3,Ref:"TEST-REF",Date:p.Date,Seats:2,Phone:"+12025550124",SmsOptIn:!optedOut.Load()}
		if changed.Load(){b.Cancelled=true}
		if otherRecipient.Load(){b.Phone="+12025550125"}
		json.NewEncoder(w).Encode(b)
	}))
	defer server.Close()
	a.cfg.Server=server.URL
	a.http=server.Client()
	r:=a.process(context.Background(),d,true,map[string]bool{"booking.created":true},nil)
	if r.Reason!="gateway_pending" {t.Fatalf("unexpected result %+v",r)}
	before:=calls.Load()
	d.DeliveryRef=strings.Repeat("c",32)
	changed.Store(true)
	r=a.process(context.Background(),d,true,map[string]bool{"booking.created":true},nil)
	if r.Reason!="skipped_superseded"||calls.Load()!=before {t.Fatalf("obsolete booking was not skipped: %+v",r)}
	d.DeliveryRef=strings.Repeat("d",32)
	changed.Store(false)
	otherRecipient.Store(true)
	r=a.process(context.Background(),d,true,map[string]bool{"booking.created":true},nil)
	if r.Reason!="skipped_test_recipient_only"||calls.Load()!=before {t.Fatalf("unexpected recipient not skipped: %+v",r)}
	otherRecipient.Store(false)
	optedOut.Store(true)
	d.DeliveryRef=strings.Repeat("e",32)
	r=a.process(context.Background(),d,true,map[string]bool{"booking.created":true},nil)
	if r.Reason!="skipped_no_opt_in"||calls.Load()!=before {t.Fatalf("no opt-in not skipped: %+v",r)}
	optedOut.Store(false)
	disabled.Store(true)
	d.DeliveryRef=strings.Repeat("f",32)
	r=a.process(context.Background(),d,true,map[string]bool{"booking.created":true},nil)
	if r.Reason!="skipped_disabled"||calls.Load()!=before {t.Fatalf("emergency disable not honored: %+v",r)}
}

func TestAgentRecoversGatewayStateAfterInterruptedSubmission(t *testing.T) {
	d := testClaim()
	a := testAgent(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/message/"+d.DeliveryRef {
			t.Error("attempted to resubmit an interrupted delivery")
		}
		json.NewEncoder(w).Encode(Message{ID: d.DeliveryRef, State: "Delivered"})
	})
	if err := writeNew(filepath.Join(a.cfg.StateDir, d.DeliveryRef+".attempt"), []byte("attempted")); err != nil {
		t.Fatal(err)
	}
	if got := a.process(context.Background(), d, false, nil, nil); got != (outcome{"sent", "gateway_delivered"}) {
		t.Fatalf("unexpected result %+v", got)
	}
}
