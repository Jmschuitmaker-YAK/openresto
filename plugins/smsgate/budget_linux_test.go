package smsgate

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestBudgetSurvivesConcurrentAgentsAndExpiry(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()
	var allowed atomic.Int32
	var workers sync.WaitGroup
	for i := 0; i < 20; i++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			ok, err := reserveSend(dir, "+12025550123", now)
			if err != nil {
				t.Error(err)
			}
			if ok {
				allowed.Add(1)
			}
		}()
	}
	workers.Wait()
	if allowed.Load() != recipientDailyLimit {
		t.Fatalf("allowed %d", allowed.Load())
	}
	if ok, err := reserveSend(dir, "+12025550123", now.Add(24*time.Hour)); !ok || err != nil {
		t.Fatalf("expired reservations still count: %v %v", ok, err)
	}
}

func TestGatewayBudgetAcrossRecipients(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()
	for i := 0; i <= gatewayDailyLimit; i++ {
		ok, err := reserveSend(dir, fmt.Sprintf("+1202555%04d", i), now)
		if err != nil || ok != (i < gatewayDailyLimit) {
			t.Fatalf("unexpected result at %d: %v %v", i, ok, err)
		}
	}
}

func TestJournalPrunesOnlyExpiredDeliveryFiles(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()
	stale := filepath.Join(dir, "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa.attempt")
	recent := filepath.Join(dir, "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa.result")
	other := filepath.Join(dir, "send-budget.json")
	for _, path := range []string{stale, recent, other} {
		if err := os.WriteFile(path, nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	old := now.Add(-journalRetention - time.Hour)
	for _, path := range []string{stale, other} {
		if err := os.Chtimes(path, old, old); err != nil {
			t.Fatal(err)
		}
	}
	if err := pruneJournal(dir, now); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Fatal("stale marker retained")
	}
	for _, path := range []string{recent, other} {
		if _, err := os.Stat(path); err != nil {
			t.Fatal(err)
		}
	}
}
