package smsgate

import (
	"os"
	"path/filepath"
	"strings"
	"time"
)

const journalRetention = 7 * 24 * time.Hour

// A delivery expires after 15 minutes and explicit replays never send.
// Keep the original marker much longer to cover redelivery and clock skew.
func pruneJournal(dir string, now time.Time) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		ref, suffix, ok := strings.Cut(entry.Name(), ".")
		if !ok || !deliveryPattern.MatchString(ref) || (suffix != "attempt" && suffix != "result") {
			continue
		}
		info, err := entry.Info()
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() || !info.ModTime().Before(now.Add(-journalRetention)) {
			continue
		}
		if err := os.Remove(filepath.Join(dir, entry.Name())); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}
