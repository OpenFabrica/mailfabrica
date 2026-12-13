//go:build !darwin

package control

import (
	"encoding/json"
	"fmt"
	"github.com/openfabrica/mailfabrica/internal/engine"
)

// OpenDesktop 保持非 macOS 平台原有的桌面启动方式。
func OpenDesktop(root string, demo bool) (*engine.Session, func(), error) {
	s, err := engine.New(root, demo)
	if err != nil {
		return nil, nil, err
	}
	return s, s.Close, nil
}

func fetchLocal(string, map[string]any) (json.RawMessage, error) {
	return nil, fmt.Errorf("--fetch-only 目前仅支持 macOS")
}
