package main

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"math"
	"os"
	"strconv"
	"strings"

	"github.com/staparx/go_showstart/client"
	"github.com/staparx/go_showstart/config"
	"github.com/staparx/go_showstart/log"
	"github.com/staparx/go_showstart/vars"
	"go.uber.org/zap"
)

type ValidateService struct {
	cfg *config.Config
}

func NewValidateService(ctx context.Context, cfg *config.Config) *ValidateService {
	return &ValidateService{
		cfg: cfg,
	}
}

type buyTicket struct {
	ActivityName                string             `json:"activityName"`
	SessionName                 string             `json:"sessionName"`
	SessionID                   int                `json:"sessionId"`
	IsConfirmedStartTime        int                `json:"isConfirmedStartTime"`
	CommonPerformerDocumentType string             `json:"commonPerformerDocumentType"`
	IsSupportTransform          int                `json:"isSupportTransform"`
	Ticket                      *client.TicketInfo `json:"ticket"`
}

func chooseTicket(price client.TicketPrice, requestedID, requestedType string) (*client.TicketInfo, error) {
	if len(price.TicketList) == 0 {
		return nil, fmt.Errorf("票价 %s 没有可用票档记录", price.Price)
	}

	if requestedID != "" {
		for _, ticket := range price.TicketList {
			if ticket != nil && ticket.TicketID == requestedID {
				return ticket, nil
			}
		}
		return nil, fmt.Errorf("票价 %s 中未找到 ticket_id=%s", price.Price, requestedID)
	}
	if requestedType != "" {
		for _, ticket := range price.TicketList {
			if ticket != nil && ticket.TicketType == requestedType {
				return ticket, nil
			}
		}
		return nil, fmt.Errorf("票价 %s 中未找到 ticket_type=%s", price.Price, requestedType)
	}
	if len(price.TicketList) == 1 {
		return price.TicketList[0], nil
	}
	return nil, fmt.Errorf("票价 %s 对应 %d 个票档，请在配置中填写 ticket_id 或 ticket_type", price.Price, len(price.TicketList))
}

func buildBuyTicket(activityName string, session *client.ActivityTicket, ticket *client.TicketInfo) *buyTicket {
	return &buyTicket{
		ActivityName:                activityName,
		SessionName:                 session.SessionName,
		SessionID:                   session.SessionID,
		IsConfirmedStartTime:        session.IsConfirmedStartTime,
		CommonPerformerDocumentType: session.CommonPerformerDocumentType,
		IsSupportTransform:          session.IsSupportTransform,
		Ticket:                      ticket,
	}
}

func samePrice(left, right string) bool {
	leftValue, leftErr := strconv.ParseFloat(strings.TrimSpace(left), 64)
	rightValue, rightErr := strconv.ParseFloat(strings.TrimSpace(right), 64)
	if leftErr == nil && rightErr == nil {
		return math.Abs(leftValue-rightValue) < 0.000001
	}
	return strings.TrimSpace(left) == strings.TrimSpace(right)
}

type ticketChoice struct {
	session *client.ActivityTicket
	price   client.TicketPrice
	ticket  *client.TicketInfo
}

func collectTicketChoices(ticketList []*client.ActivityTicket) []ticketChoice {
	choices := make([]ticketChoice, 0)
	for _, session := range ticketList {
		if session == nil {
			continue
		}
		for _, price := range session.TicketPriceList {
			for _, ticket := range price.TicketList {
				if ticket != nil {
					choices = append(choices, ticketChoice{session: session, price: price, ticket: ticket})
				}
			}
		}
	}
	return choices
}

func ticketChoicePrice(choice ticketChoice) float64 {
	for _, value := range []string{choice.price.Price, choice.ticket.SellingPrice, choice.ticket.CostPrice} {
		if parsed, err := strconv.ParseFloat(strings.TrimSpace(value), 64); err == nil {
			return parsed
		}
	}
	return -math.MaxFloat64
}

func ticketChoiceIsTargetable(choice ticketChoice) bool {
	switch choice.ticket.SaleStatus {
	case 3, 5, 6, 7, 9, 12, 13, 14, 15:
		return false
	default:
		return true
	}
}

func defaultTicketChoiceIndex(choices []ticketChoice) int {
	if len(choices) == 0 {
		return -1
	}

	bestIndex := -1
	bestPrice := -math.MaxFloat64
	bestTargetable := false
	for index, choice := range choices {
		targetable := ticketChoiceIsTargetable(choice)
		price := ticketChoicePrice(choice)
		if bestIndex == -1 ||
			(targetable && !bestTargetable) ||
			(targetable == bestTargetable && price > bestPrice) {
			bestIndex = index
			bestPrice = price
			bestTargetable = targetable
		}
	}
	return bestIndex
}

func ticketChoiceStatus(ticket *client.TicketInfo) string {
	if status, ok := vars.SaleStatusMap[ticket.SaleStatus]; ok {
		return status
	}
	return fmt.Sprintf("状态%d", ticket.SaleStatus)
}

func ticketChoiceLabel(choice ticketChoice, index int) string {
	price := strings.TrimSpace(choice.price.Price)
	if price == "" {
		price = strings.TrimSpace(choice.ticket.SellingPrice)
	}
	ticketType := strings.TrimSpace(choice.ticket.TicketType)
	if ticketType == "" {
		ticketType = "未标注票档"
	}
	return fmt.Sprintf("%d. %s | %s | ￥%s | 剩余%d | 可购%d | %s | ticket_id=%s",
		index+1,
		strings.TrimSpace(choice.session.SessionName),
		ticketType,
		price,
		choice.ticket.RemainTicket,
		choice.ticket.CanBuyNum,
		ticketChoiceStatus(choice.ticket),
		choice.ticket.TicketID,
	)
}

func selectTicketFromReader(reader io.Reader, writer io.Writer, activityName string, choices []ticketChoice) (*ticketChoice, error) {
	if len(choices) == 0 {
		return nil, fmt.Errorf("接口没有返回可选择的票档")
	}
	defaultIndex := defaultTicketChoiceIndex(choices)
	if defaultIndex < 0 || defaultIndex >= len(choices) {
		return nil, fmt.Errorf("未能确定默认票档")
	}

	fmt.Fprintf(writer, "\n🎫活动：%s\n", activityName)
	fmt.Fprintln(writer, "请选择票档（直接回车默认选择最贵的可用票档）：")
	for index, choice := range choices {
		marker := "  "
		if index == defaultIndex {
			marker = "→ "
		}
		fmt.Fprintf(writer, "%s%s\n", marker, ticketChoiceLabel(choice, index))
	}

	input := bufio.NewReader(reader)
	for {
		fmt.Fprintf(writer, "请输入票档序号（默认%d）：", defaultIndex+1)
		line, err := input.ReadString('\n')
		value := strings.TrimSpace(line)
		if value == "" {
			if err == nil || err == io.EOF {
				return &choices[defaultIndex], nil
			}
			return nil, err
		}
		selected, parseErr := strconv.Atoi(value)
		if parseErr == nil && selected >= 1 && selected <= len(choices) {
			return &choices[selected-1], nil
		}
		if err != nil && err != io.EOF {
			return nil, err
		}
		fmt.Fprintf(writer, "票档序号无效，请输入 1-%d。\n", len(choices))
		if err == io.EOF {
			return nil, fmt.Errorf("输入结束且票档序号无效")
		}
	}
}

func selectTicketInteractively(activityName string, ticketList []*client.ActivityTicket) (*buyTicket, error) {
	choices := collectTicketChoices(ticketList)
	choice, err := selectTicketFromReader(os.Stdin, os.Stdout, activityName, choices)
	if err != nil {
		return nil, err
	}
	return buildBuyTicket(activityName, choice.session, choice.ticket), nil
}

// ValidateSystem 前置检查操作
func (s *ValidateService) ValidateSystem(ctx context.Context) ([]*buyTicket, error) {
	c := client.NewShowStartClient(ctx, s.cfg.Showstart)

	activityId := s.cfg.Ticket.ActivityId

	err := c.GetToken(ctx)
	if err != nil {
		log.Logger.Error("获取登陆token失败", zap.Error(err))
		return nil, err
	}
	log.Logger.Info("👌获取登陆token成功")

	log.Logger.Info("🏃正在查询活动详情信息...")
	//获取活动详情
	detail, err := c.ActivityDetail(ctx, activityId)
	if err != nil {
		log.Logger.Error("❌ 查询活动详情信息失败", zap.Error(err))
		return nil, err
	}
	log.Logger.Info("🎯查询到activity_id对应的活动名称为:")
	log.Logger.Info("==============================================")
	log.Logger.Info(detail.Result.ActivityName)
	log.Logger.Info("==============================================")

	//查询票务信息
	log.Logger.Info("🏃正在查询活动的票务信息...")
	ticketList, err := c.ActivityTicketList(ctx, activityId)
	if err != nil {
		log.Logger.Error("❌ 查询活动票务信息失败", zap.Error(err))
		return nil, err
	}
	if err := prepareViewerSelectionFromTerminal(ctx, c, s.cfg); err != nil {
		if s.cfg.System.IsReadOnly() {
			log.Logger.Warn("⚠️ read_only 模式无法准备备用观演人，继续读取活动和票档", zap.Error(err))
		} else {
			return nil, err
		}
	}

	var buyTicketList []*buyTicket
	if s.cfg.Ticket.IsInteractiveSelection() {
		selected, selectErr := selectTicketInteractively(detail.Result.ActivityName, ticketList.Result)
		if selectErr != nil {
			return nil, selectErr
		}
		buyTicketList = append(buyTicketList, selected)
		log.Logger.Info("🎯已启用交互选票：直接回车将使用最贵的可用票档")
	} else {
		// 按配置顺序查找票务信息
		for _, ticket := range s.cfg.Ticket.List {
			for _, result := range ticketList.Result {
				//找到对应的场次
				if DelectStringBlank(result.SessionName) == DelectStringBlank(ticket.Session) {
					//找到对应的票价
					for _, ticketPrice := range result.TicketPriceList {
						if samePrice(ticket.Price, ticketPrice.Price) {
							selected, selectErr := chooseTicket(ticketPrice, ticket.TicketID, ticket.TicketType)
							if selectErr != nil {
								return nil, selectErr
							}
							buyTicketList = append(buyTicketList, buildBuyTicket(detail.Result.ActivityName, result, selected))
						}
					}
				}
			}
		}
	}
	if len(buyTicketList) == 0 {
		log.Logger.Error("❌ 配置匹配票档失败！在场次中未找寻到对应票价的信息")
		log.Logger.Info("🎯进入手动匹配模式，请根据以下信息进行匹配:")
		// return nil, errors.New("匹配票档失败！在场次中未找寻到对应票价的信息")

		selectedSession := 0
		if len(ticketList.Result) == 1 {
			log.Logger.Info("🎯仅有一个场次，默认匹配，场次名为:" + ticketList.Result[0].SessionName)
		} else {
			log.Logger.Info("🎯有多个场次，请手动匹配")
			for index, session := range ticketList.Result {
				log.Logger.Info(fmt.Sprintf("🎯场次%d：%s", index+1, session.SessionName))
			}
			log.Logger.Info("🎯请输入场次序号:")
			fmt.Scanln(&selectedSession)
			selectedSession--
		}
		if selectedSession < 0 || selectedSession >= len(ticketList.Result) {
			return nil, fmt.Errorf("场次序号无效：%d", selectedSession+1)
		}

		session := ticketList.Result[selectedSession]
		selectedPrice := 0
		if len(session.TicketPriceList) == 1 {
			log.Logger.Info("🎯仅有一个票价，默认匹配，票价为:" + session.TicketPriceList[0].Price)
		} else {
			log.Logger.Info("🎯有多个票价，请手动匹配")
			for index, ticketPrice := range session.TicketPriceList {
				log.Logger.Info(fmt.Sprintf("🎯票价%d：%s", index+1, ticketPrice.Price))
			}
			log.Logger.Info("🎯请输入票价序号:")
			fmt.Scanln(&selectedPrice)
			selectedPrice--
		}
		if selectedPrice < 0 || selectedPrice >= len(session.TicketPriceList) {
			return nil, fmt.Errorf("票价序号无效：%d", selectedPrice+1)
		}

		price := session.TicketPriceList[selectedPrice]
		selectedTicket, selectErr := chooseTicket(price, "", "")
		if selectErr != nil {
			return nil, selectErr
		}
		if err := config.SaveCfg(session.SessionName, price.Price); err != nil {
			log.Logger.Error("❌ 保存手动匹配配置信息失败", zap.Error(err))
		} else {
			log.Logger.Info("🎯保存手动匹配配置信息成功")
		}
		buyTicketList = append(buyTicketList, buildBuyTicket(detail.Result.ActivityName, session, selectedTicket))
	}

	log.Logger.Info("🎫获取票务信息成功，系统将按照以下优先级进行抢购:")
	log.Logger.Info("==============================================")
	var startTime int64 = math.MaxInt64
	for _, v := range buyTicketList {
		log.Logger.Info(fmt.Sprintf("%s - %s - %s", v.SessionName, v.Ticket.TicketType, v.Ticket.CostPrice))
		startTime = int64(math.Min(float64(startTime), float64(v.Ticket.StartTime)))
	}
	log.Logger.Info("==============================================")

	return buyTicketList, nil
}

// DelectStringBlank 函数移除字符串中的所有空格
func DelectStringBlank(s string) string {
	return strings.ReplaceAll(s, " ", "")
}
