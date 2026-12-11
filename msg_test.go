package dingtalk_test

import (
	"testing"

	"github.com/Drelf2018/dingtalk"
)

func TestMsgType(t *testing.T) {
	cases := []struct {
		msg  dingtalk.Msg
		want dingtalk.MsgType
	}{
		{dingtalk.Text{}, dingtalk.MsgText},
		{dingtalk.Link{}, dingtalk.MsgLink},
		{dingtalk.Markdown{}, dingtalk.MsgMarkdown},
		{dingtalk.ActionCard{}, dingtalk.MsgActionCard},
		{dingtalk.ActionsCard{}, dingtalk.MsgActionCard},
		{dingtalk.FeedCard{}, dingtalk.MsgFeedCard},
	}
	for _, c := range cases {
		if got := c.msg.Type(); got != c.want {
			t.Errorf("%T.Type() = %q，期望 %q", c.msg, got, c.want)
		}
	}
}
