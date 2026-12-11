package dingtalk_test

import (
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Drelf2018/dingtalk"
)

func TestSecret(t *testing.T) {
	s := &dingtalk.Send{}
	if err := dingtalk.Secret("SECtest")(s); err != nil {
		t.Fatalf("设置签名失败: %v", err)
	}
	if s.Timestamp == 0 || s.Sign == "" {
		t.Fatalf("没有生成签名: %+v", s)
	}
	if want := wantSign("SECtest", s.Timestamp); s.Sign != want {
		t.Errorf("签名 = %q，期望 %q", s.Sign, want)
	}
}

func TestUUID(t *testing.T) {
	s := &dingtalk.Send{}
	if err := dingtalk.UUID("uuid-1")(s); err != nil {
		t.Fatalf("设置幂等 ID 失败: %v", err)
	}
	if s.MsgUUID != "uuid-1" {
		t.Errorf("MsgUUID = %q", s.MsgUUID)
	}
}

func TestAt(t *testing.T) {
	s := &dingtalk.Send{}
	dingtalk.AtAll(s)
	if !s.At.IsAtAll {
		t.Error("AtAll 没有设置 IsAtAll")
	}

	s = &dingtalk.Send{}
	if err := dingtalk.AtMobile("13800000000")(s); err != nil {
		t.Fatalf("AtMobile 失败: %v", err)
	}
	if len(s.At.AtMobiles) != 1 || s.At.AtMobiles[0] != "13800000000" {
		t.Errorf("AtMobiles = %v", s.At.AtMobiles)
	}

	s = &dingtalk.Send{}
	if err := dingtalk.AtUserID("user-1")(s); err != nil {
		t.Fatalf("AtUserID 失败: %v", err)
	}
	if len(s.At.AtUserIDs) != 1 || s.At.AtUserIDs[0] != "user-1" {
		t.Errorf("AtUserIDs = %v", s.At.AtUserIDs)
	}
}

func TestUpdateMsg(t *testing.T) {
	s := &dingtalk.Send{Msg: dingtalk.Text{Content: "a"}}
	err := dingtalk.UpdateMsg(func(m dingtalk.Text) dingtalk.Text {
		m.Content += "b"
		return m
	})(s)
	if err != nil {
		t.Fatalf("更新消息失败: %v", err)
	}
	if got := s.Msg.(dingtalk.Text).Content; got != "ab" {
		t.Errorf("Content = %q，期望 ab", got)
	}

	// 泛型类型与当前消息不一致时应报错
	err = dingtalk.UpdateMsg(func(m dingtalk.Markdown) dingtalk.Markdown { return m })(s)
	if err == nil {
		t.Fatal("类型不匹配应当报错")
	}
	if !strings.Contains(err.Error(), "invalid msg type") {
		t.Errorf("err = %v", err)
	}
}

func TestLimiter(t *testing.T) {
	window := time.Now().Truncate(time.Minute)
	h := dingtalk.Limiter(2)
	for i := 0; i < 2; i++ {
		if err := h(&dingtalk.Send{}); err != nil {
			t.Fatalf("第 %d 次应放行: %v", i+1, err)
		}
	}
	if !time.Now().Truncate(time.Minute).Equal(window) {
		t.Skip("测试跨过了分钟边界")
	}
	err := h(&dingtalk.Send{})
	if !errors.Is(err, dingtalk.ErrRateLimit) {
		t.Fatalf("第 3 次应返回 ErrRateLimit，实际: %v", err)
	}
	if err.Error() != "dingtalk: rate limit exceeded: 2/min" {
		t.Errorf("错误信息 = %q", err)
	}
}

func TestLimiterUnlimited(t *testing.T) {
	h := dingtalk.Limiter(0)
	for i := 0; i < 100; i++ {
		if err := h(&dingtalk.Send{}); err != nil {
			t.Fatalf("limit 非正不应限流: %v", err)
		}
	}
}

func TestLimiterConcurrent(t *testing.T) {
	window := time.Now().Truncate(time.Minute)
	h := dingtalk.Limiter(2)
	var allowed int64
	var wg sync.WaitGroup
	for i := 0; i < 64; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := h(&dingtalk.Send{}); err == nil {
				atomic.AddInt64(&allowed, 1)
			}
		}()
	}
	wg.Wait()
	if !time.Now().Truncate(time.Minute).Equal(window) {
		t.Skip("测试跨过了分钟边界")
	}
	if allowed != 2 {
		t.Fatalf("放行 %d 次，期望 2 次", allowed)
	}
}
