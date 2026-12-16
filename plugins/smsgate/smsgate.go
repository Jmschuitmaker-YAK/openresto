// Package smsgate implements the local Android SMSGate API transport.
package smsgate

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

var e164 = regexp.MustCompile(`^\+[1-9][0-9]{1,14}$`)
var messageID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// Client uses a deployment-controlled URL and credentials, never guest input.
// HTTP is intended only for a trusted private network or encrypted VPN.
type Client struct {
	base               *url.URL
	username, password string
	http               *http.Client
}
type Message struct {
	ID    string `json:"id"`
	State string `json:"state"`
}

// submissionError carries a diagnostic code without URLs, credentials or message content.
type submissionError string

func (e submissionError) Error() string { return string(e) }

type submission struct {
	ID           string   `json:"id"`
	PhoneNumbers []string `json:"phoneNumbers"`
	TextMessage  struct {
		Text string `json:"text"`
	} `json:"textMessage"`
	ValidUntil time.Time `json:"validUntil"`
}

func New(base, username, password string) (*Client, error) {
	u, err := url.Parse(base)
	if err != nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return nil, errors.New("invalid local gateway origin")
	}
	if username == "" || password == "" || strings.Contains(username, ":") {
		return nil, errors.New("invalid gateway credentials")
	}
	// Never follow redirects or use ambient proxy configuration with gateway credentials.
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.Proxy = nil
	return &Client{base: u, username: username, password: password, http: &http.Client{Timeout: 10 * time.Second, Transport: tr, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}, nil
}

// Submit makes one attempt only. The caller must persist a stable ID before calling.
// A successful response means accepted by the gateway, not necessarily sent/delivered.
// An ambiguous error must be reconciled, never blindly retried with a fresh ID.
func (c *Client) Submit(ctx context.Context, id, phone, message string, validUntil time.Time) (Message, error) {
	if !messageID.MatchString(id) || !e164.MatchString(phone) || strings.TrimSpace(message) == "" || !validUntil.After(time.Now()) {
		return Message{}, errors.New("invalid message ID, recipient, text or expiration")
	}
	p := submission{ID: id, PhoneNumbers: []string{phone}, ValidUntil: validUntil.UTC()}
	p.TextMessage.Text = message
	body, err := json.Marshal(p)
	if err != nil {
		return Message{}, errors.New("could not encode gateway request")
	}
	u := *c.base
	u.Path = "/message"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u.String(), bytes.NewReader(body))
	if err != nil {
		return Message{}, errors.New("could not construct gateway request")
	}
	return c.readMessage(req, id)
}

// Status checks the original attempt without issuing another submission.
func (c *Client) Status(ctx context.Context, id string) (Message, error) {
	if !messageID.MatchString(id) {
		return Message{}, errors.New("invalid message ID")
	}
	u := *c.base
	u.Path = "/message/" + id
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return Message{}, errors.New("could not construct gateway status request")
	}
	return c.readMessage(req, id)
}

func (c *Client) readMessage(req *http.Request, id string) (Message, error) {
	req.SetBasicAuth(c.username, c.password)
	req.Header.Set("Content-Type", "application/json")
	res, err := c.http.Do(req)
	if err != nil {
		return Message{}, submissionError("gateway_connection_failed")
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return Message{}, submissionError(fmt.Sprintf("gateway_http_%d", res.StatusCode))
	}
	var m Message
	if err := json.NewDecoder(io.LimitReader(res.Body, 65536)).Decode(&m); err != nil || m.ID != id || m.State == "" {
		return Message{}, submissionError("gateway_invalid_response")
	}
	return m, nil
}
