package client

import (
	"context"
	"fmt"
	"github.com/staparx/go_showstart/config"
	"github.com/staparx/go_showstart/util"
	"github.com/staparx/go_showstart/vars"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

type ClientHeaderConfig struct {
	Sign        string `json:"sign"`
	Token       string `json:"token"`
	Cookie      string `json:"cookie"`
	Cdeviceinfo string `json:"cdeviceinfo"`
	Cdeviceno   string `json:"cdeviceno"`
	Crpsign     string `json:"crpsign"`
	Crtraceid   string `json:"crtraceid"`
	Csappid     string `json:"csappid"`
	Cterminal   string `json:"cterminal"`
	Cusat       string `json:"cusat"` //对应accessToken
	Cusid       string `json:"cusid"`
	Cusit       string `json:"cusit"` //对应idToken
	Cusname     string `json:"cusname"`
	Cusut       string `json:"cusut"`
	Cuuserref   string `json:"cuuserref"`
	Cversion    string `json:"cversion"`
	StFlpv      string `json:"st_flpv"`
}

type ShowStartClient struct {
	BashUrl string
	client  *http.Client
	*ClientHeaderConfig
	clockMu      sync.RWMutex
	serverOffset time.Duration
}

func NewShowStartClient(ctx context.Context, cfg *config.Showstart) ShowStartIface {

	c := &ShowStartClient{
		BashUrl: "https://wap.showstart.com/v3",
		client:  &http.Client{},
		ClientHeaderConfig: &ClientHeaderConfig{
			Sign:        cfg.Sign,
			Token:       cfg.Token,
			Cdeviceinfo: cfg.Cdeviceinfo,
			Cdeviceno:   cfg.Token,
			Csappid:     cfg.Cterminal,
			Cterminal:   cfg.Cterminal,
			Cusid:       cfg.Cusid,
			StFlpv:      cfg.StFlpv,
			Cversion:    cfg.Cversion,
			Cuuserref:   cfg.Token,
			Cusname:     cfg.Cusname,
			Cookie:      cfg.Cookie,
			Cusut:       cfg.Sign,
		},
	}

	return c
}

func (c *ShowStartClient) Post(ctx context.Context, path string, body string) ([]byte, error) {
	req, err := c.NewRequest(ctx, "POST", path, body)
	if err != nil {
		return nil, err
	}

	requestStarted := time.Now().UTC()
	res, err := c.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	c.observeServerDate(res.Header.Get("Date"), requestStarted, time.Now().UTC())
	result, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, err
	}

	return result, nil
}

// ServerNow returns local wall-clock time adjusted by the latest HTTP Date
// header observed from ShowStart. It is intentionally best-effort: when the
// server or a proxy omits Date, the offset remains unchanged (normally zero).
func (c *ShowStartClient) ServerNow() time.Time {
	c.clockMu.RLock()
	offset := c.serverOffset
	c.clockMu.RUnlock()
	return time.Now().Add(offset)
}

func (c *ShowStartClient) ServerClockOffset() time.Duration {
	c.clockMu.RLock()
	defer c.clockMu.RUnlock()
	return c.serverOffset
}

func (c *ShowStartClient) observeServerDate(value string, requestStarted, responseReceived time.Time) {
	if strings.TrimSpace(value) == "" {
		return
	}
	serverTime, err := http.ParseTime(value)
	if err != nil {
		return
	}
	midpoint := requestStarted.Add(responseReceived.Sub(requestStarted) / 2)
	offset := serverTime.Sub(midpoint)
	c.clockMu.Lock()
	c.serverOffset = offset
	c.clockMu.Unlock()
}

func (c *ShowStartClient) NewRequest(ctx context.Context, method, path string, body string) (*http.Request, error) {
	traceId := util.GenerateTraceId(32)
	if need, ok := vars.EncryptPathMap[path]; ok && need {

		// 加密
		encrypt, err := util.AESEncrypt(body, util.GenerateKey(traceId, c.Token))
		if err != nil {
			return nil, err
		}

		body = fmt.Sprintf(`{"q":"%s"}`, encrypt)
	}

	crpsign := util.GenerateSign(&util.GenerateSignReq{
		Path:      path,
		Data:      body,
		Cusat:     c.Cusat,
		Sign:      c.Sign,
		Cusit:     c.Cusit,
		Cusid:     c.Cusid,
		TraceId:   traceId,
		Token:     c.Token,
		Cterminal: c.Cterminal,
	})

	req, err := http.NewRequest(method, c.BashUrl+path, strings.NewReader(body))
	if err != nil {
		return nil, err
	}

	// The current WAP interceptor always sends JSON and includes these two
	// tracking headers, even when their values are empty.  The v2 confirmation
	// endpoint is stricter than the legacy endpoint about the content type.
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Origin", "https://wap.showstart.com")
	req.Header.Set("Referer", "https://wap.showstart.com/")
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/138.0.0.0 Safari/537.36")
	req.Header.Set("ctrackpath", "")
	req.Header.Set("csourcepath", "")
	req.Header.Add("cookie", c.Cookie)
	req.Header.Add("cdeviceinfo", c.Cdeviceinfo)
	req.Header.Add("cdeviceno", c.Cdeviceno)
	req.Header.Add("cusut", c.Cusut)
	req.Header.Add("csappid", c.Csappid)
	req.Header.Add("cterminal", c.Cterminal)
	req.Header.Add("cusid", c.Cusid)
	req.Header.Add("cusname", c.Cusname)
	req.Header.Add("cuuserref", c.Cuuserref)
	req.Header.Add("cversion", c.Cversion)
	req.Header.Add("st_flpv", c.StFlpv)
	req.Header.Add("crtraceid", traceId)
	req.Header.Add("crpsign", crpsign)

	if c.Cusat == "" {
		req.Header.Add("cusat", "nil")
	} else {
		req.Header.Add("cusat", c.Cusat)
	}

	if c.Cusit == "" {
		req.Header.Add("cusit", "nil")
	} else {
		req.Header.Add("cusit", c.Cusit)
	}

	return req, nil
}
