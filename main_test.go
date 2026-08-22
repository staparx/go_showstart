package main

import (
	"context"
	"testing"
	"time"

	showstartlog "github.com/staparx/go_showstart/log"
	"go.uber.org/zap"
)

func TestHoldProcessWaitsUntilContextCancellation(t *testing.T) {
	showstartlog.Logger = zap.NewNop()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		holdProcess(ctx)
		close(done)
	}()

	select {
	case <-done:
		t.Fatal("holdProcess returned before cancellation")
	case <-time.After(20 * time.Millisecond):
	}

	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("holdProcess did not return after cancellation")
	}
}
