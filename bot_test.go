package dingtalk_test

import (
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Drelf2018/dingtalk"
)

func TestContainsAnyKeyword(t *testing.T) {
	bot := &dingtalk.Bot{Keywords: []string{"报警", "监控"}}
	cases := []struct {
		text string
		want bool
	}{
		{"磁盘报警", true},
		{"一切正常", false},
		{"", false},
	}
	for _, c := range cases {
		if got := bot.ContainsAnyKeyword(c.text); got != c.want {
			t.Errorf("ContainsAnyKeyword(%q) = %v，期望 %v", c.text, got, c.want)
		}
	}
	if !(&dingtalk.Bot{}).ContainsAnyKeyword("任意内容") {
		t.Error("关键词列表为空时应返回 true")
	}
	if (&dingtalk.Bot{Keywords: []string{"", "报警"}}).ContainsAnyKeyword("一切正常") {
		t.Error("空关键词应被跳过")
	}
}

func TestBotTextKeyword(t *testing.T) {
	s := newStub(t, `{"errcode":0}`)
	bot := &dingtalk.Bot{Token: "tok", Keywords: []string{"报警"}}
	if err := bot.SendText("磁盘满了"); err != nil {
		t.Fatalf("发送失败: %v", err)
	}
	body := s.jsonBody(t)
	text := decodeJSON[struct {
		Content string `json:"content"`
	}](t, body["text"])
	if !strings.HasSuffix(text.Content, "报警") {
		t.Errorf("Content = %q，期望以关键词结尾", text.Content)
	}
	if !strings.Contains(text.Content, "磁盘满了") {
		t.Errorf("Content = %q，原始内容被破坏", text.Content)
	}
}

func TestBotKeywordNotDuplicated(t *testing.T) {
	s := newStub(t, `{"errcode":0}`)
	bot := &dingtalk.Bot{Token: "tok", Keywords: []string{"报警"}}
	if err := bot.SendText("磁盘报警"); err != nil {
		t.Fatalf("发送失败: %v", err)
	}
	body := s.jsonBody(t)
	text := decodeJSON[struct {
		Content string `json:"content"`
	}](t, body["text"])
	if strings.Count(text.Content, "报警") != 1 {
		t.Errorf("Content = %q，关键词被重复追加", text.Content)
	}
}

func TestBotMarkdownKeyword(t *testing.T) {
	s := newStub(t, `{"errcode":0}`)
	bot := &dingtalk.Bot{Token: "tok", Keywords: []string{"报警"}}
	if err := bot.SendMarkdown("标题", "正文"); err != nil {
		t.Fatalf("发送失败: %v", err)
	}
	body := s.jsonBody(t)
	md := decodeJSON[struct {
		Text string `json:"text"`
	}](t, body["markdown"])
	if !strings.HasSuffix(md.Text, "报警") {
		t.Errorf("markdown.text = %q，期望以关键词结尾", md.Text)
	}
}

func TestBotLinkKeyword(t *testing.T) {
	s := newStub(t, `{"errcode":0}`)
	bot := &dingtalk.Bot{Token: "tok", Keywords: []string{"报警"}}
	if err := bot.SendLink("标题", "正文", "https://example.com", ""); err != nil {
		t.Fatalf("发送失败: %v", err)
	}
	body := s.jsonBody(t)
	link := decodeJSON[struct {
		Text string `json:"text"`
	}](t, body["link"])
	if !strings.HasSuffix(link.Text, "报警") {
		t.Errorf("link.text = %q，期望以关键词结尾", link.Text)
	}
}

func TestBotFeedCardKeyword(t *testing.T) {
	s := newStub(t, `{"errcode":0}`)
	bot := &dingtalk.Bot{Token: "tok", Keywords: []string{"报警"}}
	links := []dingtalk.FeedCardLink{
		{Title: "第一条", MessageURL: "https://example.com/1"},
		{Title: "第二条", MessageURL: "https://example.com/2"},
	}
	if err := bot.SendFeedCard(links); err != nil {
		t.Fatalf("发送失败: %v", err)
	}
	// 文档里写明会就地修改调用方的切片
	if !strings.HasSuffix(links[1].Title, "报警") {
		t.Errorf("links[1].Title = %q，期望被就地追加关键词", links[1].Title)
	}
	if links[0].Title != "第一条" {
		t.Errorf("links[0].Title = %q，不应被修改", links[0].Title)
	}

	body := s.jsonBody(t)
	fc := decodeJSON[struct {
		Links []struct {
			Title string `json:"title"`
		} `json:"links"`
	}](t, body["feedCard"])
	if len(fc.Links) != 2 || !strings.HasSuffix(fc.Links[1].Title, "报警") {
		t.Errorf("feedCard = %+v", fc)
	}
}

func TestBotSendDoesNotTouchKeyword(t *testing.T) {
	s := newStub(t, `{"errcode":0}`)
	bot := &dingtalk.Bot{Token: "tok", Keywords: []string{"报警"}}
	if err := bot.Send(dingtalk.Text{Content: "磁盘"}); err != nil {
		t.Fatalf("发送失败: %v", err)
	}
	body := s.jsonBody(t)
	text := decodeJSON[struct {
		Content string `json:"content"`
	}](t, body["text"])
	if text.Content != "磁盘" {
		t.Errorf("Content = %q，Send 不应追加关键词", text.Content)
	}
}

func TestBotSecret(t *testing.T) {
	s := newStub(t, `{"errcode":0}`)
	bot := &dingtalk.Bot{Token: "tok", Secret: "SECtest"}
	if err := bot.SendText("hi"); err != nil {
		t.Fatalf("发送失败: %v", err)
	}
	q := s.req.URL.Query()
	ts, err := strconv.ParseInt(q.Get("timestamp"), 10, 64)
	if err != nil {
		t.Fatalf("timestamp = %q", q.Get("timestamp"))
	}
	if want := wantSign("SECtest", ts); q.Get("sign") != want {
		t.Errorf("sign = %q，期望 %q", q.Get("sign"), want)
	}
}

func TestBotTimeout(t *testing.T) {
	s := newStub(t, `{"errcode":0}`)
	bot := &dingtalk.Bot{Token: "tok", Timeout: time.Second}
	if err := bot.SendText("hi"); err != nil {
		t.Fatalf("发送失败: %v", err)
	}
	if _, ok := s.req.Context().Deadline(); !ok {
		t.Error("Bot.Timeout 应当给请求设置截止时间")
	}
}

func TestBotLimiter(t *testing.T) {
	s := newStub(t, `{"errcode":0}`)
	bot := &dingtalk.Bot{Token: "tok"}
	limiter := dingtalk.Limiter(1)
	if err := bot.SendText("a", limiter); err != nil {
		t.Fatalf("第一次发送失败: %v", err)
	}
	if err := bot.SendText("b", limiter); !errors.Is(err, dingtalk.ErrRateLimit) {
		t.Fatalf("第二次应被限流，err = %v", err)
	}
	if s.called != 1 {
		t.Errorf("被限流的请求不应发出，实际发出 %d 次", s.called)
	}
}

func TestBotActionCardKeyword(t *testing.T) {
	s := newStub(t, `{"errcode":0}`)
	bot := &dingtalk.Bot{Token: "tok", Keywords: []string{"报警"}}
	if err := bot.SendActionCard("标题", "正文", "按钮", "https://example.com"); err != nil {
		t.Fatalf("发送失败: %v", err)
	}
	body := s.jsonBody(t)
	card := decodeJSON[struct {
		Text string `json:"text"`
	}](t, body["actionCard"])
	if !strings.HasSuffix(card.Text, "报警") {
		t.Errorf("actionCard.text = %q，期望以关键词结尾", card.Text)
	}
}

func TestBotActionsCardKeyword(t *testing.T) {
	s := newStub(t, `{"errcode":0}`)
	bot := &dingtalk.Bot{Token: "tok", Keywords: []string{"报警"}}
	btns := []dingtalk.ActionCardBtn{{Title: "按钮", ActionURL: "https://example.com"}}
	if err := bot.SendActionsCard("标题", "正文", btns); err != nil {
		t.Fatalf("发送失败: %v", err)
	}
	body := s.jsonBody(t)
	card := decodeJSON[struct {
		Text string `json:"text"`
	}](t, body["actionCard"])
	if !strings.HasSuffix(card.Text, "报警") {
		t.Errorf("actionCard.text = %q，期望以关键词结尾", card.Text)
	}
}

func TestBotFeedCardKeywordPresent(t *testing.T) {
	s := newStub(t, `{"errcode":0}`)
	bot := &dingtalk.Bot{Token: "tok", Keywords: []string{"报警"}}
	links := []dingtalk.FeedCardLink{
		{Title: "报警一", MessageURL: "https://example.com/1"},
		{Title: "第二条", MessageURL: "https://example.com/2"},
	}
	if err := bot.SendFeedCard(links); err != nil {
		t.Fatalf("发送失败: %v", err)
	}
	if links[1].Title != "第二条" {
		t.Errorf("已有标题包含关键词时不应追加，links[1].Title = %q", links[1].Title)
	}
	body := s.jsonBody(t)
	fc := decodeJSON[struct {
		Links []struct {
			Title string `json:"title"`
		} `json:"links"`
	}](t, body["feedCard"])
	if len(fc.Links) != 2 || fc.Links[1].Title != "第二条" {
		t.Errorf("feedCard = %+v", fc)
	}
}
