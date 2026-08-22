package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/staparx/go_showstart/client"
)

func TestChooseTicketRequiresIdentityForDuplicatePrice(t *testing.T) {
	price := client.TicketPrice{
		Price: "8.20",
		TicketList: []*client.TicketInfo{
			{TicketID: "ticket-a", TicketType: "normal"},
			{TicketID: "ticket-b", TicketType: "vip"},
		},
	}
	if _, err := chooseTicket(price, "", ""); err == nil {
		t.Fatal("duplicate price should require ticket identity")
	}
	selected, err := chooseTicket(price, "ticket-b", "")
	if err != nil {
		t.Fatal(err)
	}
	if selected.TicketID != "ticket-b" {
		t.Fatalf("selected ticket = %+v", selected)
	}
}

func TestChooseTicketAcceptsSingleRecord(t *testing.T) {
	selected, err := chooseTicket(client.TicketPrice{
		Price:      "8.20",
		TicketList: []*client.TicketInfo{{TicketID: "ticket-a"}},
	}, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if selected.TicketID != "ticket-a" {
		t.Fatalf("selected ticket = %+v", selected)
	}
}

func TestSamePriceNormalizesDisplayFormatting(t *testing.T) {
	if !samePrice("8.2", "8.20") {
		t.Fatal("8.2 and 8.20 should match")
	}
	if samePrice("8.2", "82") {
		t.Fatal("8.2 and 82 should not match")
	}
}

func TestInteractiveTicketDefaultsToMostExpensiveTargetableTicket(t *testing.T) {
	choices := []ticketChoice{
		{
			session: &client.ActivityTicket{SessionName: "场次A"},
			price:   client.TicketPrice{Price: "188"},
			ticket:  &client.TicketInfo{TicketID: "cheap", SaleStatus: 1},
		},
		{
			session: &client.ActivityTicket{SessionName: "场次B"},
			price:   client.TicketPrice{Price: "388"},
			ticket:  &client.TicketInfo{TicketID: "expensive", SaleStatus: 1},
		},
	}
	var output bytes.Buffer
	selected, err := selectTicketFromReader(strings.NewReader("\n"), &output, "活动", choices)
	if err != nil {
		t.Fatal(err)
	}
	if selected.ticket.TicketID != "expensive" {
		t.Fatalf("selected ticket = %s, want expensive", selected.ticket.TicketID)
	}
}

func TestInteractiveTicketDoesNotPreferWAPAlternateOverDirectPurchase(t *testing.T) {
	choices := []ticketChoice{
		{session: &client.ActivityTicket{SessionName: "场次"}, price: client.TicketPrice{Price: "820"}, ticket: &client.TicketInfo{TicketID: "alternate", SaleStatus: 13}},
		{session: &client.ActivityTicket{SessionName: "场次"}, price: client.TicketPrice{Price: "288"}, ticket: &client.TicketInfo{TicketID: "direct", SaleStatus: 1}},
	}
	selected, err := selectTicketFromReader(strings.NewReader("\n"), &bytes.Buffer{}, "活动", choices)
	if err != nil {
		t.Fatal(err)
	}
	if selected.ticket.TicketID != "direct" {
		t.Fatalf("selected ticket = %s, want direct", selected.ticket.TicketID)
	}
}

func TestInteractiveTicketAcceptsExplicitChoice(t *testing.T) {
	choices := []ticketChoice{
		{session: &client.ActivityTicket{SessionName: "场次"}, price: client.TicketPrice{Price: "188"}, ticket: &client.TicketInfo{TicketID: "a", SaleStatus: 1}},
		{session: &client.ActivityTicket{SessionName: "场次"}, price: client.TicketPrice{Price: "388"}, ticket: &client.TicketInfo{TicketID: "b", SaleStatus: 1}},
	}
	selected, err := selectTicketFromReader(strings.NewReader("1\n"), &bytes.Buffer{}, "活动", choices)
	if err != nil {
		t.Fatal(err)
	}
	if selected.ticket.TicketID != "a" {
		t.Fatalf("selected ticket = %s, want a", selected.ticket.TicketID)
	}
}
