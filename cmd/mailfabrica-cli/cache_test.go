package main

import (
	"os"
	"path/filepath"
	"testing"
)

// TestCacheOnly 拒绝写命令和混合模式，失败也不初始化数据目录。
func TestCacheOnly(t *testing.T) {
	root := filepath.Join(t.TempDir(), "missing")
	for _, args := range [][]string{{"accounts"}, {"--control", "7981", "mcp"}, {"--demo", "accounts"}, {"exec", "account.list"}, {"send"}, {"sync"}, {"account", "remove", "demo"}} {
		if err := run(append([]string{"--cache-only", "--data", root}, args...)); err == nil {
			t.Fatal(args)
		}
		if _, err := os.Stat(root); !os.IsNotExist(err) {
			t.Fatal(args, err)
		}
	}
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "accounts.json"), []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"--cache-only", "--data", root, "accounts"}); err == nil {
		t.Fatal("损坏账户缓存未报错")
	}
}
