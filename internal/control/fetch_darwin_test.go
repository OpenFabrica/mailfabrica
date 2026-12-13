package control

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFetchOnlyUsesDesktop(t *testing.T) {
	root, err := os.MkdirTemp("/tmp", "mail-fetch-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(root)
	s, closeSession, err := OpenDesktop(root, true)
	if err != nil {
		t.Fatal(err)
	}
	defer closeSession()
	if _, stop, err := OpenDesktop(root, true); err == nil {
		stop()
		t.Fatal("second writer")
	}
	b := Backend{FetchRoot: root}
	if len(b.tools()) != 1 || b.tools()[0]["name"] != "mail_fetch_new" {
		t.Fatal(b.tools())
	}
	for _, name := range []string{"mail_send", "mail_execute", "mail_list"} {
		if _, err := b.callTool(name, nil); err == nil {
			t.Fatal(name)
		}
	}
	idx, err := s.Store.Index("demo-mailfabrica-dev", "INBOX")
	if err != nil {
		t.Fatal(err)
	}
	idx.Messages = idx.Messages[1:]
	result, err := b.callTool("mail_fetch_new", nil)
	if err != nil || !strings.Contains(string(result), "demo-mailfabrica-dev/1/INBOX") {
		t.Fatal(string(result), err)
	}
	result, err = b.callTool("mail_fetch_new", nil)
	if err != nil || !strings.Contains(string(result), `"total":0`) {
		t.Fatal(string(result), err)
	}
	if _, err := b.callTool("mail_fetch_new", map[string]any{"account": "missing"}); err == nil {
		t.Fatal("missing account")
	}
}

func TestFetchOnlyNoOwner(t *testing.T) {
	root := t.TempDir()
	b := Backend{FetchRoot: root}
	lock, err := lockInbox(root)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = b.callTool("mail_fetch_new", nil); err == nil || !strings.Contains(err.Error(), "正在使用") {
		t.Fatal(err)
	}
	lock.Close()
	if _, err = b.callTool("mail_fetch_new", nil); err == nil || !strings.Contains(err.Error(), "添加账户") {
		t.Fatal(err)
	}
	if _, err = os.Stat(filepath.Join(root, "accounts.json")); !os.IsNotExist(err) {
		t.Fatal(err)
	}
}
