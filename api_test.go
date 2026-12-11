package dingtalk_test

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Drelf2018/dingtalk"
	"github.com/Drelf2018/req"
)

// roundTripFunc 把函数适配成 http.RoundTripper。
type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

// stub 记录一次被拦截的请求，并返回预设的响应体。
type stub struct {
	resp   string
	sent   []byte
	req    *http.Request
	called int
}

// newStub 把默认会话的传输层换成内存实现，避免测试访问网络。
func newStub(t *testing.T, resp string) *stub {
	t.Helper()
	s := &stub{resp: resp}
	restore := req.DefaultSession.Client.Transport
	t.Cleanup(func() { req.DefaultSession.Client.Transport = restore })
	req.DefaultSession.Client.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		s.called++
		data, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("读取请求体失败: %v", err)
		}
		s.sent = data
		s.req = r
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(strings.NewReader(s.resp)),
			Request:    r,
		}, nil
	})
	return s
}

// newErrorStub 让传输层直接返回错误。
func newErrorStub(t *testing.T, err error) {
	t.Helper()
	restore := req.DefaultSession.Client.Transport
	t.Cleanup(func() { req.DefaultSession.Client.Transport = restore })
	req.DefaultSession.Client.Transport = roundTripFunc(func(*http.Request) (*http.Response, error) {
		return nil, err
	})
}

// jsonBody 解析这次请求实际发出的 JSON 请求体。
func (s *stub) jsonBody(t *testing.T) map[string]json.RawMessage {
	t.Helper()
	if s.req == nil {
		t.Fatal("没有发出请求")
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(s.sent, &m); err != nil {
		t.Fatalf("请求体不是合法 JSON: %v (%s)", err, s.sent)
	}
	return m
}

func decodeJSON[T any](t *testing.T, raw json.RawMessage) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatalf("解析 JSON 失败: %v", err)
	}
	return v
}

// wantSign 按钉钉文档的算法重算签名，用来核对 Secret 处理器。
func wantSign(secret string, timestamp int64) string {
	mac := hmac.New(sha256.New, []byte(secret))
	fmt.Fprintf(mac, "%d\n%s", timestamp, secret)
	return base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

func TestSendBody(t *testing.T) {
	cases := []struct {
		name string
		msg  dingtalk.Msg
		key  string
	}{
		{"text", dingtalk.Text{Content: "hi"}, "text"},
		{"link", dingtalk.Link{Title: "t", Text: "x", MessageURL: "https://example.com"}, "link"},
		{"markdown", dingtalk.Markdown{Title: "t", Text: "x"}, "markdown"},
		{"actionCard", dingtalk.ActionCard{Title: "t", Text: "x", SingleTitle: "go", SingleURL: "https://example.com"}, "actionCard"},
		{"actionsCard", dingtalk.ActionsCard{Title: "t", Text: "x", Btns: []dingtalk.ActionCardBtn{{Title: "go", ActionURL: "https://example.com"}}}, "actionCard"},
		{"feedCard", dingtalk.FeedCard{Links: []dingtalk.FeedCardLink{{Title: "t", MessageURL: "https://example.com"}}}, "feedCard"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			api := &dingtalk.Send{
				Msg:         c.msg,
				AccessToken: "tok",
				MsgUUID:     "uuid-1",
				At:          dingtalk.At{IsAtAll: true},
			}
			r, err := req.NewSession().NewRequest(api)
			if err != nil {
				t.Fatalf("构造请求失败: %v", err)
			}
			var body map[string]json.RawMessage
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Fatalf("解析请求体失败: %v", err)
			}
			if got := decodeJSON[string](t, body["msgtype"]); got != c.key {
				t.Errorf("msgtype = %q，期望 %q", got, c.key)
			}
			if _, ok := body[c.key]; !ok {
				t.Errorf("请求体缺少 %q 字段", c.key)
			}
			if _, ok := body["msgUuid"]; !ok {
				t.Error("请求体缺少 msgUuid")
			}
			if _, ok := body["at"]; !ok {
				t.Error("请求体缺少 at")
			}
			if got := r.Header.Get("Content-Type"); got != "application/json" {
				t.Errorf("Content-Type = %q，期望 application/json", got)
			}
		})
	}
}

func TestSendRequest(t *testing.T) {
	api := &dingtalk.Send{Msg: dingtalk.Text{Content: "hi"}, AccessToken: "tok", Sign: "sig", Timestamp: 1700000000000}
	r, err := req.NewSession().NewRequest(api)
	if err != nil {
		t.Fatalf("构造请求失败: %v", err)
	}
	if r.Method != http.MethodPost {
		t.Errorf("method = %s，期望 POST", r.Method)
	}
	if r.URL.Host != "oapi.dingtalk.com" || r.URL.Path != "/robot/send" {
		t.Errorf("url = %s", r.URL)
	}
	q := r.URL.Query()
	if q.Get("access_token") != "tok" || q.Get("sign") != "sig" || q.Get("timestamp") != "1700000000000" {
		t.Errorf("query = %s", r.URL.RawQuery)
	}

	// 空的可选参数不应出现在 query 里
	api = &dingtalk.Send{Msg: dingtalk.Text{Content: "hi"}, AccessToken: "tok"}
	if r, err = req.NewSession().NewRequest(api); err != nil {
		t.Fatalf("构造请求失败: %v", err)
	}
	if q := r.URL.Query(); q.Has("sign") || q.Has("timestamp") {
		t.Errorf("空参数不应出现: %s", r.URL.RawQuery)
	}
}

func TestPostSendNilMessage(t *testing.T) {
	if _, err := dingtalk.PostSend("tok", nil); !errors.Is(err, dingtalk.ErrEmptyMsg) {
		t.Fatalf("err = %v，期望 ErrEmptyMsg", err)
	}
}

func TestPostSendSuccess(t *testing.T) {
	s := newStub(t, `{"errcode":0,"errmsg":"ok"}`)
	resp, err := dingtalk.PostSend("tok", dingtalk.Text{Content: "hi"}, dingtalk.UUID("uuid-1"))
	if err != nil {
		t.Fatalf("发送失败: %v", err)
	}
	if resp.ErrCode != 0 || resp.ErrMsg != "ok" {
		t.Errorf("resp = %+v", resp)
	}
	if s.called != 1 {
		t.Errorf("发出了 %d 次请求，期望 1 次", s.called)
	}
	if got := s.req.URL.Query().Get("access_token"); got != "tok" {
		t.Errorf("access_token = %q", got)
	}
	body := s.jsonBody(t)
	if got := decodeJSON[string](t, body["msgUuid"]); got != "uuid-1" {
		t.Errorf("msgUuid = %q", got)
	}
	if got := decodeJSON[struct {
		Content string `json:"content"`
	}](t, body["text"]); got.Content != "hi" {
		t.Errorf("text.content = %q", got.Content)
	}
}

func TestPostSendBusinessError(t *testing.T) {
	newStub(t, `{"errcode":310000,"errmsg":"boom"}`)
	resp, err := dingtalk.PostSend("tok", dingtalk.Text{Content: "hi"})
	var se *dingtalk.SendError
	if !errors.As(err, &se) {
		t.Fatalf("err = %v (%T)，期望 *SendError", err, err)
	}
	if se.ErrCode != 310000 || se.ErrMsg != "boom" || se.MsgType != dingtalk.MsgText {
		t.Errorf("SendError = %+v", se)
	}
	if want := "dingtalk: send text: boom (310000)"; err.Error() != want {
		t.Errorf("err = %q，期望 %q", err, want)
	}
	// 业务错误时响应体仍然有效
	if resp.ErrCode != 310000 || resp.ErrMsg != "boom" {
		t.Errorf("resp = %+v", resp)
	}
}

func TestPostSendTransportError(t *testing.T) {
	sentinel := errors.New("connection refused")
	newErrorStub(t, sentinel)
	_, err := dingtalk.PostSend("SUPERSECRET", dingtalk.Text{Content: "hi"})
	if err == nil {
		t.Fatal("应当返回错误")
	}
	if strings.Contains(err.Error(), "SUPERSECRET") {
		t.Errorf("错误信息泄漏了 access_token: %v", err)
	}
	if !errors.Is(err, sentinel) {
		t.Errorf("内层错误链丢失: %v", err)
	}
	if !strings.HasPrefix(err.Error(), "dingtalk: ") {
		t.Errorf("错误缺少统一前缀: %v", err)
	}
}

func TestGenerateSign(t *testing.T) {
	const secret = "SECtest"
	ts, sign, err := dingtalk.GenerateSign(secret)
	if err != nil {
		t.Fatalf("生成签名失败: %v", err)
	}
	if want := wantSign(secret, ts); sign != want {
		t.Errorf("签名 = %q，期望 %q", sign, want)
	}
	if d := time.Since(time.UnixMilli(ts)); d < 0 || d > time.Minute {
		t.Errorf("时间戳偏差过大: %v", d)
	}
}
