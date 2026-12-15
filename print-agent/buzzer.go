package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"time"
)

// This pulse also drives the DK output. Enable only with a physically empty DK
// connector on the verified printer. The settings query checks the software
// mode, not the cable. This path runs after the durable print result and its ACK.
func (a *agent) buzz(ctx context.Context, address string) error {
	_, port, err := net.SplitHostPort(address)
	if err != nil || port != "9100" {
		return errors.New("Raw printer port 9100 required")
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	conn, err := a.dial(ctx, "tcp", address)
	if err != nil {
		return errors.New("Printer connection unavailable")
	}
	defer conn.Close()
	deadline, _ := ctx.Deadline()
	if err := conn.SetDeadline(deadline); err != nil {
		return errors.New("Printer deadline unavailable")
	}

	query := []byte{0x1d, 0x28, 0x45, 0x02, 0x00, 0x06, 0x77}
	if n, err := conn.Write(query); err != nil || n != len(query) {
		return errors.New("could not query printer buzzer setting")
	}
	expected := []byte("7'119\x1f0\x00")
	reply := make([]byte, len(expected))
	if _, err := io.ReadFull(conn, reply); err != nil || !bytes.Equal(reply, expected) {
		return errors.New("external buzzer setting is not verified off")
	}

	pulse := []byte{0x1b, 0x70, 0x01, 0x32, 0xc8}
	if err := sendBuzzerPulse(ctx, conn, pulse); err != nil {
		return err
	}
	timer := time.NewTimer(650 * time.Millisecond)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return sendBuzzerPulse(ctx, conn, pulse)
	}
}

func sendBuzzerPulse(ctx context.Context, conn net.Conn, pulse []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if n, err := conn.Write(pulse); err != nil || n != len(pulse) {
		return errors.New("Printer pulse write incomplete")
	}
	return nil
}
