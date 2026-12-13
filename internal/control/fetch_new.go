package control

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/openfabrica/mailfabrica/internal/mail"
)

// UID 只在同一账户、文件夹及 UIDVALIDITY 内标识一封邮件。
type inboxID struct {
	key      mail.Key
	validity uint32
}

// walkInboxes 跳过桌面当前视图的搜索和选中状态，分页遍历各收件箱。
func (b Backend) walkInboxes(account string, visit func(inboxID, mail.Message)) error {
	raw, err := b.Execute("folder.list", map[string]string{"account": account})
	if err != nil {
		return err
	}
	var folders []mail.Folder
	if err = json.Unmarshal(raw, &folders); err != nil {
		return err
	}
	for _, folder := range folders {
		if !folder.Selectable || folder.Role != "inbox" {
			continue
		}
		for offset := 0; ; {
			raw, err = b.Execute("message.list", map[string]any{"account": folder.Account, "folder": folder.Path, "offset": offset, "limit": 1000})
			if err != nil {
				return err
			}
			var page struct {
				Messages []mail.Message
				Total    int
			}
			if err = json.Unmarshal(raw, &page); err != nil {
				return err
			}
			for _, m := range page.Messages {
				visit(inboxID{m.Key, folder.UIDValidity}, m)
			}
			offset += len(page.Messages)
			if offset >= page.Total || len(page.Messages) == 0 {
				break
			}
		}
	}
	return nil
}

// fetchNew 只在本次调用中比较同步前后的收件箱，不使用未读标记或发件人时间判断新邮件。
func (b Backend) fetchNew(p map[string]any) (json.RawMessage, error) {
	account := ""
	limit := 20
	for key, value := range p {
		switch key {
		case "account":
			id, ok := value.(string)
			if !ok || strings.TrimSpace(id) == "" {
				return nil, fmt.Errorf("account 必须是非空账户 id")
			}
			account = id
		case "limit":
			n, ok := value.(float64)
			if !ok || n < 1 || n > 100 || n != float64(int(n)) {
				return nil, fmt.Errorf("limit 必须是 1 到 100 的整数")
			}
			limit = int(n)
		default:
			return nil, fmt.Errorf("mail_fetch_new 不支持参数 %s", key)
		}
	}
	known := make(map[inboxID]bool)
	if err := b.walkInboxes(account, func(id inboxID, _ mail.Message) { known[id] = true }); err != nil {
		return nil, err
	}
	if _, err := b.Execute("mail.sync", map[string]any{"account": account, "inboxOnly": true}); err != nil {
		return nil, err
	}
	messages := []mail.Message{}
	if err := b.walkInboxes(account, func(id inboxID, m mail.Message) {
		if !known[id] {
			messages = append(messages, m)
			known[id] = true
		}
	}); err != nil {
		return nil, err
	}
	sort.SliceStable(messages, func(i, j int) bool { return messages[i].Date > messages[j].Date })
	total := len(messages)
	raw, err := json.Marshal(map[string]any{"total": total, "messages": messages[:min(limit, total)], "hasMore": total > limit})
	if err != nil {
		return nil, err
	}
	return normalizeKeys(raw), nil
}
