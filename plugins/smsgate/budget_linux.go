package smsgate

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

const recipientDailyLimit = 5
const gatewayDailyLimit = 100

type budgetEntry struct {
	Recipient string    `json:"recipient"`
	At        time.Time `json:"at"`
}

type sendBudget struct {
	Key     []byte        `json:"key"`
	Entries []budgetEntry `json:"entries"`
}

// reserveSend counts attempted submissions, including ambiguous sends, in a rolling day.
// The filesystem lock serializes reservations across processes sharing the state directory.
func reserveSend(dir, phone string, now time.Time) (bool, error) {
	lock, err := os.OpenFile(filepath.Join(dir, "send-budget.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return false, err
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		return false, err
	}

	path := filepath.Join(dir, "send-budget.json")
	var budget sendBudget
	data, err := os.ReadFile(path)
	switch {
	case err == nil:
		if json.Unmarshal(data, &budget) != nil || len(budget.Key) != 32 || len(budget.Entries) > gatewayDailyLimit {
			return false, errors.New("invalid send budget")
		}
	case os.IsNotExist(err):
		budget.Key = make([]byte, 32)
		if _, err := rand.Read(budget.Key); err != nil {
			return false, err
		}
	default:
		return false, err
	}

	mac := hmac.New(sha256.New, budget.Key)
	mac.Write([]byte(phone))
	tag := hex.EncodeToString(mac.Sum(nil))
	active := budget.Entries[:0]
	count := 0
	for _, entry := range budget.Entries {
		if !entry.At.After(now.Add(-24 * time.Hour)) {
			continue
		}
		active = append(active, entry)
		if entry.Recipient == tag {
			count++
		}
	}
	if count >= recipientDailyLimit || len(active) >= gatewayDailyLimit {
		return false, nil
	}
	budget.Entries = append(active, budgetEntry{Recipient: tag, At: now})
	data, err = json.Marshal(budget)
	if err != nil {
		return false, err
	}

	file, err := os.CreateTemp(dir, ".send-budget-")
	if err != nil {
		return false, err
	}
	defer os.Remove(file.Name())
	_, err = file.Write(data)
	if err == nil {
		err = file.Sync()
	}
	closeErr := file.Close()
	if err != nil || closeErr != nil {
		return false, errors.Join(err, closeErr)
	}
	if err := os.Rename(file.Name(), path); err != nil {
		return false, err
	}
	return true, syncDir(dir)
}
