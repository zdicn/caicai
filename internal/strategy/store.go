package strategy

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// Store 活动策略配置的本地持久化（单文件 JSON + 原子替换）。
// 前端保存配置后，自动抓取/前瞻台账冻结立即使用新配置，无需重启服务。
type Store struct {
	path   string
	mu     sync.RWMutex
	active Config
}

// NewStore 读取已保存配置；文件不存在或损坏时回退默认配置。
func NewStore(path string) (*Store, error) {
	s := &Store{path: path, active: Default()}
	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return s, nil
		}
		return nil, fmt.Errorf("读取策略配置失败: %w", err)
	}
	cfg := Default()
	if err := json.Unmarshal(b, &cfg); err == nil {
		s.active = cfg.Normalize()
	}
	return s, nil
}

// Get 返回当前生效的规范化配置（值拷贝）。
func (s *Store) Get() Config {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.active
}

// Set 规范化并持久化新配置，成功后更新内存中的生效值。
func (s *Store) Set(cfg Config) (Config, error) {
	cfg = cfg.Normalize()
	b, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return s.Get(), err
	}
	if dir := filepath.Dir(s.path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return s.Get(), fmt.Errorf("创建策略配置目录失败: %w", err)
		}
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return s.Get(), fmt.Errorf("写入策略配置失败: %w", err)
	}
	if err := os.Rename(tmp, s.path); err != nil {
		_ = os.Remove(tmp)
		return s.Get(), fmt.Errorf("替换策略配置失败: %w", err)
	}
	s.mu.Lock()
	s.active = cfg
	s.mu.Unlock()
	return cfg, nil
}
