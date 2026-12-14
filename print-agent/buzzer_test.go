package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type buzzerTestConn struct {
	fakeConn
	reply     *strings.Reader
	pulses    int
	failPulse bool
}

func (c *buzzerTestConn) Read(p []byte) (int, error) { return c.reply.Read(p) }
func (c *buzzerTestConn) Write(p []byte) (int, error) {
	if bytes.Equal(p, []byte{0x1b, 0x70, 0x01, 0x32, 0xc8}) {
		c.pulses++
		if c.failPulse {
			return 0, errors.New("write interrupted")
		}
	}
	return c.fakeConn.Write(p)
}

func TestOnlineBuzzerAfterAcknowledgement(t *testing.T) {
	for _, tc := range []struct {
		name                                                                                  string
		enabled, eligible, lostAck, printerDown, buzzDown, wrongMode, pulseFails, reservation bool
		wantPulses                                                                            int
	}{
		{name: "success", enabled: true, eligible: true, wantPulses: 2},
		{name: "reservation success", enabled: true, eligible: true, reservation: true, wantPulses: 2},
		{name: "reservation disabled", eligible: true, reservation: true},
		{name: "reservation reprint or update", enabled: true, reservation: true},
		{name: "disabled", eligible: true},
		{name: "legacy order or reprint", enabled: true},
		{name: "acknowledgement lost", enabled: true, eligible: true, lostAck: true},
		{name: "printer unavailable", enabled: true, eligible: true, printerDown: true},
		{name: "separate buzzer transport unavailable", enabled: true, eligible: true, buzzDown: true},
		{name: "external mode", enabled: true, eligible: true, wrongMode: true},
		{name: "partial buzzer sequence", enabled: true, eligible: true, pulseFails: true, wantPulses: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			printerConn := &fakeConn{}
			a, _ := newTestAgent(t, printerConn)
			p := a.cfg.Printers["bar"]
			p.OnlineTakeawayBuzzer = tc.enabled && !tc.reservation
			p.ReservationBuzzer = tc.enabled && tc.reservation
			a.cfg.Printers["bar"] = p
			reply := "7'119\x1f0\x00"
			if tc.wrongMode {
				reply = "7'119\x1f1\x00"
			}
			bc := &buzzerTestConn{reply: strings.NewReader(reply), failPulse: tc.pulseFails}
			j := job{ID: "fresh-order-1", Lease: "lease", Printer: "bar", Text: "AFHALEN", ExpiresAt: time.Now().Unix() + 60, OnlineTakeawayBuzzer: tc.eligible}
			if tc.reservation {
				j.Text = "RESERVERING"
				j.OnlineTakeawayBuzzer = false
				j.ReservationBuzzer = tc.eligible
				j.ExpiresAt = 0
			}
			expectStatus := "sent"
			if tc.printerDown {
				expectStatus = "retry"
			}
			var acknowledgements int
			firstAck := true
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/api/print-agent/v1/claim" {
					_ = json.NewEncoder(w).Encode(j)
					return
				}
				var got result
				if err := json.NewDecoder(r.Body).Decode(&got); err != nil || got.Status != expectStatus {
					t.Errorf("ack: %+v %v", got, err)
				}
				acknowledgements++
				if firstAck && tc.lostAck {
					firstAck = false
					w.WriteHeader(503)
					return
				}
				w.WriteHeader(204)
			}))
			defer server.Close()
			a.cfg.Server = server.URL
			a.client = server.Client()
			dialCount := 0
			a.dial = func(_ context.Context, _, _ string) (net.Conn, error) {
				dialCount++
				if tc.printerDown {
					return nil, errors.New("offline")
				}
				if dialCount == 1 {
					return printerConn, nil
				}
				if acknowledgements != 1 {
					t.Error("buzz attempted out of acknowledgement sequence")
				}
				if tc.buzzDown {
					return nil, errors.New("offline")
				}
				return bc, nil
			}
			if err := a.tick(context.Background()); (err != nil) != tc.lostAck {
				t.Fatalf("tick error: %v", err)
			}
			if bc.pulses != tc.wantPulses {
				t.Fatalf("pulses=%d want=%d", bc.pulses, tc.wantPulses)
			}
			if tc.printerDown {
				return
			}
			if !bytes.Equal(printerConn.Bytes(), receipt(j.Text, p)) {
				t.Fatal("receipt changed")
			}
			restarted := *a
			restarted.dial = func(context.Context, string, string) (net.Conn, error) { t.Fatal("replay dialed"); return nil, nil }
			if err := restarted.tick(context.Background()); err != nil {
				t.Fatal(err)
			}
			if acknowledgements != 2 {
				t.Fatal("missing replay acknowledgement")
			}
		})
	}
}
