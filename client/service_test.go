package client

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	showstartlog "github.com/staparx/go_showstart/log"
	"go.uber.org/zap"
)

func TestConfirmRejectsUnsuccessfulResponse(t *testing.T) {
	showstartlog.Logger = zap.NewNop()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"success":false,"state":"o-sysJava01","msg":"请求失败,请重试"}`))
	}))
	defer server.Close()

	c := &ShowStartClient{
		BashUrl: server.URL,
		client:  server.Client(),
		ClientHeaderConfig: &ClientHeaderConfig{
			Sign:  "sign",
			Token: "token",
		},
	}
	resp, err := c.Confirm(context.Background(), 308066, "ticket-1", "1")
	if resp != nil {
		t.Fatalf("response = %+v, want nil on failed confirmation", resp)
	}
	if err == nil || !strings.Contains(err.Error(), "o-sysJava01") {
		t.Fatalf("error = %v, want confirmation state", err)
	}
}

func TestConfirmUsesCurrentV2Request(t *testing.T) {
	showstartlog.Logger = zap.NewNop()
	var gotPath string
	var gotBody map[string]interface{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		if err := json.NewDecoder(r.Body).Decode(&gotBody); err != nil {
			t.Errorf("decode confirmation request: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"success":true,"state":"1","result":{"orderInfoVo":{"activityId":308066,"ticketPriceVo":{"ticketId":"ticket-1","price":8.2,"ticketType":0}}}}`))
	}))
	defer server.Close()

	c := &ShowStartClient{
		BashUrl: server.URL,
		client:  server.Client(),
		ClientHeaderConfig: &ClientHeaderConfig{
			Sign:   "sign",
			StFlpv: "st-flpv",
		},
	}
	resp, err := c.Confirm(context.Background(), 308066, "ticket-1", "1")
	if err != nil {
		t.Fatalf("Confirm() error = %v", err)
	}
	if resp == nil || resp.State != "1" {
		t.Fatalf("Confirm() response = %+v", resp)
	}
	if gotPath != "/order/wap/order/confirm/v2" {
		t.Fatalf("path = %q, want /order/wap/order/confirm/v2", gotPath)
	}
	for key, want := range map[string]string{
		"ticketId":  "ticket-1",
		"sequence":  "308066",
		"ticketNum": "1",
		"channel":   "",
		"st_flpv":   "st-flpv",
		"sign":      "sign",
		"trackPath": "",
	} {
		if got, ok := gotBody[key].(string); !ok || got != want {
			t.Fatalf("body[%q] = %#v, want %q", key, gotBody[key], want)
		}
	}
	if got, ok := gotBody["num"].(float64); !ok || got != 1 {
		t.Fatalf("body[num] = %#v, want 1", gotBody["num"])
	}
	if got, ok := gotBody["orderType"].(float64); !ok || got != 1 {
		t.Fatalf("body[orderType] = %#v, want 1", gotBody["orderType"])
	}
	for _, key := range []string{"seatIds", "seatPackCh", "seatPackFreeCh"} {
		items, ok := gotBody[key].([]interface{})
		if !ok || len(items) != 0 {
			t.Fatalf("body[%s] = %#v, want empty array", key, gotBody[key])
		}
	}
}

func TestConfirmWithOrderTypeUsesWAPAlternateType(t *testing.T) {
	showstartlog.Logger = zap.NewNop()
	var gotBody map[string]interface{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(&gotBody); err != nil {
			t.Errorf("decode confirmation request: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"success":true,"state":"1","result":{"orderInfoVo":{"ticketPriceVo":{"ticketId":"ticket-1","price":820,"ticketType":1,"alternateServiceFee":45.1}}}}`))
	}))
	defer server.Close()
	c := &ShowStartClient{
		BashUrl: server.URL,
		client:  server.Client(),
		ClientHeaderConfig: &ClientHeaderConfig{
			Sign:   "sign",
			StFlpv: "st-flpv",
		},
	}
	if _, err := c.ConfirmWithOrderType(context.Background(), 308066, "ticket-1", "1", 2); err != nil {
		t.Fatalf("ConfirmWithOrderType() error = %v", err)
	}
	if got, ok := gotBody["orderType"].(float64); !ok || got != 2 {
		t.Fatalf("body[orderType] = %#v, want 2", gotBody["orderType"])
	}
}

func TestCpListUsesCurrentRequest(t *testing.T) {
	showstartlog.Logger = zap.NewNop()
	var gotPath string
	var gotBody map[string]interface{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		if err := json.NewDecoder(r.Body).Decode(&gotBody); err != nil {
			t.Errorf("decode viewer request: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"success":true,"state":"1","result":[]}`))
	}))
	defer server.Close()

	c := &ShowStartClient{
		BashUrl: server.URL,
		client:  server.Client(),
		ClientHeaderConfig: &ClientHeaderConfig{
			Sign:   "sign",
			StFlpv: "st-flpv",
		},
	}
	if _, err := c.CpList(context.Background(), 308066, "ticket-1", 4); err != nil {
		t.Fatalf("CpList() error = %v", err)
	}
	if gotPath != "/wap/cp/list" {
		t.Fatalf("path = %q, want /wap/cp/list", gotPath)
	}
	if got, ok := gotBody["activityId"].(string); !ok || got != "308066" {
		t.Fatalf("body[activityId] = %#v, want %q", gotBody["activityId"], "308066")
	}
	if got, ok := gotBody["ticketPriceId"].(string); !ok || got != "ticket-1" {
		t.Fatalf("body[ticketPriceId] = %#v, want %q", gotBody["ticketPriceId"], "ticket-1")
	}
	if got, ok := gotBody["audienceWhitelistPolicy"].(float64); !ok || got != 4 {
		t.Fatalf("body[audienceWhitelistPolicy] = %#v, want 4", gotBody["audienceWhitelistPolicy"])
	}
	if got, ok := gotBody["source"].(float64); !ok || got != 2 {
		t.Fatalf("body[source] = %#v, want 2", gotBody["source"])
	}
}

func TestViewerListUsesAccountViewerPageEndpoint(t *testing.T) {
	showstartlog.Logger = zap.NewNop()
	var gotPath string
	var gotBody map[string]interface{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		if err := json.NewDecoder(r.Body).Decode(&gotBody); err != nil {
			t.Errorf("decode viewer page request: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"success":true,"state":"1","result":[{"id":7,"name":"莫雨汐","canBuy":1}]}`))
	}))
	defer server.Close()

	c := &ShowStartClient{
		BashUrl: server.URL,
		client:  server.Client(),
		ClientHeaderConfig: &ClientHeaderConfig{
			Sign:   "sign",
			StFlpv: "st-flpv",
		},
	}
	resp, err := c.ViewerList(context.Background(), 1)
	if err != nil {
		t.Fatalf("ViewerList() error = %v", err)
	}
	if gotPath != "/wap/cp/list" {
		t.Fatalf("path = %q, want /wap/cp/list", gotPath)
	}
	if got, ok := gotBody["pageNo"].(float64); !ok || got != 1 {
		t.Fatalf("body[pageNo] = %#v, want 1", gotBody["pageNo"])
	}
	if got, ok := gotBody["st_flpv"].(string); !ok || got != "st-flpv" {
		t.Fatalf("body[st_flpv] = %#v, want st-flpv", gotBody["st_flpv"])
	}
	if got, ok := gotBody["sign"].(string); !ok || got != "sign" {
		t.Fatalf("body[sign] = %#v, want sign", gotBody["sign"])
	}
	if resp == nil || len(resp.Result) != 1 || resp.Result[0].Name != "莫雨汐" {
		t.Fatalf("viewer response = %+v", resp)
	}
}

func TestServerClockUsesHTTPDateHeader(t *testing.T) {
	showstartlog.Logger = zap.NewNop()
	serverTime := time.Now().UTC().Add(3 * time.Second).Truncate(time.Second)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Date", serverTime.Format(http.TimeFormat))
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"success":true,"state":"1","result":[]}`))
	}))
	defer server.Close()

	c := &ShowStartClient{
		BashUrl:            server.URL,
		client:             server.Client(),
		ClientHeaderConfig: &ClientHeaderConfig{},
	}
	if _, err := c.ViewerList(context.Background(), 1); err != nil {
		t.Fatalf("ViewerList() error = %v", err)
	}
	offset := c.ServerClockOffset()
	if offset < 1500*time.Millisecond || offset > 4500*time.Millisecond {
		t.Fatalf("server clock offset = %s, want about 3s", offset)
	}
}

func TestCoreOrderJobKeyAcceptsCurrentResultShapes(t *testing.T) {
	for name, result := range map[string]interface{}{
		"object": map[string]interface{}{"orderJobKey": "job-1"},
		"scalar": "job-2",
	} {
		if got := CoreOrderJobKey(result); got == "" {
			t.Fatalf("%s result returned empty job key", name)
		}
	}
	if got := CoreOrderJobKey("pending"); got != "" {
		t.Fatalf("pending result returned job key %q", got)
	}
}

func TestAsyncOrderEndpointsUseCurrentWirePaths(t *testing.T) {
	showstartlog.Logger = zap.NewNop()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/nj/order/coreOrder":
			_, _ = w.Write([]byte(`{"success":true,"state":"1","result":{"orderJobKey":"job-1"}}`))
		case "/nj/order/getOrderResult":
			_, _ = w.Write([]byte(`{"success":true,"state":"1","result":{"orderId":"order-1"}}`))
		default:
			t.Errorf("unexpected path %q", r.URL.Path)
			_, _ = w.Write([]byte(`{"success":false,"state":"sys001","msg":"unexpected path"}`))
		}
	}))
	defer server.Close()

	c := &ShowStartClient{
		BashUrl: server.URL,
		client:  server.Client(),
		ClientHeaderConfig: &ClientHeaderConfig{
			Sign:  "sign",
			Token: "01234567890123456789012345678901",
		},
	}
	core, err := c.CoreOrder(context.Background(), "core-1")
	if err != nil {
		t.Fatalf("CoreOrder() error = %v", err)
	}
	if got := CoreOrderJobKey(core.Result); got != "job-1" {
		t.Fatalf("core order job key = %q, want job-1", got)
	}
	result, err := c.GetOrderResult(context.Background(), "job-1")
	if err != nil {
		t.Fatalf("GetOrderResult() error = %v", err)
	}
	if result.Result.OrderID != "order-1" {
		t.Fatalf("order id = %q, want order-1", result.Result.OrderID)
	}
}
