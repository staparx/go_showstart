package main

import (
	"context"
	"fmt"
	"math/rand"
	"strings"
	"time"

	"github.com/staparx/go_showstart/client"
	"github.com/staparx/go_showstart/config"
	"github.com/staparx/go_showstart/log"
	"go.uber.org/zap"
)

const (
	credentialMonitorInterval = 2 * time.Minute
	credentialMonitorJitter   = 30 * time.Second
)

// credentialMonitorDelay keeps the periodic checks away from a fixed cadence.
// The jitter is deliberately bounded so it remains a liveness check rather
// than an additional source of load near the ticket opening time.
func credentialMonitorDelay() time.Duration {
	return credentialMonitorInterval + time.Duration(rand.Int63n(int64(credentialMonitorJitter)+1))
}

func isDefinitiveCredentialError(err error) bool {
	if err == nil {
		return false
	}
	message := strings.ToLower(err.Error())
	for _, marker := range []string{
		"未登录", "登录过期", "重新登录", "凭据已失效", "凭据失效", "token-expire-at",
	} {
		if strings.Contains(message, strings.ToLower(marker)) {
			return true
		}
	}
	return false
}

// startCredentialMonitor runs one account-authenticated check at a time. It
// uses a separate client from the order client because GetToken updates the
// short-lived access/id tokens in memory and must not race with order calls.
func startCredentialMonitor(ctx context.Context, cfg *config.Config, activityID int) {
	if cfg == nil || cfg.Showstart == nil {
		return
	}

	monitorClient := client.NewShowStartClient(ctx, cfg.Showstart)
	go func() {
		delay := credentialMonitorDelay()
		timer := time.NewTimer(delay)
		defer timer.Stop()

		for {
			select {
			case <-ctx.Done():
				return
			case <-timer.C:
				log.Logger.Info(fmt.Sprintf("🔁后台登录凭据检查开始（距上次约%s）", delay))
				if err := verifySessionCredentials(ctx, monitorClient, activityID); err != nil {
					if isDefinitiveCredentialError(err) {
						reportOrderError(fmt.Errorf("后台登录凭据检查失败，已停止自动抢票：%w", err))
						return
					}
					log.Logger.Warn("⚠️ 后台登录凭据检查暂时失败，将在下一周期重试", zap.Error(err))
					delay = credentialMonitorDelay()
					timer.Reset(delay)
					continue
				}

				delay = credentialMonitorDelay()
				log.Logger.Info(fmt.Sprintf("✅后台登录凭据有效，下次检查约在%s后", delay))
				timer.Reset(delay)
			}
		}
	}()
}
