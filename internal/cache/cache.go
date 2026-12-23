package cache

import (
	"hash/fnv"
	"sort"
	"sync"
	"time"
)

// Entry 缓存条目
type Entry struct {
	Value     interface{}
	ExpiresAt time.Time // 零值表示永不过期
}

// StatsCache 内存统计缓存
//
// 设计：统计结果按「请求参数」缓存，数据变更时按彩种失效（InvalidateCode），
// 避免重复查询与重复计算。单机内存缓存，进程重启即失效（重建成本低）。
type StatsCache struct {
	mu     sync.RWMutex
	items  map[string]Entry
	ttl    time.Duration
	hits   int64
	misses int64
}

// New 创建缓存（ttl<=0 表示永不过期）
func New(ttl time.Duration) *StatsCache {
	return &StatsCache{
		items: make(map[string]Entry),
		ttl:   ttl,
	}
}

// Get 命中返回 (value, true)；未命中/过期返回 (nil, false)
func (c *StatsCache) Get(key string) (interface{}, bool) {
	c.mu.RLock()
	e, ok := c.items[key]
	c.mu.RUnlock()
	if !ok {
		c.recordMiss()
		return nil, false
	}
	if !e.ExpiresAt.IsZero() && time.Now().After(e.ExpiresAt) {
		c.mu.Lock()
		delete(c.items, key)
		c.mu.Unlock()
		c.recordMiss()
		return nil, false
	}
	c.recordHit()
	return e.Value, true
}

// Set 写入缓存
func (c *StatsCache) Set(key string, value interface{}) {
	c.mu.Lock()
	e := Entry{Value: value}
	if c.ttl > 0 {
		e.ExpiresAt = time.Now().Add(c.ttl)
	}
	c.items[key] = e
	c.mu.Unlock()
}

// InvalidateCode 失效某彩种的全部缓存（key 以 lottery:code 开头）
func (c *StatsCache) InvalidateCode(code string) {
	prefix := "lottery:" + code
	c.mu.Lock()
	defer c.mu.Unlock()
	for k := range c.items {
		if len(k) >= len(prefix) && k[:len(prefix)] == prefix {
			delete(c.items, k)
		}
	}
}

// Clear 清空全部缓存
func (c *StatsCache) Clear() {
	c.mu.Lock()
	c.items = make(map[string]Entry)
	c.mu.Unlock()
}

// Stats 命中统计（监控用）
func (c *StatsCache) Stats() (hits, misses int64, size int) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.hits, c.misses, len(c.items)
}

func (c *StatsCache) recordHit() {
	c.mu.Lock()
	c.hits++
	c.mu.Unlock()
}

func (c *StatsCache) recordMiss() {
	c.mu.Lock()
	c.misses++
	c.mu.Unlock()
}

// MakeKey 统计缓存键：lottery:<code>:<统计类型>:<参数hash>
func MakeKey(code, kind string, params map[string]string) string {
	h := fnv.New64a()
	for _, k := range sortedKeys(params) {
		h.Write([]byte(k))
		h.Write([]byte("="))
		h.Write([]byte(params[k]))
		h.Write([]byte(";"))
	}
	return "lottery:" + code + ":" + kind + ":" + itoa64(h.Sum64())
}

// InvalidateCodeFromKey 供单测：按 key 前缀失效
func (c *StatsCache) InvalidateCodeFromKey(key string) {
	if idx := indexOfPrefix(key); idx >= 0 {
		c.InvalidateCode(key[:idx])
	}
}

func indexOfPrefix(key string) int {
	// key 格式 lottery:<code>:...，返回 code 结束位置
	const p = "lottery:"
	if len(key) < len(p) {
		return -1
	}
	end := len(p)
	for end < len(key) && key[end] != ':' {
		end++
	}
	if end >= len(key) {
		return -1
	}
	return len(p)
}

func itoa64(n uint64) string {
	const digits = "0123456789abcdef"
	if n == 0 {
		return "0"
	}
	var buf [16]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = digits[n%16]
		n /= 16
	}
	return string(buf[i:])
}

// sortedKeys 按字典序返回参数键（保证同参数生成相同 key）
func sortedKeys(params map[string]string) []string {
	keys := make([]string, 0, len(params))
	for k := range params {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
