package main

import (
	"context"
	"encoding/json"
	"sync/atomic"
	"testing"
	"time"

	"github.com/staparx/go_showstart/client"
	"github.com/staparx/go_showstart/config"
	"github.com/staparx/go_showstart/log"
	"go.uber.org/zap"
)

type stubShowStartClient struct {
	client.ShowStartIface
	orderResp      *client.OrderResp
	getOrderResp   *client.GetOrderResultResp
	orderCalls     atomic.Int32
	getResultCalls atomic.Int32
}

func (s *stubShowStartClient) Order(ctx context.Context, req *client.OrderReq) (*client.OrderResp, error) {
	s.orderCalls.Add(1)
	return s.orderResp, nil
}

func (s *stubShowStartClient) GetOrderResult(ctx context.Context, orderJobKey string) (*client.GetOrderResultResp, error) {
	s.getResultCalls.Add(1)
	return s.getOrderResp, nil
}

func TestGoOrderDirectSuccessWithoutOrderJobKey(t *testing.T) {
	log.Logger = zap.NewNop()
	orderJobKeyAcquiredLock.Lock()
	orderJobKeyAcquired = false
	orderJobKeyAcquiredLock.Unlock()
	t.Cleanup(func() {
		orderJobKeyAcquiredLock.Lock()
		orderJobKeyAcquired = false
		orderJobKeyAcquiredLock.Unlock()
	})

	raw := []byte(`{"traceId":"CXo74S53CllfQZtjY26OWTP2Cq0pSn7U1765327421688","result":{"cost":17,"orderSn":"xdyc1104627134921429","orderId":"37146615"},"state":"1","success":true}`)
	var resp client.OrderResp
	if err := json.Unmarshal(raw, &resp); err != nil {
		t.Fatalf("unmarshal order response: %v", err)
	}

	stub := &stubShowStartClient{orderResp: &resp}
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()

	cfg := &config.Config{
		System: &config.System{
			MinInterval: 10,
			MaxInterval: 10,
		},
	}
	want := &OrderDetail{ActivityName: "test", TicketID: "t1"}

	done := make(chan struct{})
	go func() {
		defer close(done)
		GoOrder(ctx, 0, stub, &client.OrderReq{}, cfg, want)
	}()

	select {
	case got := <-channel:
		if got != want {
			t.Fatalf("received unexpected order detail: %#v", got)
		}
	case <-ctx.Done():
		t.Fatalf("GoOrder did not complete on direct order success (Order calls=%d)", stub.orderCalls.Load())
	}

	<-done

	if calls := stub.orderCalls.Load(); calls != 1 {
		t.Fatalf("expected Order to be called once, got %d", calls)
	}
	if calls := stub.getResultCalls.Load(); calls != 0 {
		t.Fatalf("expected GetOrderResult not to be called, got %d", calls)
	}
}

func TestGoOrderWithOrderJobKeyStillPollsResult(t *testing.T) {
	log.Logger = zap.NewNop()
	orderJobKeyAcquiredLock.Lock()
	orderJobKeyAcquired = false
	orderJobKeyAcquiredLock.Unlock()
	t.Cleanup(func() {
		orderJobKeyAcquiredLock.Lock()
		orderJobKeyAcquired = false
		orderJobKeyAcquiredLock.Unlock()
	})

	orderResp := &client.OrderResp{}
	orderResp.Result.OrderJobKey = "job-123"
	getResp := &client.GetOrderResultResp{}
	getResp.Result.OrderSn = "sn-123"
	getResp.Result.OrderID = "id-123"

	stub := &stubShowStartClient{
		orderResp:    orderResp,
		getOrderResp: getResp,
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	cfg := &config.Config{
		System: &config.System{
			MinInterval: 10,
			MaxInterval: 10,
		},
	}
	want := &OrderDetail{ActivityName: "async-test", TicketID: "t2"}

	done := make(chan struct{})
	go func() {
		defer close(done)
		GoOrder(ctx, 0, stub, &client.OrderReq{}, cfg, want)
	}()

	select {
	case got := <-channel:
		if got != want {
			t.Fatalf("received unexpected order detail: %#v", got)
		}
	case <-ctx.Done():
		t.Fatalf("GoOrder did not complete with orderJobKey")
	}

	<-done

	if calls := stub.orderCalls.Load(); calls != 1 {
		t.Fatalf("expected Order to be called once, got %d", calls)
	}
	if calls := stub.getResultCalls.Load(); calls < 1 {
		t.Fatalf("expected GetOrderResult to be called at least once, got %d", calls)
	}
}
