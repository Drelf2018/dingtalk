package dingtalk

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/Drelf2018/req"
	"github.com/Drelf2018/req/method"
)

// At 被@的群成员信息
type At struct {
	IsAtAll   bool     `json:"isAtAll,omitempty"`   // 是否@所有人
	AtMobiles []string `json:"atMobiles,omitempty"` // 被@的群成员手机号
	AtUserIDs []string `json:"atUserIds,omitempty"` // 被@的群成员 userId
}

// Send 自定义机器人发送群消息
type Send struct {
	// 要发送的消息，不可为空
	Msg Msg

	// 自定义机器人调用接口的凭证
	AccessToken string `req:"query"`

	// 使用时间戳和密钥生成的加密签名
	Sign string `req:"query,omitempty"`

	// 开发者服务内当前系统时间戳，单位是毫秒，与请求调用时间误差不能超过 1 小时
	Timestamp int64 `req:"query,omitempty"`

	// 消息幂等，发消息时接口调用超时或未知错误等报错，开发者可使用同一个消息幂等重试，避免重复发出消息
	MsgUUID string `req:"body:msgUuid,omitempty"`

	// 被@的群成员信息
	At At `req:"body,omitempty"`
}

func (*Send) Method() string {
	return http.MethodPost
}

func (*Send) RawURL() string {
	return "https://oapi.dingtalk.com/robot/send"
}

var _ req.API = (*Send)(nil)

// ErrEmptyMsg 发送请求时未提供消息
var ErrEmptyMsg = errors.New("dingtalk: empty message")

func (s *Send) Body(ctx context.Context, api method.API, reader method.CookieReader, body []method.Field) (io.Reader, http.Header, error) {
	if s.Msg == nil {
		return nil, nil, ErrEmptyMsg
	}
	m, err := method.MakeMap(ctx, api, reader, body)
	if err != nil {
		return nil, nil, err
	}
	m["msgtype"] = s.Msg.Type()
	m[string(s.Msg.Type())] = s.Msg
	r, err := method.NewJSONReader(m)
	if err != nil {
		return nil, nil, err
	}
	return r, method.ContentType("application/json"), nil
}

var _ method.APIBody = (*Send)(nil)

// GenerateSign 生成加密时间戳和签名，加签的方式是将时间戳和密钥当做签名字符串，
// 开发者服务内当前系统时间戳，单位是毫秒，与请求调用时间误差不能超过 1 小时，
// 使用 HmacSHA256 算法计算签名，然后进行 Base64 编码，得到最终的签名。
func GenerateSign(secret string) (int64, string, error) {
	hmacSHA256 := hmac.New(sha256.New, []byte(secret))
	timestamp := time.Now().UnixNano() / int64(time.Millisecond)
	_, err := fmt.Fprintf(hmacSHA256, "%d\n%s", timestamp, secret)
	if err != nil {
		return 0, "", fmt.Errorf("dingtalk: generate signature: %w", err)
	}
	return timestamp, base64.StdEncoding.EncodeToString(hmacSHA256.Sum(nil)), nil
}

// 发送消息接口的前处理器，可以用来更新消息、生成加密签名、设置消息幂等、设置@等
type SendHandler func(*Send) error

// UpdateMsg 更新消息
func UpdateMsg[T Msg](fn func(T) T) SendHandler {
	return func(s *Send) error {
		t, ok := s.Msg.(T)
		if !ok {
			return fmt.Errorf("dingtalk: invalid msg type: %T", s.Msg)
		}
		s.Msg = fn(t)
		return nil
	}
}

// Secret 会自动设置生成的加密签名，密钥参数为机器人安全设置页面，加签一栏下面显示的 SEC 开头的字符串
func Secret(secret string) SendHandler {
	return func(s *Send) (err error) {
		s.Timestamp, s.Sign, err = GenerateSign(secret)
		return
	}
}

// UUID 设置消息幂等
func UUID(uuid string) SendHandler {
	return func(s *Send) error {
		s.MsgUUID = uuid
		return nil
	}
}

// AtAll @所有人
func AtAll(s *Send) error {
	s.At.IsAtAll = true
	return nil
}

var _ SendHandler = AtAll

// AtMobile @指定群成员手机号
func AtMobile(mobiles ...string) SendHandler {
	return func(s *Send) error {
		s.At.AtMobiles = mobiles
		return nil
	}
}

// AtUserID @指定群成员 userId
func AtUserID(ids ...string) SendHandler {
	return func(s *Send) error {
		s.At.AtUserIDs = ids
		return nil
	}
}

// SendError 发送消息错误
type SendError struct {
	MsgType MsgType `json:"msgtype"`
	ErrMsg  string  `json:"errmsg"`
	ErrCode int     `json:"errcode"`
}

func (e *SendError) Error() string {
	return fmt.Sprintf("dingtalk: send %s: %s (%d)", e.MsgType, e.ErrMsg, e.ErrCode)
}

// SendResponse 发送消息响应体
type SendResponse struct {
	ErrMsg  string `json:"errmsg"`
	ErrCode int    `json:"errcode"`
}

// PostSendWithContext 携带上下文发送消息
func PostSendWithContext(ctx context.Context, token string, msg Msg, handlers ...SendHandler) (r SendResponse, err error) {
	api := &Send{Msg: msg, AccessToken: token}
	for _, handler := range handlers {
		if err = handler(api); err != nil {
			return
		}
	}
	r, err = req.ResultWithContext[SendResponse](ctx, api)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = fmt.Errorf("dingtalk: %w", ue.Err)
		}
	} else if r.ErrCode != 0 {
		err = &SendError{MsgType: api.Msg.Type(), ErrMsg: r.ErrMsg, ErrCode: r.ErrCode}
	}
	return
}

// PostSend 发送消息
func PostSend(token string, msg Msg, handlers ...SendHandler) (SendResponse, error) {
	return PostSendWithContext(context.Background(), token, msg, handlers...)
}
