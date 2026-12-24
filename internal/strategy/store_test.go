package strategy

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestStorePersistAndNormalize(t *testing.T) {
	path := filepath.Join(t.TempDir(), "strategy.json")
	s, err := NewStore(path)
	require.NoError(t, err)
	require.Equal(t, Default(), s.Get())

	cfg := Default()
	cfg.PickCount = 99
	cfg.Strategy = "invalid"
	cfg.DistinctExtra = false
	got, err := s.Set(cfg)
	require.NoError(t, err)
	require.Equal(t, 20, got.PickCount)
	require.Equal(t, string(Theory), got.Strategy)
	require.False(t, got.DistinctExtra)

	s2, err := NewStore(path)
	require.NoError(t, err)
	require.Equal(t, got, s2.Get())

	// 损坏文件回退默认配置，不阻塞启动
	require.NoError(t, writeRaw(path, "not-json"))
	s3, err := NewStore(path)
	require.NoError(t, err)
	require.Equal(t, Default(), s3.Get())
}

func writeRaw(path, content string) error {
	return os.WriteFile(path, []byte(content), 0o644)
}
