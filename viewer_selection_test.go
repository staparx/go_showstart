package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/staparx/go_showstart/client"
)

func TestViewerSelectionUsesConfiguredViewerAsDefault(t *testing.T) {
	viewers := []client.ViewerInfo{
		{ID: 1, Name: "莫雨汐", CanBuy: 1, IsSelf: 1, ShowDocumentNumber: "450************010"},
		{ID: 2, Name: "备用观演人", CanBuy: 1},
	}
	var output bytes.Buffer
	selected, err := selectViewerFromReader(strings.NewReader("\n"), &output, viewers, []string{"备用观演人"})
	if err != nil {
		t.Fatal(err)
	}
	if selected.ID != 2 {
		t.Fatalf("selected viewer = %+v, want id 2", selected)
	}
}

func TestViewerSelectionAcceptsExplicitChoice(t *testing.T) {
	viewers := []client.ViewerInfo{{ID: 1, Name: "甲"}, {ID: 2, Name: "乙"}}
	selected, err := selectViewerFromReader(strings.NewReader("2\n"), &bytes.Buffer{}, viewers, nil)
	if err != nil {
		t.Fatal(err)
	}
	if selected.Name != "乙" {
		t.Fatalf("selected viewer = %+v, want 乙", selected)
	}
}
