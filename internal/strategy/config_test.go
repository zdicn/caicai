package strategy

import (
	"encoding/json"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDefaultAndFieldsCoverage(t *testing.T) {
	d := Default()
	assert.Equal(t, "theory", d.Strategy)
	assert.Equal(t, 5, d.PickCount)
	assert.Equal(t, true, d.DistinctExtra)

	// 元信息字段必须与 Config 结构体字段一一对应，防止新增旋钮漏配前端表单
	fields := Fields()
	seen := map[string]bool{}
	rt := reflect.TypeOf(d)
	for i := 0; i < rt.NumField(); i++ {
		key := strings.Split(rt.Field(i).Tag.Get("json"), ",")[0]
		seen[key] = true
	}
	for _, f := range fields {
		assert.True(t, seen[f.Key], "字段元信息包含未定义参数 %s", f.Key)
		delete(seen, f.Key)
	}
	assert.Empty(t, seen, "存在未声明元信息的参数: %v", seen)

	// 所有预设都合法且可 JSON 序列化
	for _, p := range Presets() {
		assert.NotEmpty(t, p.Key)
		assert.NotEmpty(t, p.Name)
		assert.Equal(t, p.Config, p.Config.Normalize(), "预设 %s 未规范化", p.Key)
	}
}

func TestNormalizeClamps(t *testing.T) {
	c := Config{
		Strategy:       "unknown",
		PickCount:      999,
		WeightFloor:    -1,
		SumSigma:       99,
		SpanQuantileLo: 0.9,
		SpanQuantileHi: 0.2,
		HyperSigma:     0,
		CandidateCount: 1,
		ShapeAttempts:  0,
		TargetSpread:   -5,
		BandMinPer:     99,
	}
	n := c.Normalize()
	assert.Equal(t, "theory", n.Strategy)
	assert.Equal(t, 20, n.PickCount)
	assert.Equal(t, 0.01, n.WeightFloor)
	assert.Equal(t, 3.0, n.SumSigma)
	assert.Less(t, n.SpanQuantileLo, n.SpanQuantileHi)
	assert.Equal(t, 0.3, n.HyperSigma)
	assert.Equal(t, 20, n.CandidateCount)
	assert.Equal(t, 20, n.ShapeAttempts)
	assert.Equal(t, 0.0, n.TargetSpread)
	assert.Equal(t, 3, n.BandMinPer)
}

func TestParseJSONAndQuery(t *testing.T) {
	cfg, err := ParseJSON(`{"strategy":"omit","pick_count":8,"distinct_extra":false,"shape_penalty":9}`)
	require.NoError(t, err)
	assert.Equal(t, "omit", cfg.Strategy)
	assert.Equal(t, 8, cfg.PickCount)
	assert.False(t, cfg.DistinctExtra)
	assert.Equal(t, 5.0, cfg.ShapePenalty) // 钳制到上限

	_, err = ParseJSON(`{bad json`)
	assert.Error(t, err)

	raw, _ := json.Marshal(cfg)
	q := url.Values{}
	q.Set("config", string(raw))
	q.Set("pick_count", "3")
	q.Set("distinct_extra", "true")
	fromQ, err := FromQuery(q)
	require.NoError(t, err)
	assert.Equal(t, "omit", fromQ.Strategy)
	assert.Equal(t, 3, fromQ.PickCount)
	assert.True(t, fromQ.DistinctExtra)

	_, err = FromQuery(url.Values{"config": {"{"}})
	assert.Error(t, err)
	_, err = FromQuery(url.Values{"pick_count": {"abc"}})
	assert.Error(t, err)

	def, err := FromQuery(url.Values{})
	require.NoError(t, err)
	assert.Equal(t, Default(), def)
}
