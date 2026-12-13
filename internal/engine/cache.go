package engine

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"

	"github.com/openfabrica/mailfabrica/internal/protocol"
	"github.com/openfabrica/mailfabrica/internal/store"
)

// QueryCache 每次从磁盘加载独立视图，只分发缓存查询。跳过 New，避免凭据、自动同步和初始化写入。
func QueryCache(root, id string, raw json.RawMessage) (json.RawMessage, error) {
	p := Params{}
	if err := json.Unmarshal(raw, &p); err != nil || p == nil {
		return nil, fmt.Errorf("命令参数必须是 JSON 对象")
	}
	if err := validateParams(id, p); err != nil {
		return nil, err
	}
	st, err := store.LoadMail(root)
	if err != nil {
		return nil, err
	}
	s := Session{Store: st, view: View{Scope: Scope{Kind: "allInboxes"}}}
	switch id {
	case "account.list", "message.search":
	case "folder.list":
		if _, err = s.allMessages(); err != nil {
			return nil, err
		}
	case "message.list":
		if str(p, "account") == "" {
			if err = s.refresh(); err != nil {
				return nil, err
			}
		}
	case "message.get":
		k, err := s.focusedKey(p)
		if err != nil {
			return nil, err
		}
		if _, err = s.account(k.Account); err != nil {
			return nil, err
		}
		meta, err := s.findMeta(k)
		if err != nil {
			return nil, err
		}
		rawMail, err := st.Raw(k)
		if errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("邮件正文未缓存，请先在 MailFabrica 中下载正文")
		}
		if err != nil {
			return nil, fmt.Errorf("缓存正文读取失败: %w", err)
		}
		body, err := protocol.Parse(rawMail)
		if err != nil {
			return nil, fmt.Errorf("缓存正文解析失败: %w", err)
		}
		return json.Marshal(Params{"state": "ready", "meta": meta, "body": readerBody(body)})
	default:
		return nil, fmt.Errorf("只读缓存不支持此命令")
	}
	v, err := s.dispatch(id, p)
	if err != nil {
		return nil, err
	}
	return json.Marshal(v)
}
