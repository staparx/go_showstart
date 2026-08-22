package config

import "testing"

func TestValidateDefaultsToInteractiveTicketSelection(t *testing.T) {
	cfg := &Config{
		System:    &System{Mode: "order"},
		Showstart: &Showstart{},
		Ticket:    &Ticket{},
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate() error = %v", err)
	}
	if cfg.Ticket.SelectionMode != "interactive" {
		t.Fatalf("selection mode = %q, want interactive", cfg.Ticket.SelectionMode)
	}
}

func TestValidateConfiguredModeRequiresTicketList(t *testing.T) {
	cfg := &Config{
		System:    &System{Mode: "order"},
		Showstart: &Showstart{},
		Ticket:    &Ticket{SelectionMode: "configured"},
	}
	if err := cfg.Validate(); err == nil {
		t.Fatal("configured mode without list should fail")
	}
}
