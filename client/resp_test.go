package client

import (
	"encoding/json"
	"testing"
)

func TestOrderRespAcceptsDifferentResultShapes(t *testing.T) {
	cases := []struct {
		name      string
		body      string
		jobKey    string
		orderID   string
		orderSn   string
		wantNoErr bool
	}{
		{
			name:      "job key object",
			body:      `{"success":true,"state":"1","result":{"orderJobKey":"job-1","coreOrderKey":"core-1"}}`,
			jobKey:    "job-1",
			wantNoErr: true,
		},
		{
			name:      "scalar result",
			body:      `{"success":true,"state":"1","result":1}`,
			wantNoErr: true,
		},
		{
			name:      "order identity object",
			body:      `{"success":true,"state":"1","result":{"orderSn":"SN-1","orderId":12345}}`,
			orderID:   "12345",
			orderSn:   "SN-1",
			wantNoErr: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var resp OrderResp
			if err := json.Unmarshal([]byte(tc.body), &resp); (err != nil) != !tc.wantNoErr {
				t.Fatalf("unmarshal error = %v", err)
			}
			if resp.Result.OrderJobKey != tc.jobKey || resp.Result.OrderID != tc.orderID || resp.Result.OrderSn != tc.orderSn {
				t.Fatalf("decoded result = %+v", resp.Result)
			}
		})
	}
}

func TestGetOrderResultAcceptsPendingAndNumericID(t *testing.T) {
	var pending GetOrderResultResp
	if err := json.Unmarshal([]byte(`{"success":true,"state":"1","result":"pending"}`), &pending); err != nil {
		t.Fatal(err)
	}
	if pending.Result.Message != "pending" {
		t.Fatalf("pending marker = %q", pending.Result.Message)
	}

	var complete GetOrderResultResp
	if err := json.Unmarshal([]byte(`{"success":true,"state":"1","result":{"orderId":9876,"orderSn":"SN-9876"}}`), &complete); err != nil {
		t.Fatal(err)
	}
	if complete.Result.OrderID != "9876" || complete.Result.OrderSn != "SN-9876" {
		t.Fatalf("complete result = %+v", complete.Result)
	}
}
