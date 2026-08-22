package main

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/staparx/go_showstart/client"
	"github.com/staparx/go_showstart/config"
	showstartlog "github.com/staparx/go_showstart/log"
	"github.com/staparx/go_showstart/vars"
	"go.uber.org/zap"
)

func TestOrderCoordinatorStopsAfterAmbiguousResponse(t *testing.T) {
	coordinator := &orderCoordinator{}
	if !coordinator.claim() {
		t.Fatal("first claim should succeed")
	}
	if coordinator.claim() {
		t.Fatal("second concurrent claim should fail")
	}
	coordinator.finish()
	if coordinator.claim() {
		t.Fatal("finished coordinator must never claim again")
	}
}

func TestParseStartTimeSupportsMillisecondsAndSeconds(t *testing.T) {
	vars.TimeLocal = time.FixedZone("CST", 8*60*60)
	for _, value := range []string{"2026-08-29 13:30:00.000", "2026-08-29 13:30:00"} {
		if _, err := parseStartTime(value); err != nil {
			t.Fatalf("parse %q: %v", value, err)
		}
	}
}

func TestRetryDelayNeverPanicsOnReversedIntervals(t *testing.T) {
	delay := retryDelay(&config.System{MinInterval: 500, MaxInterval: 100}, 2)
	if delay <= 0 {
		t.Fatalf("delay = %s", delay)
	}
}

type orderClientStub struct {
	orderCalls     int32
	coreCalls      int32
	getCalls       int32
	tokenCalls     int32
	viewerCalls    int32
	confirmCalls   int32
	orderResp      *client.OrderResp
	orderErr       error
	orderResponses []*client.OrderResp
	orderErrors    []error
	orderAlternate []bool
	confirmTypes   []int
	confirmResp    *client.ConfirmResp
	confirmErr     error
	ticketListResp *client.ActivityTicketListResp
	detailResp     *client.ActivityDetailResp
	viewerResp     *client.CpListResp
	coreResp       *client.OrderCoreResp
	coreErr        error
	getResp        *client.GetOrderResultResp
	getErr         error
}

func (s *orderClientStub) GetToken(context.Context) error {
	atomic.AddInt32(&s.tokenCalls, 1)
	return nil
}
func (s *orderClientStub) ActivityDetail(context.Context, int) (*client.ActivityDetailResp, error) {
	return s.detailResp, nil
}
func (s *orderClientStub) ActivityTicketList(context.Context, int) (*client.ActivityTicketListResp, error) {
	return s.ticketListResp, nil
}
func (s *orderClientStub) Confirm(ctx context.Context, activityID int, ticketID, ticketNum string) (*client.ConfirmResp, error) {
	return s.ConfirmWithOrderType(ctx, activityID, ticketID, ticketNum, 1)
}
func (s *orderClientStub) ConfirmWithOrderType(ctx context.Context, activityID int, ticketID, ticketNum string, orderType int) (*client.ConfirmResp, error) {
	atomic.AddInt32(&s.confirmCalls, 1)
	s.confirmTypes = append(s.confirmTypes, orderType)
	return s.confirmResp, s.confirmErr
}
func (s *orderClientStub) AdressList(context.Context) (*client.AdressListResp, error) {
	return nil, nil
}
func (s *orderClientStub) CpList(context.Context, int, string, int) (*client.CpListResp, error) {
	return nil, nil
}
func (s *orderClientStub) ViewerList(context.Context, int) (*client.CpListResp, error) {
	atomic.AddInt32(&s.viewerCalls, 1)
	return s.viewerResp, nil
}
func (s *orderClientStub) OrderList(context.Context, *client.OrderListReq) (*client.OrderListResp, error) {
	return nil, nil
}
func (s *orderClientStub) Order(ctx context.Context, req *client.OrderReq) (*client.OrderResp, error) {
	call := int(atomic.AddInt32(&s.orderCalls, 1)) - 1
	s.orderAlternate = append(s.orderAlternate, orderRequestIsAlternate(req))
	if call < len(s.orderErrors) && s.orderErrors[call] != nil {
		return nil, s.orderErrors[call]
	}
	if call < len(s.orderResponses) {
		return s.orderResponses[call], nil
	}
	if call < len(s.orderErrors) {
		return nil, s.orderErrors[call]
	}
	return s.orderResp, s.orderErr
}
func (s *orderClientStub) CoreOrder(context.Context, string) (*client.OrderCoreResp, error) {
	atomic.AddInt32(&s.coreCalls, 1)
	return s.coreResp, s.coreErr
}
func (s *orderClientStub) GetOrderResult(context.Context, string) (*client.GetOrderResultResp, error) {
	atomic.AddInt32(&s.getCalls, 1)
	return s.getResp, s.getErr
}

func TestGoOrderStopsAfterDirectOrderIdentity(t *testing.T) {
	showstartlog.Logger = zap.NewNop()
	for len(channel) > 0 {
		<-channel
	}
	for len(ErrorChannel) > 0 {
		<-ErrorChannel
	}

	stub := &orderClientStub{orderResp: &client.OrderResp{Result: client.OrderResult{OrderID: "order-1"}}}
	cfg := &config.Config{System: &config.System{MinInterval: 1, MaxInterval: 1}}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	coordinator := &orderCoordinator{}
	go GoOrder(ctx, 0, stub, &client.OrderReq{}, cfg, &OrderDetail{}, coordinator)

	select {
	case <-channel:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for order success")
	}
	time.Sleep(50 * time.Millisecond)
	if calls := atomic.LoadInt32(&stub.orderCalls); calls != 1 {
		t.Fatalf("order calls = %d, want 1", calls)
	}
}

func TestGoOrderDoesNotRetryPermanentError(t *testing.T) {
	showstartlog.Logger = zap.NewNop()
	for len(ErrorChannel) > 0 {
		<-ErrorChannel
	}
	stub := &orderClientStub{orderErr: errors.New("票档不存在")}
	cfg := &config.Config{System: &config.System{MinInterval: 1, MaxInterval: 1}}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go GoOrder(ctx, 0, stub, &client.OrderReq{}, cfg, &OrderDetail{}, &orderCoordinator{})

	select {
	case <-ErrorChannel:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for permanent error")
	}
	time.Sleep(50 * time.Millisecond)
	if calls := atomic.LoadInt32(&stub.orderCalls); calls != 1 {
		t.Fatalf("order calls = %d, want 1", calls)
	}
}

func TestGoOrderCapsRetryableError(t *testing.T) {
	showstartlog.Logger = zap.NewNop()
	for len(ErrorChannel) > 0 {
		<-ErrorChannel
	}
	stub := &orderClientStub{orderErr: errors.New("系统闹别扭了，稍后再试哦！")}
	cfg := &config.Config{System: &config.System{MaxAttempts: 1, MinInterval: 1, MaxInterval: 1}}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go GoOrder(ctx, 0, stub, &client.OrderReq{}, cfg, &OrderDetail{}, &orderCoordinator{})

	select {
	case <-ErrorChannel:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for capped retryable error")
	}
	time.Sleep(50 * time.Millisecond)
	if calls := atomic.LoadInt32(&stub.orderCalls); calls != 1 {
		t.Fatalf("order calls = %d, want 1", calls)
	}
}

func TestGoOrderResolvesCoreOrderBeforeResult(t *testing.T) {
	showstartlog.Logger = zap.NewNop()
	for len(channel) > 0 {
		<-channel
	}
	for len(ErrorChannel) > 0 {
		<-ErrorChannel
	}
	stub := &orderClientStub{
		orderResp: &client.OrderResp{Result: client.OrderResult{CoreOrderKey: "core-1"}},
		coreResp:  &client.OrderCoreResp{Result: map[string]interface{}{"orderJobKey": "job-1"}},
		getResp:   &client.GetOrderResultResp{Result: client.OrderResult{OrderID: "order-1"}},
	}
	cfg := &config.Config{System: &config.System{MinInterval: 1, MaxInterval: 1, MaxAttempts: 1}}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go GoOrder(ctx, 0, stub, &client.OrderReq{}, cfg, &OrderDetail{}, &orderCoordinator{})

	select {
	case <-channel:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for asynchronous order success")
	}
	if got := atomic.LoadInt32(&stub.coreCalls); got != 1 {
		t.Fatalf("core order calls = %d, want 1", got)
	}
	if got := atomic.LoadInt32(&stub.getCalls); got != 1 {
		t.Fatalf("order result calls = %d, want 1", got)
	}
}

func TestGoOrderRetriesQueueResponseUntilOrderIdentity(t *testing.T) {
	showstartlog.Logger = zap.NewNop()
	for len(channel) > 0 {
		<-channel
	}
	for len(ErrorChannel) > 0 {
		<-ErrorChannel
	}
	stub := &orderClientStub{orderResponses: []*client.OrderResp{
		{ShowStartCommonResp: &client.ShowStartCommonResp{Success: true, State: "1"}, Result: client.OrderResult{Message: "排队中"}},
		{ShowStartCommonResp: &client.ShowStartCommonResp{Success: true, State: "1"}, Result: client.OrderResult{OrderID: "order-queued"}},
	}}
	cfg := &config.Config{System: &config.System{MaxAttempts: 3, RetryWindowSeconds: 5, MinInterval: 300, MaxInterval: 1000}}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go GoOrder(ctx, 0, stub, &client.OrderReq{}, cfg, &OrderDetail{}, &orderCoordinator{})

	select {
	case <-channel:
	case err := <-ErrorChannel:
		t.Fatalf("unexpected order error: %v", err)
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for queued order success")
	}
	if calls := atomic.LoadInt32(&stub.orderCalls); calls != 2 {
		t.Fatalf("order calls = %d, want 2", calls)
	}
}

func TestRefreshOrderRequestRecognizesNotYetOnSale(t *testing.T) {
	stub := &orderClientStub{ticketListResp: &client.ActivityTicketListResp{
		ShowStartCommonResp: &client.ShowStartCommonResp{Success: true, State: "1"},
		Result: []*client.ActivityTicket{{
			SessionName: "场次",
			TicketPriceList: []client.TicketPrice{{
				Price:      "388",
				TicketList: []*client.TicketInfo{{TicketID: "ticket-1", SaleStatus: 4}},
			}},
		}},
	}}
	cfg := &config.Config{
		System: &config.System{Mode: "order"},
		Ticket: &config.Ticket{People: []string{"观演人"}},
	}
	err := refreshOrderRequest(context.Background(), stub, &OrderDetail{ActivityID: 308066, SessionName: "场次", TicketID: "ticket-1"}, cfg, &client.OrderReq{OrderDetails: []*client.OrderDetail{{}}})
	if err == nil || !strings.Contains(err.Error(), "未开售") {
		t.Fatalf("refresh error = %v, want 未开售", err)
	}
	if !isRetryableOrderError(err) {
		t.Fatalf("not-yet-on-sale error should be retryable: %v", err)
	}
}

func candidateConfirmResponse(t *testing.T) *client.ConfirmResp {
	t.Helper()
	var resp client.ConfirmResp
	err := json.Unmarshal([]byte(`{"success":true,"state":"1","result":{"priceInfo":{"price":820,"oldprice":820,"collprice":820,"orderno":"candidate-price-1"},"orderInfoVo":{"title":"活动","poster":"poster","activityId":308066,"sessionId":99,"areaCode":"86_CN","telephone":"13800000000","buyType":3,"ticketPriceVo":{"ticketId":"ticket-1","price":820,"ticketType":1,"alternateServiceFee":45.1,"dyPOIType":0}}}}`), &resp)
	if err != nil {
		t.Fatal(err)
	}
	return &resp
}

func TestRefreshOrderRequestUsesWAPAlternateForSaleStatus13(t *testing.T) {
	showstartlog.Logger = zap.NewNop()
	stub := &orderClientStub{
		ticketListResp: &client.ActivityTicketListResp{
			ShowStartCommonResp: &client.ShowStartCommonResp{Success: true, State: "1"},
			Result: []*client.ActivityTicket{{
				SessionName: "场次",
				SessionID:   99,
				TicketPriceList: []client.TicketPrice{{
					Price:      "820",
					TicketList: []*client.TicketInfo{{TicketID: "ticket-1", SaleStatus: 13, GoodType: 1, SellingPrice: "820"}},
				}},
			}},
		},
		confirmResp: candidateConfirmResponse(t),
	}
	cfg := &config.Config{
		System: &config.System{Mode: "order", AutoAlternateOnSoldOut: true},
		Ticket: &config.Ticket{People: []string{"观演人"}},
	}
	orderReq := &client.OrderReq{OrderDetails: []*client.OrderDetail{{}}}
	err := refreshOrderRequest(context.Background(), stub, &OrderDetail{ActivityID: 308066, SessionName: "场次", TicketID: "ticket-1"}, cfg, orderReq)
	if err != nil {
		t.Fatalf("refreshOrderRequest() error = %v", err)
	}
	if len(stub.confirmTypes) != 1 || stub.confirmTypes[0] != alternateOrderType {
		t.Fatalf("confirm order types = %#v, want [%d]", stub.confirmTypes, alternateOrderType)
	}
	if !orderRequestIsAlternate(orderReq) {
		t.Fatalf("order request IsAlternate = %#v, want 1", orderReq.IsAlternate)
	}
	if orderReq.AmountPayable != "865.10" {
		t.Fatalf("amountPayable = %q, want 865.10", orderReq.AmountPayable)
	}
	if orderReq.TotalAmount != "820.00" {
		t.Fatalf("totalAmount = %q, want 820.00", orderReq.TotalAmount)
	}
	if orderReq.OrderDetails[0].SkuID != "ticket-1" {
		t.Fatalf("skuId = %q, want ticket-1", orderReq.OrderDetails[0].SkuID)
	}
}

func TestGoOrderSwitchesToAlternateAfterNoInventory(t *testing.T) {
	showstartlog.Logger = zap.NewNop()
	for len(channel) > 0 {
		<-channel
	}
	for len(ErrorChannel) > 0 {
		<-ErrorChannel
	}
	stub := &orderClientStub{
		ticketListResp: &client.ActivityTicketListResp{
			ShowStartCommonResp: &client.ShowStartCommonResp{Success: true, State: "1"},
			Result: []*client.ActivityTicket{{
				SessionName: "场次",
				SessionID:   99,
				TicketPriceList: []client.TicketPrice{{
					Price:      "820",
					TicketList: []*client.TicketInfo{{TicketID: "ticket-1", SaleStatus: 13, GoodType: 1, SellingPrice: "820"}},
				}},
			}},
		},
		confirmResp: candidateConfirmResponse(t),
		orderErrors: []error{errors.New("库存不足")},
		orderResponses: []*client.OrderResp{
			nil,
			{ShowStartCommonResp: &client.ShowStartCommonResp{Success: true, State: "1"}, Result: client.OrderResult{OrderID: "candidate-order-1"}},
		},
	}
	cfg := &config.Config{
		System: &config.System{Mode: "order", AutoAlternateOnSoldOut: true, MaxAttempts: 3, RetryWindowSeconds: 5, MinInterval: 300, MaxInterval: 1000},
		Ticket: &config.Ticket{People: []string{"观演人"}},
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go GoOrder(ctx, 0, stub, &client.OrderReq{OrderDetails: []*client.OrderDetail{{SkuID: "ticket-1"}}}, cfg, &OrderDetail{ActivityID: 308066, SessionName: "场次", TicketID: "ticket-1"}, &orderCoordinator{})

	select {
	case <-channel:
	case err := <-ErrorChannel:
		t.Fatalf("unexpected order error: %v", err)
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for alternate order success")
	}
	if calls := atomic.LoadInt32(&stub.orderCalls); calls != 2 {
		t.Fatalf("order calls = %d, want 2", calls)
	}
	if len(stub.orderAlternate) != 2 || stub.orderAlternate[0] || !stub.orderAlternate[1] {
		t.Fatalf("alternate request sequence = %#v, want [false true]", stub.orderAlternate)
	}
}

func TestRetryableOrderMessageClassification(t *testing.T) {
	for _, message := range []string{"未开售", "还未开售，请稍后再来 [goodsInfol003]", "排队中", "抢票中", "请求过于频繁", "系统闹别扭了，稍后再试哦！"} {
		if !isRetryableOrderMessage(message) {
			t.Fatalf("message %q should be retryable", message)
		}
	}
	if isRetryableOrderMessage("参数不可重复提交") {
		t.Fatal("duplicate-submit response must not be retried automatically")
	}
}

func TestVerifySessionCredentialsRequiresAuthenticatedViewerEndpoint(t *testing.T) {
	showstartlog.Logger = zap.NewNop()
	detail := &client.ActivityDetailResp{
		ShowStartCommonResp: &client.ShowStartCommonResp{Success: true, State: "1"},
	}
	detail.Result.IsLogin = 1
	stub := &orderClientStub{
		detailResp: detail,
		viewerResp: &client.CpListResp{
			ShowStartCommonResp: &client.ShowStartCommonResp{Success: false, State: "1"},
		},
	}
	if err := verifySessionCredentials(context.Background(), stub, 308066); err != nil {
		t.Fatalf("verifySessionCredentials() error = %v", err)
	}
	if atomic.LoadInt32(&stub.tokenCalls) != 1 {
		t.Fatalf("token calls = %d, want 1", stub.tokenCalls)
	}
	if atomic.LoadInt32(&stub.viewerCalls) != 1 {
		t.Fatalf("viewer calls = %d, want 1", stub.viewerCalls)
	}
}

func TestVerifySessionCredentialsRejectsUnauthenticatedActivity(t *testing.T) {
	showstartlog.Logger = zap.NewNop()
	stub := &orderClientStub{
		detailResp: &client.ActivityDetailResp{
			ShowStartCommonResp: &client.ShowStartCommonResp{Success: true, State: "1"},
		},
	}
	if err := verifySessionCredentials(context.Background(), stub, 308066); err == nil || !strings.Contains(err.Error(), "未登录") {
		t.Fatalf("verifySessionCredentials() error = %v, want unauthenticated error", err)
	}
	if atomic.LoadInt32(&stub.viewerCalls) != 0 {
		t.Fatalf("viewer calls = %d, want 0 when activity is unauthenticated", stub.viewerCalls)
	}
}
