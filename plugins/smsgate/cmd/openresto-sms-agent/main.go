package main

import (
	"context"
	"encoding/json"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	_ "time/tzdata"

	smsgate "openresto-smsgate-starter"
)

func secret(path string) string {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 {
		log.Fatal("secret must be a private regular file (0600)")
	}
	b, err := os.ReadFile(path)
	if err != nil || len(b) > 4096 {
		log.Fatal("cannot read secret")
	}
	return strings.TrimSpace(string(b))
}

func main() {
	if len(os.Args) != 2 {
		log.Fatal("usage: openresto-sms-agent config.json")
	}
	b, err := os.ReadFile(os.Args[1])
	if err != nil {
		log.Fatal("cannot read config")
	}
	var cfg smsgate.Config
	if json.Unmarshal(b, &cfg) != nil {
		log.Fatal("invalid config")
	}
	if dir := os.Getenv("CREDENTIALS_DIRECTORY"); dir != "" {
		cfg.TokenFile = filepath.Join(dir, "token")
		cfg.PasswordFile = filepath.Join(dir, "password")
	}
	a, err := smsgate.NewAgent(cfg, secret(cfg.TokenFile), secret(cfg.PasswordFile))
	if err != nil {
		log.Fatal(err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	delay := 5 * time.Second
	for ctx.Err() == nil {
		if err := a.Tick(ctx); err != nil {
			if ctx.Err() != nil {
				return
			}
			log.Printf("poll: %v", err)
			delay *= 2
			if delay > 60*time.Second {
				delay = 60 * time.Second
			}
		} else {
			delay = 5 * time.Second
		}
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}
