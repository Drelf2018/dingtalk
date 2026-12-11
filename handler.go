package dingtalk

import (
	"errors"
	"fmt"
	"sync"
	"time"
)

// SendHandler 是发送请求前的处理器，返回错误会中止本次发送。
// 可以用来改写消息、生成加密签名、设置消息幂等、设置@、限流等。
type SendHandler func(*Send) error

// UpdateMsg 用来改写消息，泛型类型必须与已设置消息类型一致。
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

// Secret 用来为请求生成加密签名。
//
// 密钥参数为机器人安全设置页面，加签一栏下面显示的 SEC 开头的字符串。
// 当使用机器人发送消息，且机器人的安全密钥不为空时，会自动追加此处理器。
func Secret(secret string) SendHandler {
	return func(s *Send) (err error) {
		s.Timestamp, s.Sign, err = GenerateSign(secret)
		return
	}
}

// UUID 用来设置消息幂等 ID。
//
// 发送超时或结果未知时，用同一个 uuid 重试不会被重复推送。
//
//	msg := dingtalk.Text{Content:"abc"}
//	msgUUID := dingtalk.UUID("your-uuid")
//	for i := 0; i < 3; i++ {
//		_, err := dingtalk.PostSend("xxx", msg, msgUUID)
//		if err == nil {
//			break
//		}
//	}
func UUID(uuid string) SendHandler {
	return func(s *Send) error {
		s.MsgUUID = uuid
		return nil
	}
}

// AtAll 用来@所有人。
func AtAll(s *Send) error {
	s.At.IsAtAll = true
	return nil
}

var _ SendHandler = AtAll

// AtMobile 用来@指定群成员手机号。
func AtMobile(mobiles ...string) SendHandler {
	return func(s *Send) error {
		s.At.AtMobiles = mobiles
		return nil
	}
}

// AtUserID 用来@指定群成员 userId。
func AtUserID(ids ...string) SendHandler {
	return func(s *Send) error {
		s.At.AtUserIDs = ids
		return nil
	}
}

// ErrRateLimit 表示超出了每分钟的发送上限。
var ErrRateLimit = errors.New("dingtalk: rate limit exceeded")

// limiter 是限流器，按自然分钟限制发送条数。
//
// 平台规定每个机器人每分钟最多发送 20 条消息，超出的发送会被直接拒绝，
// 直到下一分钟零秒才恢复。限流器可以传给任意发送方法，按需组合。
type limiter struct {
	mu     sync.Mutex
	limit  int
	window time.Time // 当前统计的分钟
	used   int       // 当前分钟内已放行的条数
}

func (l *limiter) handle(*Send) error {
	if l.limit <= 0 {
		return nil
	}
	now := time.Now()
	l.mu.Lock()
	defer l.mu.Unlock()
	window := now.Truncate(time.Minute)
	if !window.Equal(l.window) {
		l.window = window
		l.used = 0
	}
	if l.used >= l.limit {
		return fmt.Errorf("%w: %d/min", ErrRateLimit, l.limit)
	}
	l.used++
	return nil
}

// Limiter 用来限制每分钟最多放行消息数量，limit 非正时不限流。
//
//	limiter := dingtalk.Limiter(10)
//	for err := range ErrCh {
//		msg := dingtalk.Text{Content: e.Error()}
//		if _, sendErr := dingtalk.PostSend("xxx", msg, limiter); sendErr != nil {
//			log.Println(sendErr)
//		}
//	}
//
// 必须复用限流器才能达到计数和限流的效果。
func Limiter(limit int) SendHandler {
	return (&limiter{limit: limit}).handle
}
