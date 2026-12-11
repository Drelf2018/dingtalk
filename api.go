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

// At 是被@的群成员信息。
type At struct {
	IsAtAll   bool     `json:"isAtAll,omitempty"`   // 是否@所有人
	AtMobiles []string `json:"atMobiles,omitempty"` // 被@的群成员手机号
	AtUserIDs []string `json:"atUserIds,omitempty"` // 被@的群成员 userId
}

// Send 是自定义机器人发送群消息的请求。
//
// 已经实现 req.API 和 method.APIBody，可以直接使用 req.Do 发送请求，但通常不需要手动构造。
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

// ErrEmptyMsg 是发送请求时未提供消息。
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

// GenerateSign 用来生成加密时间戳和签名，加签的方式是将时间戳和密钥当做签名字符串，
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

// SendResponse 是发送消息的响应体，errcode 为 0 表示成功，否则 errmsg 是失败原因。
type SendResponse struct {
	ErrMsg  string `json:"errmsg"`
	ErrCode int    `json:"errcode"`
}

// SendError 是发送消息失败时，钉钉返回的业务错误。
//
//	var se *SendError
//	if errors.As(err, &se) {
//		_ = se.ErrCode
//	}
//
// 将错误解包装可以获取错误码，不同错误码描述与解决方案详见：
//
// https://open.dingtalk.com/document/development/custom-robots-send-group-messages
type SendError struct {
	MsgType MsgType `json:"msgtype"`
	ErrMsg  string  `json:"errmsg"`
	ErrCode int     `json:"errcode"`
}

func (e *SendError) Error() string {
	return fmt.Sprintf("dingtalk: send %s: %s (%d)", e.MsgType, e.ErrMsg, e.ErrCode)
}

// PostSendWithContext 用来携带上下文发送消息。
//
// token 是自定义机器人调用接口的凭证。
//
// msg 是待发送消息，不可为空，除非使用请求前处理器改写请求中的消息。
//
// handlers 是发送请求前处理器，会依次执行，任一返回错误会中止本次发送，并返回该错误。
//
// 请求成功但 errcode 非 0 时会返回 *SendError。
//
// 传输层出现错误会解包装 *url.Error 再返回，避免 access_token 随 URL 进入日志。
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

// PostSend 用来发送消息。
func PostSend(token string, msg Msg, handlers ...SendHandler) (SendResponse, error) {
	return PostSendWithContext(context.Background(), token, msg, handlers...)
}
