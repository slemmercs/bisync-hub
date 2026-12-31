package security

import (
	"errors"
	"strings"
	"testing"
	"time"
)

type failingReader struct{}

func (failingReader) Read([]byte) (int, error) {
	return 0, errors.New("entropy unavailable")
}

func TestTicketManager_CreateTicketWithTTLErr_FailsClosedOnRandError(t *testing.T) {
	tm := NewTicketManager(time.Minute)
	tm.randReader = failingReader{}

	ticket, err := tm.CreateTicketWithTTLErr("resync", "prof-1", nil, time.Minute)
	if err == nil {
		t.Fatalf("expected error on crypto/rand failure, got nil")
	}
	if !strings.Contains(err.Error(), "crypto/rand failure") {
		t.Fatalf("unexpected error: %v", err)
	}
	if ticket.ID != "" {
		t.Fatalf("expected empty ticket on failure, got %+v", ticket)
	}
	if len(tm.tickets) != 0 {
		t.Fatalf("expected no stored ticket on failure, got %d", len(tm.tickets))
	}
}

func TestTicketManager_CreateTicketErr(t *testing.T) {
	tm := NewTicketManager(time.Minute)

	// Success path
	ticket, err := tm.CreateTicketErr("purge", "local:dir", map[string]string{"k": "v"})
	if err != nil {
		t.Fatalf("expected nil error on healthy randReader, got %v", err)
	}
	if ticket.ID == "" || ticket.Action != "purge" || ticket.Target != "local:dir" {
		t.Fatalf("unexpected ticket: %+v", ticket)
	}

	// Failure path
	tm.randReader = failingReader{}
	if _, err := tm.CreateTicketErr("purge", "local:dir", nil); err == nil {
		t.Fatal("expected error from CreateTicketErr when randReader fails")
	}
}
