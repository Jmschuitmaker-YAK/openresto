package smsgate

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

func loadSuppressionKey(dir string) ([]byte, error) {
	path := filepath.Join(dir, "suppression.key")
	key, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		key = make([]byte, 32)
		if _, err := rand.Read(key); err != nil {
			return nil, err
		}
		if err := writeNew(path, key); err != nil {
			return nil, err
		}
		if err := syncDir(dir); err != nil {
			return nil, err
		}
		return key, nil
	}
	if err != nil || len(key) != 32 {
		return nil, errors.New("SMS suppression key unavailable")
	}
	return key, nil
}

func (a *Agent) suppressionPath(phone string) string {
	mac := hmac.New(sha256.New, a.suppressionKey)
	mac.Write([]byte(phone))
	return filepath.Join(a.cfg.StateDir, "stop-"+hex.EncodeToString(mac.Sum(nil)))
}

func (a *Agent) checkSuppression(ctx context.Context, phone string) (bool, error) {
	path := a.suppressionPath(phone)
	if _, err := os.Lstat(path); err == nil {
		return true, nil
	} else if !os.IsNotExist(err) {
		return false, err
	}
	senders, err := a.gateway.stopSenders(ctx)
	if err != nil {
		return false, err
	}
	for _, sender := range senders {
		if err := writeNew(a.suppressionPath(sender), nil); err != nil && !os.IsExist(err) {
			return false, err
		}
	}
	if len(senders) > 0 {
		if err := syncDir(a.cfg.StateDir); err != nil {
			return false, err
		}
	}
	_, err = os.Lstat(path)
	return err == nil, nilIfNotExist(err)
}

func nilIfNotExist(err error) error {
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

// A leading STOP also accepts a recipient's explanation after the command.
func isStopCommand(body string) bool {
	words := strings.Fields(body)
	return len(words) != 0 && strings.EqualFold(words[0], "STOP")
}

func (c *Client) stopSenders(ctx context.Context) ([]string, error) {
	u := *c.base
	u.Path = "/inbox"
	u.RawQuery = "type=SMS&limit=500"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, errors.New("invalid SMS inbox request")
	}
	req.SetBasicAuth(c.username, c.password)
	res, err := c.http.Do(req)
	if err != nil {
		return nil, errors.New("SMS inbox unavailable")
	}
	defer res.Body.Close()
	total, err := strconv.Atoi(res.Header.Get("X-Total-Count"))
	if res.StatusCode != http.StatusOK || err != nil || total < 0 || total > 500 {
		return nil, errors.New("SMS inbox unavailable or exceeds poll limit")
	}
	const maxBody = 1024 * 1024
	body, err := io.ReadAll(io.LimitReader(res.Body, maxBody+1))
	var items []struct {
		Sender         string  `json:"sender"`
		ContentPreview *string `json:"contentPreview"`
	}
	if err != nil || len(body) > maxBody || json.Unmarshal(body, &items) != nil || items == nil || len(items) != total {
		return nil, errors.New("incomplete SMS inbox")
	}
	var senders []string
	for _, item := range items {
		if item.ContentPreview == nil {
			return nil, errors.New("SMS inbox content unavailable")
		}
		if isStopCommand(*item.ContentPreview) {
			phone := strings.NewReplacer(" ", "", "-", "", "(", "", ")", "").Replace(item.Sender)
			if strings.HasPrefix(phone, "00") {
				phone = "+" + phone[2:]
			}
			if !e164.MatchString(phone) {
				return nil, errors.New("STOP sender has no international number")
			}
			senders = append(senders, phone)
		}
	}
	return senders, nil
}
