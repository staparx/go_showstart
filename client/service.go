package client

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	jsoniter "github.com/json-iterator/go"
	"github.com/staparx/go_showstart/log"
)

type ShowStartIface interface {
	// GetToken 获取token
	GetToken(ctx context.Context) error
	// ActivityDetail 活动详情
	ActivityDetail(ctx context.Context, activityId int) (*ActivityDetailResp, error)
	// ActivityTicketList 获取票务场次信息
	ActivityTicketList(ctx context.Context, activityId int) (*ActivityTicketListResp, error)
	// Confirm 确认购买
	Confirm(ctx context.Context, activityId int, ticketId, ticketNum string) (*ConfirmResp, error)
	// ConfirmWithOrderType 获取指定订单类型的确认信息；orderType=2 为 WAP 候补。
	ConfirmWithOrderType(ctx context.Context, activityId int, ticketId, ticketNum string, orderType int) (*ConfirmResp, error)
	// AdressList 地址列表
	AdressList(ctx context.Context) (*AdressListResp, error)
	// CpList 观演人列表
	CpList(ctx context.Context, activityID int, ticketId string, audienceWhitelistPolicy int) (*CpListResp, error)
	// ViewerList 获取账号下的观演人列表（观演人管理页面接口）
	ViewerList(ctx context.Context, pageNo int) (*CpListResp, error)
	OrderList(ctx context.Context, req *OrderListReq) (*OrderListResp, error)
	// Order 下单
	Order(ctx context.Context, req *OrderReq) (*OrderResp, error)
	// CoreOrder 核心订单确认
	CoreOrder(ctx context.Context, coreOrderKey string) (*OrderCoreResp, error)
	// GetOrderResult 获取订单结果
	GetOrderResult(ctx context.Context, orderJobKey string) (*GetOrderResultResp, error)
}

// GetToken 获取token
func (c *ShowStartClient) GetToken(ctx context.Context) error {
	path := "/waf/gettoken"
	data := fmt.Sprintf(`{"st_flpv":"%s","sign":"%s","trackPath":""}`, c.StFlpv, c.Sign)

	result, err := c.Post(ctx, path, data)
	if err != nil {
		return err
	}

	// 不记录完整响应：其中包含短期 access_token/id_token。
	log.Logger.Debug("GetToken: response received")

	var resp *GetTokenResp
	err = jsoniter.Unmarshal(result, &resp)
	if err != nil {
		return err
	}
	if resp == nil || resp.ShowStartCommonResp == nil {
		return errors.New("获取登录 token 返回格式无效")
	}

	if !resp.Success {
		return errors.New(resp.Msg)
	}

	c.Cusat = resp.Result.AccessToken.AccessToken
	c.Cusit = resp.Result.IDToken.IDToken

	return nil
}

// ActivityDetail 获取活动详情
func (c *ShowStartClient) ActivityDetail(ctx context.Context, activityId int) (*ActivityDetailResp, error) {
	path := "/wap/activity/details"
	data := fmt.Sprintf(`{"activityId":"%d","coupon":"","shareId":"","st_flpv":"%s","sign":"%s","trackPath":""}`,
		activityId, c.StFlpv, c.Sign)

	result, err := c.Post(ctx, path, data)
	if err != nil {
		return nil, err
	}

	var resp *ActivityDetailResp
	err = jsoniter.Unmarshal(result, &resp)
	if err != nil {
		return nil, err
	}
	if resp == nil || resp.ShowStartCommonResp == nil {
		return nil, errors.New("活动详情返回格式无效")
	}
	if resp.State == "token-expire-at" || resp.Msg == "登录过期了，请重新登录！" {
		err = c.GetToken(ctx)
		if err != nil {
			return nil, err
		}
		return c.ActivityDetail(ctx, activityId)
	}

	if resp.State != "1" {
		return nil, errors.New(resp.Msg)
	}

	return resp, nil
}

// ActivityTicketList 获取票务场次信息
func (c *ShowStartClient) ActivityTicketList(ctx context.Context, activityId int) (*ActivityTicketListResp, error) {
	path := "/wap/activity/V2/ticket/list"
	data := fmt.Sprintf(`{"activityId":"%d","coupon":"","st_flpv":"%s","sign":"%s","trackPath":""}`,
		activityId, c.StFlpv, c.Sign)

	result, err := c.Post(ctx, path, data)
	if err != nil {
		return nil, err
	}

	var resp *ActivityTicketListResp
	err = jsoniter.Unmarshal(result, &resp)
	if err != nil {
		return nil, err
	}
	if resp == nil || resp.ShowStartCommonResp == nil {
		return nil, errors.New("票务列表返回格式无效")
	}
	if resp.State == "token-expire-at" || resp.Msg == "登录过期了，请重新登录！" {
		err = c.GetToken(ctx)
		if err != nil {
			return nil, err
		}
		return c.ActivityTicketList(ctx, activityId)
	}

	if resp.State != "1" {
		return nil, errors.New(resp.Msg)
	}

	return resp, nil
}

// Confirm 确认购买
func (c *ShowStartClient) Confirm(ctx context.Context, activityId int, ticketId, ticketNum string) (*ConfirmResp, error) {
	return c.ConfirmWithOrderType(ctx, activityId, ticketId, ticketNum, 1)
}

// ConfirmWithOrderType mirrors the WAP confirmation page's orderType query
// parameter. The normal purchase page uses 1; the observed WAP "参与候补"
// flow uses 2. Keeping the normal Confirm method as a wrapper avoids changing
// callers that only need direct purchase confirmation.
func (c *ShowStartClient) ConfirmWithOrderType(ctx context.Context, activityId int, ticketId, ticketNum string, orderType int) (*ConfirmResp, error) {
	// The current WAP interceptor uses apiSource:"order", which prefixes the
	// page endpoint with /order before sending it to the v3 gateway.
	path := "/order/wap/order/confirm/v2"
	num, err := strconv.Atoi(ticketNum)
	if err != nil || num <= 0 {
		return nil, fmt.Errorf("购票数量无效：%q", ticketNum)
	}
	if orderType <= 0 {
		orderType = 1
	}
	body, err := jsoniter.MarshalToString(struct {
		TicketID       string   `json:"ticketId"`
		Sequence       string   `json:"sequence"`
		TicketNum      string   `json:"ticketNum"`
		Channel        string   `json:"channel"`
		ChannelActID   string   `json:"channelActivityId"`
		ChannelSession string   `json:"channelSessionId"`
		ChannelPrice   string   `json:"channelPriceId"`
		Num            int      `json:"num"`
		SeatIDs        []string `json:"seatIds"`
		SeatPackCh     []string `json:"seatPackCh"`
		SeatPackFreeCh []string `json:"seatPackFreeCh"`
		OrderType      int      `json:"orderType"`
		StFlpv         string   `json:"st_flpv"`
		Sign           string   `json:"sign"`
		TrackPath      string   `json:"trackPath"`
	}{
		TicketID:       ticketId,
		Sequence:       strconv.Itoa(activityId),
		TicketNum:      ticketNum,
		Channel:        "",
		ChannelActID:   "",
		ChannelSession: "",
		ChannelPrice:   "",
		Num:            num,
		SeatIDs:        []string{},
		SeatPackCh:     []string{},
		SeatPackFreeCh: []string{},
		OrderType:      orderType,
		StFlpv:         c.StFlpv,
		Sign:           c.Sign,
		TrackPath:      "",
	})
	if err != nil {
		return nil, err
	}

	const maxAttempts = 3
	refreshedToken := false
	var lastErr error
	for attempt := 0; attempt < maxAttempts; attempt++ {
		result, err := c.Post(ctx, path, body)
		if err != nil {
			return nil, err
		}

		// Confirm 响应不包含登录 token，可保留用于诊断；GetToken 响应严禁记录原文。
		log.Logger.Debug("Confirm:" + string(result))

		var resp *ConfirmResp
		if err = jsoniter.Unmarshal(result, &resp); err != nil {
			return nil, err
		}
		if resp == nil {
			return nil, errors.New("订单确认接口返回为空")
		}
		if resp.State == "token-expire-at" || resp.Msg == "登录过期了，请重新登录！" {
			if refreshedToken {
				return nil, errors.New("订单确认接口提示登录过期，刷新会话后仍失败")
			}
			if err = c.GetToken(ctx); err != nil {
				return nil, err
			}
			refreshedToken = true
			continue
		}

		if resp.Success || resp.State == "1" {
			return resp, nil
		}

		message := resp.Msg
		if message == "" {
			message = "订单确认接口返回失败"
		}
		if resp.State != "" {
			message = fmt.Sprintf("%s [%s]", message, resp.State)
		}
		lastErr = errors.New(message)
		if !retryableConfirmResponse(resp) || attempt == maxAttempts-1 {
			return nil, lastErr
		}
		if err = waitForConfirmRetry(ctx, 300*time.Millisecond); err != nil {
			return nil, err
		}
	}
	return nil, lastErr
}

func retryableConfirmResponse(resp *ConfirmResp) bool {
	if resp == nil {
		return false
	}
	return resp.State == "o-sysJava01" || strings.Contains(resp.Msg, "请求失败")
}

func waitForConfirmRetry(ctx context.Context, delay time.Duration) error {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// AdressList 地址列表
func (c *ShowStartClient) AdressList(ctx context.Context) (*AdressListResp, error) {
	path := "/wap/address/list"
	data := fmt.Sprintf(`{"st_flpv":"%s","sign":"%s","trackPath":""}`, c.StFlpv, c.Sign)

	result, err := c.Post(ctx, path, data)
	if err != nil {
		return nil, err
	}

	var resp *AdressListResp
	err = jsoniter.Unmarshal(result, &resp)
	if err != nil {
		return nil, err
	}
	if resp.State == "token-expire-at" || resp.Msg == "登录过期了，请重新登录！" {
		err = c.GetToken(ctx)
		if err != nil {
			return nil, err
		}
		return c.AdressList(ctx)
	}

	return resp, nil
}

// CpList 观演人列表
func (c *ShowStartClient) CpList(ctx context.Context, activityID int, ticketId string, audienceWhitelistPolicy int) (*CpListResp, error) {
	path := "/wap/cp/list"
	data, err := jsoniter.MarshalToString(struct {
		ActivityID              string `json:"activityId"`
		TicketPriceID           string `json:"ticketPriceId"`
		AudienceWhitelistPolicy int    `json:"audienceWhitelistPolicy"`
		Source                  int    `json:"source"`
		StFlpv                  string `json:"st_flpv"`
		Sign                    string `json:"sign"`
		TrackPath               string `json:"trackPath"`
	}{
		ActivityID:              strconv.Itoa(activityID),
		TicketPriceID:           ticketId,
		AudienceWhitelistPolicy: audienceWhitelistPolicy,
		Source:                  2,
		StFlpv:                  c.StFlpv,
		Sign:                    c.Sign,
		TrackPath:               "",
	})
	if err != nil {
		return nil, err
	}

	result, err := c.Post(ctx, path, data)
	if err != nil {
		return nil, err
	}

	var resp *CpListResp
	err = jsoniter.Unmarshal(result, &resp)
	if err != nil {
		return nil, err
	}
	if resp == nil || resp.ShowStartCommonResp == nil {
		return nil, errors.New("票务观演人列表返回格式无效")
	}
	if resp.State == "token-expire-at" || resp.Msg == "登录过期了，请重新登录！" {
		err = c.GetToken(ctx)
		if err != nil {
			return nil, err
		}
		return c.CpList(ctx, activityID, ticketId, audienceWhitelistPolicy)
	}

	return resp, nil
}

// ViewerList 获取账号下的观演人列表。
// 该接口对应 WAP 观演人管理页，和按票档过滤的 CpList 是两条不同的接口。
func (c *ShowStartClient) ViewerList(ctx context.Context, pageNo int) (*CpListResp, error) {
	if pageNo <= 0 {
		pageNo = 1
	}
	data, err := jsoniter.MarshalToString(struct {
		PageNo    int    `json:"pageNo"`
		StFlpv    string `json:"st_flpv"`
		Sign      string `json:"sign"`
		TrackPath string `json:"trackPath"`
	}{PageNo: pageNo, StFlpv: c.StFlpv, Sign: c.Sign, TrackPath: ""})
	if err != nil {
		return nil, err
	}

	// The page source uses /wap/cp/list.json as an alias, but the WAP
	// interceptor strips .json before sending the actual /v3 request.
	result, err := c.Post(ctx, "/wap/cp/list", data)
	if err != nil {
		return nil, err
	}

	var resp *CpListResp
	if err := jsoniter.Unmarshal(result, &resp); err != nil {
		return nil, err
	}
	if resp == nil || resp.ShowStartCommonResp == nil {
		return nil, errors.New("账号观演人列表返回格式无效")
	}
	if resp.State == "token-expire-at" || resp.Msg == "登录过期了，请重新登录！" {
		if err := c.GetToken(ctx); err != nil {
			return nil, err
		}
		return c.ViewerList(ctx, pageNo)
	}

	return resp, nil
}

func (c *ShowStartClient) OrderList(ctx context.Context, req *OrderListReq) (*OrderListResp, error) {
	path := "/nj/coupon/order_list"
	data, err := jsoniter.MarshalToString(req)
	if err != nil {
		return nil, err
	}
	//e = "{\"orderDetails\":[{\"goodsType\":1,\"skuType\":1,\"num\":\"1\",\"goodsId\":233792,\"skuId\":\"5f62b72525b041791b237911d064609a\",\"price\":188,\"goodsPhoto\":\"https://s2.showstart.com/img/2024/0703/15/30/00f9cd985a664df2b38797b2dcd78558_1200_1600_3167694.0x0.png\",\"dyPOIType\":2,\"goodsName\":\"SFNT「City Walk 都市漫游」巡回演唱会 -深圳站\"}],\"commonPerfomerIds\":[5773864],\"areaCode\":\"86_CN\",\"telephone\":\"15813830747\",\"addressId\":\"\",\"teamId\":\"\",\"couponId\":\"\",\"checkCode\":\"\",\"source\":0,\"discount\":0,\"sessionId\":3249212,\"freight\":0,\"amountPayable\":\"188.00\",\"totalAmount\":\"188.00\",\"partner\":\"\",\"orderSource\":1,\"videoId\":\"\",\"payVideotype\":\"\",\"st_flpv\":\"kgUBxCv3t7EN1wWr6Yeo\",\"sign\":\"f65f2dbcd7387b2376bcefe13754856b\",\"trackPath\":\"\"}", n = "341sW411imd3cgg7"

	result, err := c.Post(ctx, path, data)
	if err != nil {
		return nil, err
	}

	var resp *OrderListResp
	err = jsoniter.Unmarshal(result, &resp)
	if err != nil {
		return nil, err
	}

	if resp.State == "token-expire-at" || resp.Msg == "登录过期了，请重新登录！" {
		err = c.GetToken(ctx)
		if err != nil {
			return nil, err
		}
		return c.OrderList(ctx, req)
	}

	return resp, nil
}

func (c *ShowStartClient) Order(ctx context.Context, req *OrderReq) (*OrderResp, error) {
	req.StFlpv = c.StFlpv
	req.Sign = c.Sign

	path := "/nj/order/order"
	data, err := jsoniter.MarshalToString(req)
	if err != nil {
		return nil, err
	}
	refreshedToken := false
	for {
		result, err := c.Post(ctx, path, data)
		if err != nil {
			return nil, err
		}

		// 将 Order 的返回值打印到Debug日志中
		log.Logger.Debug("Order:" + string(result))

		var resp *OrderResp
		if err = jsoniter.Unmarshal(result, &resp); err != nil {
			return nil, err
		}
		if resp == nil || resp.ShowStartCommonResp == nil {
			return nil, errors.New("下单接口返回格式无效")
		}

		if resp.State == "token-expire-at" || resp.Msg == "登录过期了，请重新登录！" {
			if refreshedToken {
				return nil, errors.New("下单接口提示登录过期，刷新会话后仍失败")
			}
			if err = c.GetToken(ctx); err != nil {
				return nil, err
			}
			refreshedToken = true
			continue
		}

		if resp.Success || resp.State == "1" {
			return resp, nil
		}

		message := strings.TrimSpace(resp.Msg)
		if message == "" {
			message = strings.TrimSpace(resp.Result.Message)
		}
		if message == "" {
			message = "下单接口返回失败"
		}
		if resp.State != "" {
			message = fmt.Sprintf("%s [%s]", message, resp.State)
		}
		return nil, errors.New(message)
	}
}

func (c *ShowStartClient) CoreOrder(ctx context.Context, coreOrderKey string) (*OrderCoreResp, error) {
	path := "/nj/order/coreOrder"

	body := fmt.Sprintf(`{"coreOrderKey":"%s","st_flpv":"%s","sign":"%s","trackPath":""}`, coreOrderKey, c.StFlpv, c.Sign)

	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		result, err := c.Post(ctx, path, body)
		if err != nil {
			return nil, err
		}

		var resp OrderCoreResp
		if err = jsoniter.Unmarshal(result, &resp); err != nil {
			return nil, err
		}
		if resp.ShowStartCommonResp == nil {
			return nil, errors.New("核心订单接口返回格式无效")
		}
		if resp.State == "token-expire-at" || resp.Msg == "登录过期了，请重新登录！" {
			if err = c.GetToken(ctx); err != nil {
				return nil, err
			}
			continue
		}

		if resp.Success || resp.State == "1" {
			if CoreOrderJobKey(resp.Result) != "" {
				return &resp, nil
			}
			if coreOrderPending(resp.Result) {
				if err = waitForConfirmRetry(ctx, 2*time.Second); err != nil {
					return nil, err
				}
				continue
			}
		}

		message := resp.Msg
		if message == "" {
			message = "核心订单确认失败"
		}
		if resp.State != "" {
			message = fmt.Sprintf("%s [%s]", message, resp.State)
		}
		return nil, errors.New(message)
	}
}

func (c *ShowStartClient) GetOrderResult(ctx context.Context, orderJobKey string) (*GetOrderResultResp, error) {
	path := "/nj/order/getOrderResult"
	const maxPolls = 15
	for attempt := 0; attempt < maxPolls; attempt++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}

		body := fmt.Sprintf(`{"orderJobKey":"%s","st_flpv":"%s","sign":"%s","trackPath":""}`, orderJobKey, c.StFlpv, c.Sign)
		result, err := c.Post(ctx, path, body)
		if err != nil {
			return nil, err
		}

		log.Logger.Debug("GetOrderResult: " + string(result))
		var resp GetOrderResultResp
		if err = jsoniter.Unmarshal(result, &resp); err != nil {
			return nil, err
		}

		if resp.State == "token-expire-at" || resp.Msg == "登录过期了，请重新登录！" {
			if err = c.GetToken(ctx); err != nil {
				return nil, err
			}
			continue
		}

		if strings.EqualFold(resp.Result.Message, "pending") {
			if attempt == maxPolls-1 {
				return nil, errors.New("订单结果接口在轮询期限内仍处于 pending")
			}
			if err = waitForConfirmRetry(ctx, 2*time.Second); err != nil {
				return nil, err
			}
			continue
		}

		if resp.Success || resp.State == "1" {
			if resp.Result.OrderID != "" || resp.Result.OrderSn != "" {
				return &resp, nil
			}
			if attempt == maxPolls-1 {
				return nil, errors.New("订单结果接口在轮询期限内未返回订单标识")
			}
			if err = waitForConfirmRetry(ctx, 2*time.Second); err != nil {
				return nil, err
			}
			continue
		}

		message := resp.Msg
		if resp.State != "" {
			message = fmt.Sprintf("%s [%s]", message, resp.State)
		}
		return nil, errors.New(message)
	}
	return nil, errors.New("订单结果接口轮询超时")
}

// CoreOrderJobKey extracts the asynchronous job key returned by coreOrder.
// The endpoint has returned both an object and a scalar in different versions.
func CoreOrderJobKey(result interface{}) string {
	switch value := result.(type) {
	case string:
		if strings.EqualFold(strings.TrimSpace(value), "pending") {
			return ""
		}
		return strings.TrimSpace(value)
	case map[string]interface{}:
		for _, key := range []string{"orderJobKey", "orderjobkey"} {
			if value, ok := value[key]; ok {
				return strings.TrimSpace(fmt.Sprint(value))
			}
		}
	}
	return ""
}

func coreOrderPending(result interface{}) bool {
	if result == nil {
		return true
	}
	if value, ok := result.(string); ok {
		return strings.EqualFold(strings.TrimSpace(value), "pending") || strings.TrimSpace(value) == ""
	}
	if value, ok := result.(map[string]interface{}); ok {
		for _, key := range []string{"message", "msg", "status"} {
			if text, exists := value[key]; exists && strings.EqualFold(strings.TrimSpace(fmt.Sprint(text)), "pending") {
				return true
			}
		}
		return true
	}
	return false
}
