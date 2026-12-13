package control

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"path/filepath"
	"syscall"
	"time"

	"github.com/openfabrica/mailfabrica/internal/engine"
)

// 同一个邮箱目录只能有一个同步写入者。锁随文件描述符关闭或进程退出释放。
func lockInbox(root string) (*os.File, error) {
	f, err := os.Open(root)
	if err != nil {
		return nil, err
	}
	if err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}

func fetchSocket(root string) string { return filepath.Join(root, ".ipc", "fetch.sock") }

// OpenDesktop 在打开引擎之前取得写锁。仅处理本地收信，绝不分发外部传入的命令名。
func OpenDesktop(root string, demo bool) (*engine.Session, func(), error) {
	path := fetchSocket(root)
	if err := os.MkdirAll(root, 0700); err != nil {
		return nil, nil, err
	}
	lock, err := lockInbox(root)
	if err != nil {
		return nil, nil, fmt.Errorf("邮件目录正在使用或无法锁定: %w", err)
	}
	s, err := engine.New(root, demo)
	if err != nil {
		lock.Close()
		return nil, nil, err
	}
	closeSession := func() { s.Close(); lock.Close() }
	listener, err := listenInbox(path)
	if err != nil {
		// 例如自定义路径超过 macOS 的 Unix socket 长度上限。保留写锁和桌面收信。
		log.Printf("本机收信通道不可用: %v", err)
		return s, closeSession, nil
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			conn, e := listener.Accept()
			if e != nil {
				return
			}
			conn.SetReadDeadline(time.Now().Add(3 * time.Second))
			var params map[string]any
			if e = json.NewDecoder(io.LimitReader(conn, 4096)).Decode(&params); e == nil && params != nil {
				result, fetchErr := (Backend{Session: s}).fetchNew(params)
				reply := Response{OK: fetchErr == nil, Result: result}
				if fetchErr != nil {
					reply.Error = fetchErr.Error()
				}
				conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
				_ = json.NewEncoder(conn).Encode(reply)
			}
			conn.Close()
		}
	}()
	return s, func() { listener.Close(); <-done; closeSession() }, nil
}

func listenInbox(path string) (net.Listener, error) {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() || info.Mode().Perm()&0077 != 0 {
		return nil, fmt.Errorf("收信通道需要私有目录")
	}
	// 前一个进程非正常结束可能留下 socket。持锁后才可清理。
	if info, err := os.Lstat(path); err == nil && info.Mode()&os.ModeSocket != 0 {
		if err := os.Remove(path); err != nil {
			return nil, err
		}
	}
	return net.Listen("unix", path)
}

func fetchLocal(root string, p map[string]any) (json.RawMessage, error) {
	lock, err := lockInbox(root)
	if err == nil {
		defer lock.Close()
		s, err := engine.NewManual(root, false)
		if err != nil {
			return nil, err
		}
		defer s.Close()
		return (Backend{Session: s}).fetchNew(p)
	}
	if !errors.Is(err, syscall.EWOULDBLOCK) {
		return nil, err
	}
	// 已有写入者时只交给它处理，连接失败也不启动第二个引擎。
	conn, err := net.DialTimeout("unix", fetchSocket(root), 3*time.Second)
	if err != nil {
		return nil, fmt.Errorf("邮箱正在使用，请稍后重试: %w", err)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(155 * time.Second))
	if err = json.NewEncoder(conn).Encode(p); err != nil {
		return nil, err
	}
	var reply struct {
		OK     bool
		Result json.RawMessage
		Error  string
	}
	if err = json.NewDecoder(io.LimitReader(conn, 8<<20)).Decode(&reply); err != nil {
		return nil, err
	}
	if !reply.OK {
		return nil, errors.New(reply.Error)
	}
	return reply.Result, nil
}
