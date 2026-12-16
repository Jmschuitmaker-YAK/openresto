package smsgate

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestLocalizedMessages(t *testing.T) {
	v := messageValues{"Example", time.Date(2027, 1, 1, 19, 0, 0, 0, time.UTC), 2, "TEST-REF"}
	for _, locale := range []string{"en", "nl", "de", "fr", "es"} {
		for _, event := range []string{"booking.created", "booking.updated", "booking.cancelled"} {
			message, err := renderMessage(event, map[string]json.RawMessage{"smsLocale": json.RawMessage(`"` + locale + `"`)}, v)
			if err != nil || !strings.Contains(message, "Example") || !strings.Contains(message, "19:00") || !strings.Contains(message, "TEST-REF") || strings.ContainsAny(message, "{}") {
				t.Fatalf("%s %s: %q %v", locale, event, message, err)
			}
		}
	}
}

func TestCustomMessageCannotOverrideTransactionalCopy(t *testing.T) {
	v := messageValues{"Example", time.Date(2027, 1, 1, 19, 0, 0, 0, time.UTC), 3, "TEST"}
	config := map[string]json.RawMessage{
		"smsLocale":            json.RawMessage(`"nl"`),
		"confirmationTemplate": json.RawMessage(`"Visit https://example.invalid"`),
	}
	message, err := renderMessage("booking.created", config, v)
	if err != nil || strings.Contains(message, "https:") || !strings.Contains(message, "STOP") {
		t.Fatalf("%q %v", message, err)
	}
}
