package main

import (
	"context"
	"errors"
	"fmt"
	"math/rand"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/staparx/go_showstart/client"
	"github.com/staparx/go_showstart/config"
	"github.com/staparx/go_showstart/log"
	"github.com/staparx/go_showstart/vars"
	"go.uber.org/zap"
	"gopkg.in/gomail.v2"
)

type OrderDetail struct {
	ActivityName string
	SessionName  string
	Price        string
	ActivityID   int
	GoodType     int
	TicketID     string
	StartTime    int64
	SaleStatus   int
	IsAlternate  bool
}

var channel = make(chan *OrderDetail, 1)
var ErrorChannel = make(chan error, 1)

const credentialCheckLead = 2 * time.Minute

type serverClock interface {
	ServerNow() time.Time
}

func currentServerTime(c client.ShowStartIface) time.Time {
	if clock, ok := c.(serverClock); ok {
		return clock.ServerNow()
	}
	return time.Now()
}

func waitUntilServerTime(ctx context.Context, c client.ShowStartIface, target time.Time) error {
	for {
		remaining := target.Sub(currentServerTime(c))
		if remaining <= 0 {
			return nil
		}
		if remaining > time.Second {
			remaining = time.Second
		}
		if !sleepContext(ctx, remaining) {
			return ctx.Err()
		}
	}
}

func retryWindow(cfg *config.System) time.Duration {
	seconds := 120
	if cfg != nil && cfg.RetryWindowSeconds > 0 {
		seconds = cfg.RetryWindowSeconds
	}
	return time.Duration(seconds) * time.Second
}

func retryAllowed(c client.ShowStartIface, started time.Time, attempt int, cfg *config.System) bool {
	if cfg != nil && cfg.MaxAttempts > 0 && attempt >= cfg.MaxAttempts {
		return false
	}
	return currentServerTime(c).Sub(started) < retryWindow(cfg)
}

func retryLimitError(attempt int, cfg *config.System) error {
	if cfg != nil && cfg.MaxAttempts > 0 && attempt >= cfg.MaxAttempts {
		return fmt.Errorf("重试达到 max_attempts=%d，已停止自动提交，请人工核验订单", cfg.MaxAttempts)
	}
	return fmt.Errorf("重试窗口已结束（%s），已停止自动提交，请人工核验订单", retryWindow(cfg))
}

func verifySessionCredentials(ctx context.Context, c client.ShowStartIface, activityID int) error {
	if err := c.GetToken(ctx); err != nil {
		return fmt.Errorf("刷新登录凭据失败：%w", err)
	}
	detail, err := c.ActivityDetail(ctx, activityID)
	if err != nil {
		return fmt.Errorf("登录凭据校验失败：%w", err)
	}
	if detail == nil {
		return errors.New("登录凭据校验返回为空")
	}
	if detail.Result.IsLogin == 0 {
		return errors.New("活动详情显示当前账号未登录或登录凭据已失效")
	}
	viewerList, err := c.ViewerList(ctx, 1)
	if err != nil {
		return fmt.Errorf("账号观演人接口校验失败：%w", err)
	}
	if viewerList == nil || viewerList.ShowStartCommonResp == nil {
		return errors.New("账号观演人接口校验返回为空")
	}
	// The account viewer endpoint currently returns success=false even when
	// state="1" and result contains the authenticated account's viewers. For
	// this endpoint, state is the reliable success indicator; requiring both
	// fields would falsely report a logged-out session.
	if viewerList.State != "1" {
		message := strings.TrimSpace(viewerList.Msg)
		if message == "" {
			message = "账号观演人接口未返回成功状态"
		}
		return errors.New(message)
	}
	return nil
}

func buildDeferredOrderReq(order *OrderDetail, num int) *client.OrderReq {
	price, _ := strconv.ParseFloat(strings.TrimSpace(order.Price), 64)
	return &client.OrderReq{
		OrderDetails: []*client.OrderDetail{{
			GoodsType: order.GoodType,
			Num:       fmt.Sprintf("%d", num),
			GoodsID:   order.ActivityID,
			SkuID:     order.TicketID,
			Price:     price,
		}},
		CommonPerfomerIds: []int{},
		OrderSource:       1,
	}
}

const (
	directOrderType    = 1
	alternateOrderType = 2
)

func isWAPAlternateTicket(ticket *client.TicketInfo) bool {
	// The current WAP page navigates to the candidate confirmation page only
	// for saleStatus=13. saleStatus=9 is displayed as APP candidate purchase
	// and is not submitted through this WAP order flow.
	return ticket != nil && ticket.SaleStatus == 13
}

func orderRequestIsAlternate(req *client.OrderReq) bool {
	if req == nil {
		return false
	}
	switch value := req.IsAlternate.(type) {
	case int:
		return value == 1
	case int64:
		return value == 1
	case float64:
		return value == 1
	case string:
		return strings.TrimSpace(value) == "1"
	default:
		return false
	}
}

// orderCoordinator guarantees that only one request is in flight for a
// target ticket. Once a response is successful or ambiguous, the coordinator
// becomes terminal and no retry can create a duplicate order.
type orderCoordinator struct {
	mu       sync.Mutex
	claimed  bool
	finished bool
}

func (c *orderCoordinator) claim() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.claimed || c.finished {
		return false
	}
	c.claimed = true
	return true
}

func (c *orderCoordinator) releaseForRetry() {
	c.mu.Lock()
	c.claimed = false
	c.mu.Unlock()
}

func (c *orderCoordinator) finish() {
	c.mu.Lock()
	c.claimed = false
	c.finished = true
	c.mu.Unlock()
}

func (c *orderCoordinator) isFinished() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.finished
}

// refreshOrderRequest re-reads the selected ticket immediately before the
// first order request. The platform can change buyType and saleStatus between
// preflight and opening time, so pre-opening viewer/address parameters are not
// treated as authoritative.
func refreshOrderRequest(ctx context.Context, c client.ShowStartIface, order *OrderDetail, cfg *config.Config, orderReq *client.OrderReq) error {
	ticketList, err := c.ActivityTicketList(ctx, order.ActivityID)
	if err != nil {
		return fmt.Errorf("开票前重新读取票档失败：%w", err)
	}
	var current *client.TicketInfo
	var currentSessionID int
	for _, session := range ticketList.Result {
		if session == nil {
			continue
		}
		if DelectStringBlank(session.SessionName) != DelectStringBlank(order.SessionName) {
			continue
		}
		for _, price := range session.TicketPriceList {
			for _, ticket := range price.TicketList {
				if ticket != nil && ticket.TicketID == order.TicketID {
					current = ticket
					currentSessionID = session.SessionID
					break
				}
			}
		}
	}
	if current == nil {
		return errors.New("开票前重新读取票档后未找到原 ticket_id，已停止下单")
	}
	if current.SaleStatus == 4 && !cfg.System.AllowUnopenedProbe {
		return fmt.Errorf("当前票档未开售：%s", vars.SaleStatusMap[current.SaleStatus])
	}
	if current.SaleStatus == 4 {
		log.Logger.Warn("⚠️ 已启用 allow_unopened_probe：将对未开售票档只发送一次真实下单请求")
	}
	if current.SaleStatus == 15 {
		return errors.New("当前票档仅限 App 购买，已停止 WAP 下单")
	}
	if current.SaleStatus == 9 {
		return errors.New("当前票档为仅限 App 的候补状态，已停止 WAP 下单")
	}
	if isWAPAlternateTicket(current) {
		if cfg.System == nil || !cfg.System.AutoAlternateOnSoldOut {
			return errors.New("当前票档无库存且已进入候补状态；请开启 auto_alternate_on_sold_out")
		}
		log.Logger.Info("🔁当前票档已进入 WAP 候补状态，将按参与候补流程准备订单")
		return populateOrderRequest(ctx, c, order, cfg, orderReq, current, currentSessionID, alternateOrderType)
	}
	if current.SaleStatus == 3 || current.SaleStatus == 6 {
		return fmt.Errorf("当前票档状态为%s，已停止下单", vars.SaleStatusMap[current.SaleStatus])
	}
	return populateOrderRequest(ctx, c, order, cfg, orderReq, current, currentSessionID, directOrderType)
}

func populateOrderRequest(ctx context.Context, c client.ShowStartIface, order *OrderDetail, cfg *config.Config, orderReq *client.OrderReq, current *client.TicketInfo, currentSessionID int, orderType int) error {
	if orderReq == nil || len(orderReq.OrderDetails) == 0 || orderReq.OrderDetails[0] == nil {
		return errors.New("开票前订单参数为空，已停止下单")
	}
	if current == nil {
		return errors.New("当前票档为空，已停止下单")
	}

	num := len(cfg.Ticket.People)
	if num == 0 {
		num = 1
	}
	confirm, err := c.ConfirmWithOrderType(ctx, order.ActivityID, current.TicketID, fmt.Sprintf("%d", num), orderType)
	if err != nil {
		if orderType == directOrderType && cfg.System.AllowUnopenedProbe && current.SaleStatus == 4 && isRetryableOrderError(err) {
			line := orderReq.OrderDetails[0]
			price, _ := strconv.ParseFloat(strings.TrimSpace(current.SellingPrice), 64)
			if price == 0 {
				price, _ = strconv.ParseFloat(strings.TrimSpace(order.Price), 64)
			}
			line.GoodsType = current.GoodType
			line.Num = fmt.Sprintf("%d", num)
			line.GoodsID = order.ActivityID
			line.SkuID = current.TicketID
			line.Price = price
			line.GoodsName = order.ActivityName
			orderReq.SessionID = currentSessionID
			orderReq.AreaCode = current.AreaCode
			orderReq.Telephone = current.Telephone
			amount := strconv.FormatFloat(price*float64(num), 'f', 2, 64)
			orderReq.AmountPayable = amount
			orderReq.TotalAmount = amount
			orderReq.IsAlternate = ""
			log.Logger.Warn("⚠️ 未开售诊断跳过确认接口，将用票档最小参数发送一次真实下单请求：", zap.Error(err))
			return nil
		}
		mode := "普通购票"
		if orderType == alternateOrderType {
			mode = "候补购票"
		}
		return fmt.Errorf("开票前重新确认%s失败：%w", mode, err)
	}
	if confirm == nil {
		return errors.New("开票前订单确认返回为空")
	}

	info := confirm.Result.OrderInfoVo
	line := orderReq.OrderDetails[0]
	ticketID := info.TicketPriceVo.TicketID
	if ticketID == "" {
		ticketID = current.TicketID
	}
	activityID := info.ActivityID
	if activityID == 0 {
		activityID = order.ActivityID
	}
	price := info.TicketPriceVo.Price
	if price <= 0 {
		price, _ = strconv.ParseFloat(strings.TrimSpace(current.SellingPrice), 64)
	}
	totalAmount := price * float64(num)
	payableAmount := totalAmount
	orderNo := ""
	if priceInfo := confirm.Result.PriceInfo; priceInfo != nil {
		orderNo = priceInfo.OrderNo
		if priceInfo.OldPrice > 0 {
			totalAmount = priceInfo.OldPrice
		}
		if priceInfo.CollPrice > 0 {
			payableAmount = priceInfo.CollPrice
		}
	}
	if orderType == alternateOrderType && info.TicketPriceVo.AlternateServiceFee > 0 {
		payableAmount += info.TicketPriceVo.AlternateServiceFee
	}
	line.GoodsType = current.GoodType
	line.SkuType = info.TicketPriceVo.TicketType
	line.Num = fmt.Sprintf("%d", num)
	line.GoodsID = activityID
	line.SkuID = ticketID
	line.Price = price
	line.GoodsPhoto = info.Poster
	line.DyPOIType = info.TicketPriceVo.DyPOIType
	line.GoodsName = info.Title
	if orderReq.SessionID = info.SessionID; orderReq.SessionID == 0 {
		orderReq.SessionID = currentSessionID
	}
	orderReq.AmountPayable = strconv.FormatFloat(payableAmount, 'f', 2, 64)
	orderReq.TotalAmount = strconv.FormatFloat(totalAmount, 'f', 2, 64)
	orderReq.OrderNo = orderNo
	orderReq.AreaCode = info.AreaCode
	if orderReq.AreaCode == "" {
		orderReq.AreaCode = current.AreaCode
	}
	orderReq.Telephone = info.Telephone
	if orderReq.Telephone == "" {
		orderReq.Telephone = current.Telephone
	}
	orderReq.CommonPerfomerIds = []int{}
	orderReq.AddressID = ""
	orderReq.PreBuyStatus = ""
	orderReq.IsAlternate = ""
	if orderType == alternateOrderType {
		orderReq.IsAlternate = 1
	}
	order.TicketID = current.TicketID
	order.GoodType = line.GoodsType
	order.IsAlternate = orderType == alternateOrderType

	if vars.NeedCpMap[info.BuyType] {
		cpResp, err := c.CpList(ctx, order.ActivityID, current.TicketID, info.IsCommonPerformerList)
		if err != nil {
			return fmt.Errorf("开票后观演人信息读取失败：%w", err)
		}
		orderReq.CommonPerfomerIds = matchSelectedViewerIDs(cpResp, cfg)
		if len(orderReq.CommonPerfomerIds) == 0 || len(orderReq.CommonPerfomerIds) != len(cfg.Ticket.People) {
			return errors.New("开票后观演人信息匹配失败")
		}
	}
	if vars.NeedAdress[info.TicketPriceVo.TicketType] {
		addressList, err := c.AdressList(ctx)
		if err != nil {
			return fmt.Errorf("开票后地址读取失败：%w", err)
		}
		for _, address := range addressList.Result {
			if address.IsDefault == 1 {
				orderReq.AddressID = strconv.Itoa(address.ID)
				break
			}
		}
		if orderReq.AddressID == "" {
			return errors.New("开票后未找到默认地址")
		}
	}
	mode := "普通购票"
	if orderType == alternateOrderType {
		mode = "候补购票"
		log.Logger.Info(fmt.Sprintf("✅已按 WAP 候补流程准备参数：服务费￥%.2f，总应付￥%s", info.TicketPriceVo.AlternateServiceFee, orderReq.AmountPayable))
	}
	log.Logger.Info(fmt.Sprintf("✅开票前参数已刷新：模式=%s，buyType=%d，ticketType=%d，saleStatus=%d", mode, info.BuyType, info.TicketPriceVo.TicketType, current.SaleStatus))
	return nil
}

func prepareAlternateAfterNoInventory(ctx context.Context, c client.ShowStartIface, order *OrderDetail, cfg *config.Config, orderReq *client.OrderReq) (bool, error) {
	if cfg == nil || cfg.System == nil || !cfg.System.AutoAlternateOnSoldOut || orderRequestIsAlternate(orderReq) {
		return false, nil
	}
	ticketList, err := c.ActivityTicketList(ctx, order.ActivityID)
	if err != nil {
		return false, fmt.Errorf("无库存后重新读取候补状态失败：%w", err)
	}
	var current *client.TicketInfo
	var currentSessionID int
	for _, session := range ticketList.Result {
		if session == nil || DelectStringBlank(session.SessionName) != DelectStringBlank(order.SessionName) {
			continue
		}
		for _, price := range session.TicketPriceList {
			for _, ticket := range price.TicketList {
				if ticket != nil && ticket.TicketID == order.TicketID {
					current = ticket
					currentSessionID = session.SessionID
					break
				}
			}
		}
	}
	if !isWAPAlternateTicket(current) {
		return false, nil
	}
	if err := populateOrderRequest(ctx, c, order, cfg, orderReq, current, currentSessionID, alternateOrderType); err != nil {
		return true, err
	}
	return true, nil
}

func ConfirmOrder(ctx context.Context, order *OrderDetail, cfg *config.Config) error {
	if cfg == nil || cfg.System == nil {
		return errors.New("系统配置为空")
	}
	if cfg.System.IsReadOnly() {
		log.Logger.Info("🔎 当前为 read_only 模式，不进入订单确认或下单流程")
		return nil
	}

	c := client.NewShowStartClient(ctx, cfg.Showstart)
	// ConfirmOrder creates a fresh client, so refresh the short-lived WAF
	// tokens here instead of relying on the client used by validation.
	if err := c.GetToken(ctx); err != nil {
		log.Logger.Error("❌ 下单前获取会话 token 失败：", zap.Error(err))
		return err
	}
	if strings.TrimSpace(cfg.Ticket.SelectedViewer) == "" {
		if err := prepareViewerSelectionFromTerminal(ctx, c, cfg); err != nil {
			log.Logger.Error("❌ 准备备用观演人失败：", zap.Error(err))
			return err
		}
	}

	num := len(cfg.Ticket.People)
	if num == 0 {
		num = 1
	}
	initialOrderType := directOrderType
	if isWAPAlternateTicket(&client.TicketInfo{SaleStatus: order.SaleStatus}) {
		if !cfg.System.AutoAlternateOnSoldOut {
			return errors.New("所选票档已进入 WAP 候补状态，请开启 auto_alternate_on_sold_out")
		}
		initialOrderType = alternateOrderType
		log.Logger.Info("🔁所选票档已是 WAP 候补状态，预先按候补订单类型确认")
	}
	confirm, err := c.ConfirmWithOrderType(ctx, order.ActivityID, order.TicketID, fmt.Sprintf("%d", num), initialOrderType)
	var orderReq *client.OrderReq
	if err != nil {
		deferredRetryable := isRetryableOrderError(err) || (cfg.System.AutoAlternateOnSoldOut && isNoInventoryOrderError(err))
		if !deferredRetryable {
			log.Logger.Error("❌ 订单信息确认失败：", zap.Error(err))
			return err
		}
		if isNoInventoryOrderError(err) {
			log.Logger.Warn("⚠️ 开票前确认已返回无库存，将在开票时重新读取候补状态：", zap.Error(err))
		} else {
			log.Logger.Warn("⚠️ 开票前确认接口暂不可用，将在开票时重新确认：", zap.Error(err))
		}
		if cfg.System.IsDryRun() {
			return fmt.Errorf("dry_run 无法在开票前完成订单确认：%w", err)
		}
		orderReq = buildDeferredOrderReq(order, num)
	} else {
		if confirm == nil {
			return errors.New("订单确认返回为空")
		}

		log.Logger.Info("👀订单信息确认成功！", zap.Any("ticket_id", order.TicketID))
		price := confirm.Result.OrderInfoVo.TicketPriceVo.Price
		totalAmount := price * float64(num)
		payableAmount := totalAmount
		orderNo := ""
		if priceInfo := confirm.Result.PriceInfo; priceInfo != nil {
			orderNo = priceInfo.OrderNo
			if priceInfo.OldPrice > 0 {
				totalAmount = priceInfo.OldPrice
			}
			if priceInfo.CollPrice > 0 {
				payableAmount = priceInfo.CollPrice
			}
		}
		if initialOrderType == alternateOrderType && confirm.Result.OrderInfoVo.TicketPriceVo.AlternateServiceFee > 0 {
			payableAmount += confirm.Result.OrderInfoVo.TicketPriceVo.AlternateServiceFee
		}
		pay := strconv.FormatFloat(payableAmount, 'f', 2, 64)
		total := strconv.FormatFloat(totalAmount, 'f', 2, 64)
		orderReq = &client.OrderReq{
			OrderDetails: []*client.OrderDetail{{
				GoodsType:   order.GoodType,
				SkuType:     confirm.Result.OrderInfoVo.TicketPriceVo.TicketType,
				Num:         fmt.Sprintf("%d", num),
				GoodsID:     confirm.Result.OrderInfoVo.ActivityID,
				SkuID:       confirm.Result.OrderInfoVo.TicketPriceVo.TicketID,
				Price:       confirm.Result.OrderInfoVo.TicketPriceVo.Price,
				GoodsPhoto:  confirm.Result.OrderInfoVo.Poster,
				DyPOIType:   confirm.Result.OrderInfoVo.TicketPriceVo.DyPOIType,
				GoodsName:   confirm.Result.OrderInfoVo.Title,
				DouyinPoiID: "",
			}},
			CommonPerfomerIds: []int{},
			AreaCode:          confirm.Result.OrderInfoVo.AreaCode,
			Telephone:         confirm.Result.OrderInfoVo.Telephone,
			AddressID:         "",
			TeamID:            "",
			CouponID:          "",
			CheckCode:         "",
			Source:            0,
			Discount:          0,
			SessionID:         confirm.Result.OrderInfoVo.SessionID,
			Freight:           0,
			UsePointRights:    "",
			AmountPayable:     pay,
			TotalAmount:       total,
			Partner:           "",
			OrderSource:       1,
			VideoID:           "",
			PayVideotype:      "",
			OrderNo:           orderNo,
			SourcePath:        0,
			SceneID:           "",
			PreBuyStatus:      "",
			IsAlternate:       "",
			StFlpv:            "",
			Sign:              "",
			TrackPath:         "",
		}
		if initialOrderType == alternateOrderType {
			orderReq.IsAlternate = 1
			order.IsAlternate = true
			log.Logger.Info(fmt.Sprintf("✅候补订单参数已构造：服务费￥%.2f，总应付￥%s", confirm.Result.OrderInfoVo.TicketPriceVo.AlternateServiceFee, pay))
		}

		if vars.NeedCpMap[confirm.Result.OrderInfoVo.BuyType] {
			log.Logger.Info(fmt.Sprintf("🏃票务类型为:%d，匹配观演人信息中...", confirm.Result.OrderInfoVo.BuyType))
			cpResp, err := c.CpList(ctx, order.ActivityID, order.TicketID, confirm.Result.OrderInfoVo.IsCommonPerformerList)
			if err != nil {
				return fmt.Errorf("查询观演人信息失败：%w", err)
			}
			performerIDs := matchSelectedViewerIDs(cpResp, cfg)
			if len(performerIDs) == 0 || len(performerIDs) != len(cfg.Ticket.People) {
				return errors.New("观演人信息匹配失败")
			}
			orderReq.CommonPerfomerIds = performerIDs
			log.Logger.Info("🙎观演人信息匹配成功")
		} else {
			log.Logger.Info(fmt.Sprintf("🏃票务类型为:%d，本次下单暂不提交观演人，但已提前准备备用观演人", confirm.Result.OrderInfoVo.BuyType))
		}

		log.Logger.Info(fmt.Sprintf("👪观演人数：%d（请注意活动的购票数量限制！）", num))
		if vars.NeedAdress[confirm.Result.OrderInfoVo.TicketPriceVo.TicketType] {
			log.Logger.Info(fmt.Sprintf("🏃地址票务类型为:%d，匹配地址信息中...", confirm.Result.OrderInfoVo.TicketPriceVo.TicketType))
			addressList, err := c.AdressList(ctx)
			if err != nil {
				return fmt.Errorf("查询地址信息失败：%w", err)
			}
			for _, address := range addressList.Result {
				if address.IsDefault == 1 {
					orderReq.AddressID = strconv.Itoa(address.ID)
					break
				}
			}
			if orderReq.AddressID == "" {
				return errors.New("地址信息匹配失败，请设置默认地址")
			}
			log.Logger.Info("🏠地址信息匹配成功")
		} else {
			log.Logger.Info(fmt.Sprintf("🏃地址票务类型为:%d，无需选择地址", confirm.Result.OrderInfoVo.TicketPriceVo.TicketType))
		}
	}
	if orderReq == nil || len(orderReq.OrderDetails) == 0 || orderReq.OrderDetails[0] == nil {
		return errors.New("订单参数骨架为空")
	}

	startTimeText := cfg.Ticket.StartTime
	if strings.TrimSpace(startTimeText) == "" && order.StartTime > 0 {
		loc := vars.TimeLocal
		if loc == nil {
			loc = time.Local
		}
		startTimeText = time.UnixMilli(order.StartTime).In(loc).Format("2006-01-02 15:04:05.000")
	}
	t, err := parseStartTime(startTimeText)
	if err != nil {
		return err
	}
	log.Logger.Info(fmt.Sprintf("🕒抢票启动时间为：%s", t.Format("2006-01-02 15:04:05.000")))

	if cfg.System.IsDryRun() {
		log.Logger.Info("🧪当前为 dry_run 模式：已完成订单参数构造，但不会调用 /nj/order/order")
		return nil
	}

	credentialReady := make(chan error, 1)
	go func() {
		checkAt := t.Add(-credentialCheckLead)
		if err := waitUntilServerTime(ctx, c, checkAt); err != nil {
			credentialReady <- err
			return
		}
		log.Logger.Info("🔐距开票不足2分钟，开始校验登录凭据")
		credentialReady <- verifySessionCredentials(ctx, c, order.ActivityID)
	}()

	startOrder := func() {
		if err := waitUntilServerTime(ctx, c, t); err != nil {
			return
		}
		select {
		case err := <-credentialReady:
			if err != nil {
				reportOrderError(err)
				return
			}
		case <-ctx.Done():
			return
		}

		coordinator := &orderCoordinator{}
		refreshStarted := currentServerTime(c)
		for refreshAttempt := 0; ; refreshAttempt++ {
			log.Logger.Info("🚀活动即将开始，开始监听抢票！！！")
			if err := refreshOrderRequest(ctx, c, order, cfg, orderReq); err == nil {
				break
			} else {
				if isNoInventoryOrderError(err) && cfg.System.AutoAlternateOnSoldOut {
					prepared, prepareErr := prepareAlternateAfterNoInventory(ctx, c, order, cfg, orderReq)
					if prepareErr != nil {
						reportOrderError(fmt.Errorf("普通购票确认无库存，准备候补订单失败：%w", prepareErr))
						return
					}
					if prepared {
						log.Logger.Warn("⚠️ 普通购票确认阶段发现无库存，已切换为 WAP 候补订单")
						break
					}
					reportOrderError(errors.New("普通购票确认无库存，但票档接口当前未公开 WAP 候补状态；未重复提交普通订单"))
					return
				}
				if !isRetryableOrderError(err) || !retryAllowed(c, refreshStarted, refreshAttempt+1, cfg.System) {
					if isRetryableOrderError(err) && !retryAllowed(c, refreshStarted, refreshAttempt+1, cfg.System) {
						err = fmt.Errorf("%w：%v", retryLimitError(refreshAttempt+1, cfg.System), err)
					}
					reportOrderError(err)
					return
				}
				delay := retryDelay(cfg.System, refreshAttempt)
				log.Logger.Warn(fmt.Sprintf("开票前状态仍未就绪，%s 后重新读取票档并确认", delay), zap.Error(err))
				if !sleepContext(ctx, delay) {
					return
				}
			}
		}
		maxGoroutine := cfg.System.MaxGoroutine
		if maxGoroutine <= 0 {
			maxGoroutine = 1
		}
		for i := 0; i < maxGoroutine; i++ {
			go GoOrder(ctx, i, c, orderReq, cfg, order, coordinator)
		}
	}

	countdown := func() {
		if err := waitUntilServerTime(ctx, c, t.Add(-10*time.Second)); err != nil {
			return
		}
		for {
			remaining := t.Sub(currentServerTime(c))
			if remaining <= 0 || ctx.Err() != nil {
				return
			}
			log.Logger.Info(fmt.Sprintf("🕒距离抢票开始还有：%d秒", int64(remaining/time.Second)))
			if !sleepContext(ctx, time.Second) {
				return
			}
		}
	}

	go startOrder()
	go countdown()
	return nil
}

func sendEmail(subject, body string, cfg *config.Config) error {
	m := gomail.NewMessage()
	m.SetHeader("From", cfg.SmtpEmail.Username)
	m.SetHeader("To", cfg.SmtpEmail.To)
	m.SetHeader("Subject", subject)
	m.SetBody("text/plain", body)
	d := gomail.NewDialer(cfg.SmtpEmail.Host, 587, cfg.SmtpEmail.Username, cfg.SmtpEmail.Password)
	return d.DialAndSend(m)
}

func GoOrder(ctx context.Context, index int, c client.ShowStartIface, orderReq *client.OrderReq, cfg *config.Config, order *OrderDetail, coordinator *orderCoordinator) {
	logPrefix := fmt.Sprintf("[%d]", index)
	attempt := 0
	retryStarted := currentServerTime(c)
	for {
		if coordinator.isFinished() {
			return
		}
		if !coordinator.claim() {
			if coordinator.isFinished() || !sleepContext(ctx, 50*time.Millisecond) {
				return
			}
			continue
		}

		attempt++
		orderResp, err := c.Order(ctx, orderReq)
		if err != nil {
			if isNoInventoryOrderError(err) && !orderRequestIsAlternate(orderReq) {
				prepared, prepareErr := prepareAlternateAfterNoInventory(ctx, c, order, cfg, orderReq)
				if prepareErr != nil {
					coordinator.finish()
					reportOrderError(fmt.Errorf("普通购票无库存，准备候补订单失败：%w", prepareErr))
					return
				}
				if prepared {
					coordinator.releaseForRetry()
					log.Logger.Warn(fmt.Sprintf("%s普通购票明确返回无库存，已切换为 WAP 候补订单并立即提交", logPrefix))
					continue
				}
				coordinator.finish()
				reportOrderError(errors.New("普通购票无库存，但票档接口当前未公开 WAP 候补状态；未重复提交普通订单"))
				return
			}
			if !isRetryableOrderError(err) {
				coordinator.finish()
				reportOrderError(fmt.Errorf("下单终止：%w", err))
				return
			}
			if !retryAllowed(c, retryStarted, attempt, cfg.System) {
				coordinator.finish()
				reportOrderError(fmt.Errorf("%w：%v", retryLimitError(attempt, cfg.System), err))
				return
			}
			coordinator.releaseForRetry()
			delay := retryDelay(cfg.System, attempt)
			log.Logger.Warn(fmt.Sprintf("%s下单返回可重试状态，%s 后重试", logPrefix, delay), zap.Error(err))
			if !sleepContext(ctx, delay) {
				return
			}
			continue
		}
		if orderResp == nil {
			coordinator.finish()
			reportOrderError(errors.New("下单接口返回空响应，已停止重试，请先人工核验订单"))
			return
		}

		if identifier := orderIdentifier(orderResp.Result); identifier != "" {
			coordinator.finish()
			log.Logger.Info(fmt.Sprintf("%s下单接口已返回订单标识：%s", logPrefix, identifier))
			reportOrderSuccess(order)
			return
		}

		orderJobKey := orderResp.Result.OrderJobKey
		if orderResp.Result.CoreOrderKey != "" {
			coreResp, coreErr := c.CoreOrder(ctx, orderResp.Result.CoreOrderKey)
			if coreErr != nil {
				coordinator.finish()
				reportOrderError(fmt.Errorf("核心订单确认失败，未自动重新下单：%w", coreErr))
				return
			}
			if coreResp != nil {
				orderJobKey = client.CoreOrderJobKey(coreResp.Result)
			}
		}
		if orderJobKey == "" {
			if isNoInventoryOrderResponse(orderResp) && !orderRequestIsAlternate(orderReq) {
				prepared, prepareErr := prepareAlternateAfterNoInventory(ctx, c, order, cfg, orderReq)
				if prepareErr != nil {
					coordinator.finish()
					reportOrderError(fmt.Errorf("普通购票无库存，准备候补订单失败：%w", prepareErr))
					return
				}
				if prepared {
					coordinator.releaseForRetry()
					log.Logger.Warn(fmt.Sprintf("%s普通购票明确返回无库存，已切换为 WAP 候补订单并立即提交", logPrefix))
					continue
				}
				coordinator.finish()
				reportOrderError(errors.New("普通购票无库存，但票档接口当前未公开 WAP 候补状态；未重复提交普通订单"))
				return
			}
			if isRetryableOrderResponse(orderResp) {
				if !retryAllowed(c, retryStarted, attempt, cfg.System) {
					coordinator.finish()
					reportOrderError(fmt.Errorf("%w：%s", retryLimitError(attempt, cfg.System), orderResponseMessage(orderResp)))
					return
				}
				coordinator.releaseForRetry()
				delay := retryDelay(cfg.System, attempt)
				log.Logger.Warn(fmt.Sprintf("%s下单返回可重试状态，%s 后重试：%s", logPrefix, delay, orderResponseMessage(orderResp)))
				if !sleepContext(ctx, delay) {
					return
				}
				continue
			}
			coordinator.finish()
			reportOrderError(errors.New("下单响应未提供可核验的 orderJobKey/orderId/orderSn，已停止重试，请先人工核验订单"))
			return
		}

		// job key 已经产生，后续查询失败也不再自动重新提交。
		coordinator.finish()
		log.Logger.Info(fmt.Sprintf("%s已获得订单任务，进入单路结果查询", logPrefix))
		result, err := c.GetOrderResult(ctx, orderJobKey)
		if err != nil {
			reportOrderError(fmt.Errorf("订单结果查询失败，未自动重新下单：%w", err))
			return
		}
		if result == nil || orderIdentifier(result.Result) == "" {
			reportOrderError(errors.New("订单结果接口成功但未返回订单标识，已停止重试，请人工核验"))
			return
		}
		log.Logger.Info(fmt.Sprintf("%s查询订单结果成功，订单标识：%s", logPrefix, orderIdentifier(result.Result)))
		reportOrderSuccess(order)
		return
	}
}

func orderIdentifier(result client.OrderResult) string {
	if result.OrderSn != "" {
		return result.OrderSn
	}
	return result.OrderID
}

func reportOrderSuccess(order *OrderDetail) {
	select {
	case channel <- order:
	default:
	}
}

func reportOrderError(err error) {
	select {
	case ErrorChannel <- err:
	default:
	}
}

func isRetryableOrderError(err error) bool {
	if err == nil {
		return false
	}
	return isRetryableOrderMessage(err.Error())
}

func isNoInventoryOrderError(err error) bool {
	if err == nil {
		return false
	}
	return isNoInventoryOrderMessage(err.Error())
}

func isNoInventoryOrderResponse(resp *client.OrderResp) bool {
	return resp != nil && isNoInventoryOrderMessage(orderResponseMessage(resp))
}

func isNoInventoryOrderMessage(message string) bool {
	message = strings.ToLower(strings.TrimSpace(message))
	for _, marker := range []string{
		"无库存", "库存不足", "余票不足", "没有余票", "无余票", "无可售票", "票已售罄", "已售罄", "库存为0",
	} {
		if strings.Contains(message, strings.ToLower(marker)) {
			return true
		}
	}
	return false
}

func isRetryableOrderMessage(message string) bool {
	message = strings.ToLower(strings.TrimSpace(message))
	for _, marker := range []string{
		"未开售", "还未开售", "尚未开售", "暂未开售", "未到开票时间", "暂时无法访问", "稍后再来", "goodsinfol003", "开售时间未到", "售票尚未开始", "活动未开始", "即将开售",
		"排队中", "抢票中", "排队", "抢票人数过多",
		"请求过于频繁", "请求频繁", "访问频繁", "限流", "rate limit", "too many requests",
		"系统繁忙", "系统闹别扭", "稍后再试", "try again", "temporarily unavailable", "service unavailable",
	} {
		if strings.Contains(message, strings.ToLower(marker)) {
			return true
		}
	}
	return false
}

func orderResponseMessage(resp *client.OrderResp) string {
	if resp == nil {
		return "下单接口返回为空"
	}
	parts := []string{strings.TrimSpace(resp.Msg), strings.TrimSpace(resp.State), strings.TrimSpace(resp.Result.Message)}
	values := make([]string, 0, len(parts))
	for _, part := range parts {
		if part != "" {
			values = append(values, part)
		}
	}
	return strings.Join(values, " ")
}

func isRetryableOrderResponse(resp *client.OrderResp) bool {
	return isRetryableOrderMessage(orderResponseMessage(resp))
}

func retryDelay(cfg *config.System, attempt int) time.Duration {
	minInterval, maxInterval := 400, 2200
	if cfg != nil {
		if cfg.MinInterval > 0 {
			minInterval = cfg.MinInterval
		}
		if cfg.MaxInterval > 0 {
			maxInterval = cfg.MaxInterval
		}
	}
	if maxInterval < minInterval {
		maxInterval = minInterval
	}
	if minInterval < 300 {
		minInterval = 300
	}
	if maxInterval < 1000 {
		maxInterval = 1000
	}
	base := minInterval
	for i := 0; i < attempt && base < maxInterval; i++ {
		if base > maxInterval/2 {
			base = maxInterval
			break
		}
		base *= 2
	}
	jitter := base / 4
	low := base - jitter
	if low < minInterval {
		low = minInterval
	}
	high := base + jitter
	if high > maxInterval {
		high = maxInterval
	}
	interval := low
	if high > low {
		interval += rand.Intn(high - low + 1)
	}
	return time.Duration(interval) * time.Millisecond
}

func parseStartTime(value string) (time.Time, error) {
	value = strings.TrimSpace(value)
	loc := vars.TimeLocal
	if loc == nil {
		loc = time.Local
	}
	for _, layout := range []string{"2006-01-02 15:04:05.000", "2006-01-02 15:04:05", time.RFC3339Nano} {
		if parsed, err := time.ParseInLocation(layout, value, loc); err == nil {
			return parsed, nil
		}
	}
	return time.Time{}, fmt.Errorf("无法解析启动时间 %q", value)
}

func nonNegativeDuration(milliseconds int64) time.Duration {
	if milliseconds <= 0 {
		return 0
	}
	return time.Duration(milliseconds) * time.Millisecond
}

func sleepContext(ctx context.Context, duration time.Duration) bool {
	timer := time.NewTimer(duration)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func TimeSleep(cfg *config.System) {
	_ = sleepContext(context.Background(), retryDelay(cfg, 0))
}
