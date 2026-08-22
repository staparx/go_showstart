package main

import (
	"errors"
	"testing"
	"time"
)

func TestCredentialMonitorDelayHasTwoMinuteBaseAndBoundedJitter(t *testing.T) {
	min := credentialMonitorInterval
	max := credentialMonitorInterval + credentialMonitorJitter
	for i := 0; i < 100; i++ {
		delay := credentialMonitorDelay()
		if delay < min || delay > max {
			t.Fatalf("delay = %s, want within [%s, %s]", delay, min, max)
		}
	}
	if credentialMonitorJitter <= 0 || max <= time.Duration(0) {
		t.Fatal("invalid credential monitor interval configuration")
	}
}

func TestDefinitiveCredentialErrorClassification(t *testing.T) {
	if !isDefinitiveCredentialError(errors.New("活动详情显示当前账号未登录或登录凭据已失效")) {
		t.Fatal("explicit login invalidation should be definitive")
	}
	if isDefinitiveCredentialError(errors.New("账号观演人接口校验失败：请求超时")) {
		t.Fatal("network timeout should remain retryable")
	}
}
