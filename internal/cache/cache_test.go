package cache

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetSet(t *testing.T) {
	c := New(0)
	v, ok := c.Get("lottery:ssq:freq:1")
	assert.False(t, ok)
	assert.Nil(t, v)

	c.Set("lottery:ssq:freq:1", 42)
	v, ok = c.Get("lottery:ssq:freq:1")
	assert.True(t, ok)
	assert.Equal(t, 42, v)
}

func TestTTLExpiry(t *testing.T) {
	c := New(50 * time.Millisecond)
	c.Set("k", "v")
	v, ok := c.Get("k")
	assert.True(t, ok)
	assert.Equal(t, "v", v)

	time.Sleep(80 * time.Millisecond)
	_, ok = c.Get("k")
	assert.False(t, ok)
}

func TestInvalidateCode(t *testing.T) {
	c := New(0)
	c.Set("lottery:ssq:freq:1", 1)
	c.Set("lottery:ssq:trend:2", 2)
	c.Set("lottery:dlt:freq:3", 3)
	c.InvalidateCode("ssq")

	_, ok := c.Get("lottery:ssq:freq:1")
	assert.False(t, ok)
	_, ok = c.Get("lottery:ssq:trend:2")
	assert.False(t, ok)
	// 其他彩种不受影响
	v, ok := c.Get("lottery:dlt:freq:3")
	assert.True(t, ok)
	assert.Equal(t, 3, v)
}

func TestMakeKeyStable(t *testing.T) {
	// 参数顺序不同 → 相同 key（排序保证）
	k1 := MakeKey("ssq", "freq", map[string]string{"from": "", "to": "", "position": "0"})
	k2 := MakeKey("ssq", "freq", map[string]string{"position": "0", "from": "", "to": ""})
	assert.Equal(t, k1, k2)

	// 参数不同 → 不同 key
	k3 := MakeKey("ssq", "freq", map[string]string{"from": "2026-01-01", "to": "", "position": "0"})
	assert.NotEqual(t, k1, k3)

	// 彩种不同 → 不同 key
	k4 := MakeKey("dlt", "freq", map[string]string{"from": "", "to": "", "position": "0"})
	assert.NotEqual(t, k1, k4)
}

func TestStats(t *testing.T) {
	c := New(0)
	c.Set("lottery:ssq:freq:1", 1)
	c.Get("lottery:ssq:freq:1") // hit
	c.Get("lottery:ssq:freq:2") // miss
	hits, misses, size := c.Stats()
	require.Equal(t, int64(1), hits)
	require.Equal(t, int64(1), misses)
	require.Equal(t, 1, size)
}
