package client

import (
	"bytes"
	"encoding/json"
	"strconv"
)

type ShowStartCommonResp struct {
	State   string `json:"state"`
	Success bool   `json:"success"`
	Msg     string `json:"msg"`
	Status  int    `json:"status"`
	TraceID string `json:"traceId"`
}

type GetTokenResp struct {
	*ShowStartCommonResp
	Result struct {
		AccessToken struct {
			AccessToken string `json:"access_token"`
			Expire      int    `json:"expire"`
		} `json:"accessToken"`
		IDToken struct {
			IDToken string `json:"id_token"`
			Expire  int    `json:"expire"`
		} `json:"idToken"`
	} `json:"result"`
}

type ActivityDetailResp struct {
	*ShowStartCommonResp
	Result struct {
		ActivityID        int           `json:"activityId"`
		IsLogin           int           `json:"isLogin"`
		ActivityName      string        `json:"activityName"`
		Price             string        `json:"price"`
		ActivityLevel     int           `json:"activityLevel"`
		ActivityLevelName string        `json:"activityLevelName"`
		ShowTime          string        `json:"showTime"`
		ShowTimeType      int           `json:"showTimeType"`
		Avatar            string        `json:"avatar"`
		Album             []string      `json:"album"`
		Document          string        `json:"document"`
		SellIdentity      int           `json:"sellIdentity"`
		ActivityTag       string        `json:"activityTag"`
		Tags              string        `json:"tags"`
		Banner            []interface{} `json:"banner"`
		Music             []interface{} `json:"music"`
		ShowLetter        bool          `json:"showLetter"`
		WhetherWantTo     bool          `json:"whetherWantTo"`
		WantToNum         int           `json:"wantToNum"`
		Site              struct {
			ID        int     `json:"id"`
			Name      string  `json:"name"`
			Avatar    string  `json:"avatar"`
			Address   string  `json:"address"`
			Photo     string  `json:"photo"`
			Contact   string  `json:"contact"`
			Longitude float64 `json:"longitude"`
			Latitude  float64 `json:"latitude"`
			CityName  string  `json:"cityName"`
			UserType  int     `json:"userType"`
		} `json:"site"`
		Host []struct {
			ID               int    `json:"id"`
			Name             string `json:"name"`
			Avatar           string `json:"avatar"`
			UserType         int    `json:"userType"`
			ActivityRoleType int    `json:"activityRoleType"`
			IsCollect        int    `json:"isCollect"`
		} `json:"host"`
		UserInfos        []interface{} `json:"userInfos"`
		SessionUserInfos []struct {
			Title     string `json:"title"`
			SessionID int    `json:"sessionId"`
			Selected  int    `json:"selected"`
			IsEnd     int    `json:"isEnd"`
			UserInfos []struct {
				ID               int    `json:"id"`
				Name             string `json:"name"`
				Avatar           string `json:"avatar"`
				UserType         int    `json:"userType"`
				ActivityRoleType int    `json:"activityRoleType"`
				RoleType         int    `json:"roleType"`
				IsCollect        int    `json:"isCollect"`
			} `json:"userInfos"`
		} `json:"sessionUserInfos"`
		URL           string `json:"url"`
		Title         string `json:"title"`
		ShowStartTime int64  `json:"showStartTime"`
		ShowEndTime   int64  `json:"showEndTime"`
		GoodsList     []struct {
			GoodsID          int    `json:"goodsId"`
			GoodsName        string `json:"goodsName"`
			GoodsPoster      string `json:"goodsPoster"`
			BindName         string `json:"bindName"`
			Price            string `json:"price"`
			BuyGroupType     int    `json:"buyGroupType"`
			DeliveryTimeType int    `json:"deliveryTimeType"`
		} `json:"goodsList"`
		GoodsNum                 int           `json:"goodsNum"`
		RealName                 int           `json:"realName"`
		RealNameValidType        int           `json:"realNameValidType"`
		ShareActivityIds         []interface{} `json:"shareActivityIds"`
		SellTerminal             int           `json:"sellTerminal"`
		IsShowCollection         int           `json:"isShowCollection"`
		ServiceTemplateContent   string        `json:"serviceTemplateContent"`
		ServiceTemplateEnContent string        `json:"serviceTemplateEnContent"`
		BeginTimeConfirmed       int           `json:"beginTimeConfirmed"`
		Notices                  []interface{} `json:"notices"`
		Advertising              []interface{} `json:"advertising"`
		SquadStatus              int           `json:"squadStatus"`
		ServiceTemplates         []string      `json:"serviceTemplates"`
		StylesTopic              []struct {
			ID   int    `json:"id"`
			Name string `json:"name"`
		} `json:"stylesTopic"`
		Coupons        []interface{} `json:"coupons"`
		Labels         []interface{} `json:"labels"`
		DouyinStatus   int           `json:"douyinStatus"`
		IsPreAuth      int           `json:"isPreAuth"`
		PreAuthHelpURL string        `json:"preAuthHelpUrl"`
		PreAuthTips    string        `json:"preAuthTips"`
		OpenStrategy   int           `json:"openStrategy"`
	} `json:"result"`
}

type ActivityTicketListResp struct {
	*ShowStartCommonResp
	Result []*ActivityTicket `json:"result"`
}

type ActivityTicket struct {
	SessionName                 string        `json:"sessionName"`
	SessionID                   int           `json:"sessionId"`
	IsConfirmedStartTime        int           `json:"isConfirmedStartTime"`
	CommonPerformerDocumentType string        `json:"commonPerformerDocumentType"`
	IsSupportTransform          int           `json:"isSupportTransform"`
	TicketList                  []*TicketInfo `json:"ticketList"`
	TicketPriceList             []TicketPrice `json:"ticketPriceList"`
}

// TicketPrice groups all ticket records which share the same displayed price.
// A price is not a unique ticket identifier: the platform can expose multiple
// ticket records under the same price.
type TicketPrice struct {
	Price      string        `json:"price"`
	TicketList []*TicketInfo `json:"ticketList"`
}

type TicketInfo struct {
	TicketID                  string        `json:"ticketId"`
	TicketType                string        `json:"ticketType"`
	SellingPrice              string        `json:"sellingPrice"`
	IsUndetermined            int           `json:"isUndetermined"`
	CostPrice                 string        `json:"costPrice"`
	TicketNum                 int           `json:"ticketNum"`
	ValidateType              int           `json:"validateType"`
	Time                      string        `json:"time"`
	Instruction               string        `json:"instruction"`
	Countdown                 int           `json:"countdown"`
	RemainTicket              int           `json:"remainTicket"`
	SaleStatus                int           `json:"saleStatus"`
	ActivityID                int           `json:"activityId"`
	GoodType                  int           `json:"goodType"`
	Telephone                 string        `json:"telephone"`
	AreaCode                  string        `json:"areaCode"`
	LimitBuyNum               int           `json:"limitBuyNum"`
	CanBuyNum                 int           `json:"canBuyNum"`
	CityName                  string        `json:"cityName"`
	UnPayOrderNum             int           `json:"unPayOrderNum"`
	Type                      int           `json:"type"`
	PickupAddress             string        `json:"pickupAddress"`
	EntityMailInstruction     string        `json:"entityMailInstruction"`
	EntityPickupInstruction   string        `json:"entityPickupInstruction"`
	BuyType                   int           `json:"buyType"`
	CanAddGoods               int           `json:"canAddGoods"`
	TicketRecordStatus        int           `json:"ticketRecordStatus"`
	StartSellNoticeStatus     int           `json:"startSellNoticeStatus"`
	ShowRuleTip               bool          `json:"showRuleTip"`
	StartTime                 int64         `json:"startTime"`
	SessionID                 int           `json:"sessionId"`
	ShowTime                  string        `json:"showTime"`
	MemberNum                 int           `json:"memberNum"`
	Labels                    []interface{} `json:"labels"`
	EndTime                   string        `json:"endTime"`
	TransformNum              int           `json:"transformNum"`
	IsPreAuth                 int           `json:"isPreAuth"`
	ConfirmPreOrderDetailTips string        `json:"confirmPreOrderDetailTips"`
	PreBuyStatus              int           `json:"preBuyStatus"`
	PreBuyType                int           `json:"preBuyType"`
	PreBuyOrderID             string        `json:"preBuyOrderId"`
	AlternateLimitNum         int           `json:"alternateLimitNum"`
	GroupID                   int           `json:"groupId"`
	IsCommonPerformerList     int           `json:"isCommonPerformerList"`
}

type ConfirmPriceInfo struct {
	Price     float64 `json:"price"`
	OldPrice  float64 `json:"oldprice"`
	CollPrice float64 `json:"collprice"`
	DiscPrice float64 `json:"discprice"`
	OrderNo   string  `json:"orderno"`
}

type ConfirmResp struct {
	*ShowStartCommonResp
	Result struct {
		PriceInfo   *ConfirmPriceInfo `json:"priceInfo"`
		OrderInfoVo struct {
			Title         string `json:"title"`
			Poster        string `json:"poster"`
			SiteName      string `json:"siteName"`
			CityName      string `json:"cityName"`
			SessionID     int    `json:"sessionId"`
			ActivityID    int    `json:"activityId"`
			ShowTime      string `json:"showTime"`
			AreaCode      string `json:"areaCode"`
			Telephone     string `json:"telephone"`
			TicketPriceVo struct {
				TicketID                string  `json:"ticketId"`
				TicketName              string  `json:"ticketName"`
				Price                   float64 `json:"price"`
				TicketType              int     `json:"ticketType"`
				LimitBuyNum             int     `json:"limitBuyNum"`
				CanBuyNum               int     `json:"canBuyNum"`
				Instruction             string  `json:"instruction"`
				EntityMailInstruction   string  `json:"entityMailInstruction"`
				EntityPickupInstruction string  `json:"entityPickupInstruction"`
				PickupAddress           string  `json:"pickupAddress"`
				RemainTicket            int     `json:"remainTicket"`
				AlternateServiceFee     float64 `json:"alternateServiceFee"`
				TransformNum            int     `json:"transformNum"`
				DyPOIType               int     `json:"dyPOIType"`
			} `json:"ticketPriceVo"`
			RealName                    int    `json:"realName"`
			ValidateType                int    `json:"validateType"`
			BuyType                     int    `json:"buyType"`
			MemberNum                   int    `json:"memberNum"`
			SellAreaType                int    `json:"sellAreaType"`
			DouyinStatus                int    `json:"douyinStatus"`
			CommonPerformerDocumentType string `json:"commonPerformerDocumentType"`
			IsSupportTransform          int    `json:"isSupportTransform"`
			IsCommonPerformerList       int    `json:"isCommonPerformerList"`
		} `json:"orderInfoVo"`
		ActivityTips []string `json:"activityTips"`
	} `json:"result"`
}

type AdressListResp struct {
	*ShowStartCommonResp
	Result []struct {
		ID        int    `json:"id"`
		Address   string `json:"address"`
		IsDefault int    `json:"isDefault"`
	} `json:"result"`
}

type ViewerInfo struct {
	ID                 int    `json:"id"`
	UserID             int    `json:"userId"`
	CanBuy             int    `json:"canBuy"`
	Name               string `json:"name"`
	DocumentType       int    `json:"documentType"`
	DocumentTypeStr    string `json:"documentTypeStr"`
	ShowDocumentNumber string `json:"showDocumentNumber"`
	IsSelf             int    `json:"isSelf"`
}

type CpListResp struct {
	*ShowStartCommonResp
	Result []ViewerInfo `json:"result"`
}

type OrderListResp struct {
	*ShowStartCommonResp
	Result struct {
		CouponList   []interface{} `json:"couponList"`
		HelpURL      string        `json:"helpURL"`
		CanUseNum    int           `json:"canUseNum"`
		CanNotUseNum int           `json:"canNotUseNum"`
	} `json:"result"`
}

type OrderResp struct {
	*ShowStartCommonResp
	//DebugMsgInner struct {
	//	Db []struct {
	//		DbCost float64 `json:"dbCost"`
	//		SQL    string  `json:"sql"`
	//	} `json:"db"`
	//	Docheck [][][]int `json:"docheck"`
	//	HTTP    []struct {
	//		Body string `json:"body"`
	//		Cmd  string `json:"cmd"`
	//		Res  struct {
	//			Body   string `json:"body"`
	//			Status int    `json:"status"`
	//			Header struct {
	//				ContentLength int    `json:"Content-Length"`
	//				ContentType   string `json:"Content-Type"`
	//			} `json:"header"`
	//			Truncated bool `json:"truncated"`
	//		} `json:"res"`
	//		Cost int `json:"cost"`
	//	} `json:"http"`
	//	Redis []struct {
	//		Key  []string `json:"key"`
	//		Cmd  string   `json:"cmd"`
	//		Cost float64  `json:"cost"`
	//	} `json:"redis"`
	//} `json:"debugMsgInner"`
	Result OrderResult `json:"result"`
}

// OrderResult is deliberately tolerant because the order endpoints have
// returned an object, a scalar (for example result: 1), and an object with
// orderSn/orderId in different flows. A scalar response must never be treated
// as a JSON decoding failure followed by an automatic duplicate submission.
type OrderResult struct {
	OrderJobKey  string
	OrderSn      string
	OrderID      string
	Sleep        float64
	CoreOrderKey string
	SleepExpire  float64
	Message      string
	Raw          json.RawMessage
}

func (r *OrderResult) UnmarshalJSON(data []byte) error {
	*r = OrderResult{Raw: append(json.RawMessage(nil), data...)}
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return nil
	}

	if trimmed[0] != '{' {
		r.Message = flexibleString(trimmed)
		return nil
	}

	var fields map[string]json.RawMessage
	if err := json.Unmarshal(trimmed, &fields); err != nil {
		return err
	}
	r.OrderJobKey = flexibleString(fields["orderJobKey"])
	r.OrderSn = flexibleString(fields["orderSn"])
	r.OrderID = flexibleString(fields["orderId"])
	r.CoreOrderKey = flexibleString(fields["coreOrderKey"])
	r.Message = flexibleString(fields["message"])
	if r.Message == "" {
		r.Message = flexibleString(fields["msg"])
	}
	r.Sleep = flexibleFloat(fields["sleep"])
	r.SleepExpire = flexibleFloat(fields["sleepExipre"])
	if r.SleepExpire == 0 {
		r.SleepExpire = flexibleFloat(fields["sleepExpire"])
	}
	return nil
}

type OrderCoreResp struct {
	*ShowStartCommonResp
	Result interface{} `json:"result"`
	//Result struct {
	//	OrderJobKey string `json:"orderJobKey"`
	//} `json:"result"`
}

type GetOrderResultResp struct {
	*ShowStartCommonResp
	//DebugMsgInner struct {
	//	Redis []struct {
	//		Key  string  `json:"key"`
	//		Cmd  string  `json:"cmd"`
	//		Cost float64 `json:"cost"`
	//	} `json:"redis"`
	//} `json:"debugMsgInner"`
	Result OrderResult `json:"result"`
}

func flexibleString(data json.RawMessage) string {
	if len(data) == 0 || bytes.Equal(bytes.TrimSpace(data), []byte("null")) {
		return ""
	}
	var value string
	if json.Unmarshal(data, &value) == nil {
		return value
	}
	var number json.Number
	if json.Unmarshal(data, &number) == nil {
		return number.String()
	}
	return string(bytes.TrimSpace(data))
}

func flexibleFloat(data json.RawMessage) float64 {
	if len(data) == 0 {
		return 0
	}
	var number float64
	if json.Unmarshal(data, &number) == nil {
		return number
	}
	value := flexibleString(data)
	parsed, _ := strconv.ParseFloat(value, 64)
	return parsed
}
