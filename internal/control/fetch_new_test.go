package control

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/openfabrica/mailfabrica/internal/engine"
)

// TestFetchNewMail 让演示服务器保留本地尚未收取的邮件，通过实际 stdio 验证收取和去重。
func TestFetchNewMail(t *testing.T) {
	root := t.TempDir()
	s, err := engine.New(root, true)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	const account = "demo-mailfabrica-dev"
	idx, err := s.Store.Index(account, "INBOX")
	if err != nil {
		t.Fatal(err)
	}
	// 删除最新一封和一封较早的已读邮件，保留其它未读邮件。
	idx.Messages = append(idx.Messages[1:6], idx.Messages[7:]...)
	b := Backend{Session: s}
	if _, err := b.Execute("view.search", engine.Params{"query": "no-matching-subject"}); err != nil {
		t.Fatal(err)
	}
	req := strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}
{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"mail_fetch_new","arguments":{"account":"demo-mailfabrica-dev","limit":1}}}
{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"mail_fetch_new"}}
{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"mail_fetch_new","arguments":{"account":"missing"}}}
`)
	var out bytes.Buffer
	if err := ServeMCP(req, &out, b); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 4 || !strings.Contains(lines[0], `"name":"mail_fetch_new"`) {
		t.Fatal(out.String())
	}
	for i, line := range lines[1:] {
		var reply struct {
			Result struct {
				IsError bool
				Content []struct{ Text string }
			}
		}
		if err := json.Unmarshal([]byte(line), &reply); err != nil || len(reply.Result.Content) != 1 || reply.Result.IsError != (i == 2) {
			t.Fatal(line, err)
		}
		if i == 2 {
			continue
		}
		var result struct {
			Total    int
			HasMore  bool
			Messages []struct {
				Key, Subject, Preview string
				Flags                 struct{ Seen bool }
			}
		}
		if err := json.Unmarshal([]byte(reply.Result.Content[0].Text), &result); err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			if result.Total != 2 || !result.HasMore || len(result.Messages) != 1 {
				t.Fatal(line)
			}
			m := result.Messages[0]
			if m.Key != account+"/1/INBOX" || m.Flags.Seen || m.Subject == "" || m.Preview == "" {
				t.Fatal(line)
			}
		} else if result.Total != 0 || result.HasMore || result.Messages == nil || len(result.Messages) != 0 {
			t.Fatal(line)
		}
	}
	raw, err := b.callTool("mail_list", nil)
	if err != nil || !strings.Contains(string(raw), `"total":0`) {
		t.Fatal(string(raw), err)
	}
}

func TestFetchNewRejectsInvalidRequests(t *testing.T) {
	cache := Backend{CacheRoot: t.TempDir()}
	for _, tool := range cache.tools() {
		if tool["name"] == "mail_fetch_new" {
			t.Fatal("缓存模式不能收信")
		}
	}
	if _, err := cache.callTool("mail_fetch_new", nil); err == nil || !strings.Contains(err.Error(), "只读") {
		t.Fatal(err)
	}
	for _, args := range []map[string]any{{"account": ""}, {"account": false}, {"limit": 0.0}, {"limit": 1.5}, {"limit": 101.0}, {"limit": "1"}, {"folder": "Sent"}} {
		if _, err := (Backend{}).callTool("mail_fetch_new", args); err == nil || strings.Contains(err.Error(), "会话不存在") {
			t.Fatal(args, err)
		}
	}
}
