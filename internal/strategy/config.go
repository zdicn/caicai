// Package strategy 可变策略参数的单一事实来源（零项目依赖）。
//
// 边界：
//   - 固定业务规则（球位规格、官方奖级、奖金、价格、复式档位）在 internal/lottery，本包不重复定义；
//   - 统计/抓取/缓存/图表不持有任何策略常量，只接收 Config；
//   - 调整策略只需改配置或预设，不触碰其他模块。
package strategy

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

// Strategy 选号策略类型（权重来源）
type Strategy string

const (
	Theory Strategy = "theory" // 理论均衡：形态去偏 + 并集覆盖最大化
	Hot    Strategy = "hot"    // 热号加权
	Cold   Strategy = "cold"   // 冷号加权
	Omit   Strategy = "omit"   // 遗漏加权
	Random Strategy = "random" // 均匀随机对照
)

// Config 全部可调整的策略参数。
// 所有字段都有明确生效点，不设无效旋钮。
type Config struct {
	Strategy           string  `json:"strategy"`             // theory / hot / cold / omit / random
	PickCount          int     `json:"pick_count"`           // 每期单式注数
	WeightFloor        float64 `json:"weight_floor"`         // 加权抽样时每号权重保底（hot/cold/omit）
	SumSigma           float64 `json:"sum_sigma"`            // 和值典型域 σ 倍数（theory）
	SpanQuantileLo     float64 `json:"span_quantile_lo"`     // 跨度分位下界
	SpanQuantileHi     float64 `json:"span_quantile_hi"`     // 跨度分位上界
	HyperSigma         float64 `json:"hyper_sigma"`          // 奇偶/大小超几何 σ 倍数
	CandidateCount     int     `json:"candidate_count"`      // 候选池规模
	ShapeAttempts      int     `json:"shape_attempts"`       // 单注典型域采样尝试上限
	DiverseWeightMain  float64 `json:"diverse_weight_main"`  // 主球位并集增益权重
	DiverseWeightExtra float64 `json:"diverse_weight_extra"` // 副球位并集增益权重
	ShapePenalty       float64 `json:"shape_penalty"`        // 形态偏离惩罚系数（后端留样）
	PoolKeep           int     `json:"pool_keep"`            // 后端留样每档保留候选数
	DistinctExtra      bool    `json:"distinct_extra"`       // 副球位跨注去重
	BandMinPer         int     `json:"band_min_per"`         // 复式三区间各保底码数
	TargetSpread       float64 `json:"target_spread"`        // 位选型和值目标 σ 跨度（-s..+s）
}

// Default 返回默认理论均衡参数（与 v0.28 行为等价）。
func Default() Config {
	return Config{
		Strategy:           string(Theory),
		PickCount:          5,
		WeightFloor:        0.15,
		SumSigma:           1.0,
		SpanQuantileLo:     0.10,
		SpanQuantileHi:     0.90,
		HyperSigma:         1.0,
		CandidateCount:     160,
		ShapeAttempts:      120,
		DiverseWeightMain:  3.0,
		DiverseWeightExtra: 1.0,
		ShapePenalty:       0.5,
		PoolKeep:           16,
		DistinctExtra:      true,
		BandMinPer:         1,
		TargetSpread:       2.0,
	}
}

// Preset 命名参数预设
type Preset struct {
	Key    string `json:"key"`
	Name   string `json:"name"`
	Desc   string `json:"desc"`
	Config Config `json:"config"`
}

// Presets 返回可选预设（类型 + 参数组合）。
func Presets() []Preset {
	d := Default()
	tight := d
	tight.SumSigma = 0.6
	tight.SpanQuantileLo = 0.20
	tight.SpanQuantileHi = 0.80
	tight.HyperSigma = 0.6
	tight.ShapePenalty = 1.0

	wide := d
	wide.PickCount = 8
	wide.CandidateCount = 400
	wide.ShapeAttempts = 200
	wide.DiverseWeightMain = 4.0
	wide.BandMinPer = 1

	pure := d
	pure.Strategy = string(Random)
	pure.DistinctExtra = false

	omitting := d
	omitting.Strategy = string(Omit)
	omitting.WeightFloor = 0.05

	return []Preset{
		{Key: "balanced", Name: "理论均衡（默认）", Desc: "形态去偏 + 5 注并集分散 + 副球位去重", Config: d},
		{Key: "tight", Name: "窄形态约束", Desc: "和值/奇偶/跨度收紧到更典型的中心区间", Config: tight},
		{Key: "wide", Name: "宽覆盖组合", Desc: "8 注单式、更大候选池，提高期级至少中一注概率", Config: wide},
		{Key: "omit", Name: "遗漏加权", Desc: "按当前遗漏加权选号，仅作结构化对照", Config: omitting},
		{Key: "pure_random", Name: "纯随机对照", Desc: "均匀独立抽样、不去做重，用于基线比较", Config: pure},
	}
}

// Field 参数元信息：供前端动态渲染表单，避免两端文案/范围漂移。
type Field struct {
	Key     string   `json:"key"`
	Label   string   `json:"label"`
	Group   string   `json:"group"`
	Type    string   `json:"type"` // int / float / bool / enum
	Min     float64  `json:"min,omitempty"`
	Max     float64  `json:"max,omitempty"`
	Step    float64  `json:"step,omitempty"`
	Options []string `json:"options,omitempty"`
	Desc    string   `json:"desc"`
}

// Fields 参数说明与合法范围
func Fields() []Field {
	return []Field{
		{Key: "strategy", Label: "策略类型", Group: "策略", Type: "enum", Options: []string{"theory", "hot", "cold", "omit", "random"}, Desc: "theory=形态去偏；hot/cold/omit=按统计加权；random=均匀对照"},
		{Key: "pick_count", Label: "每期单式注数", Group: "覆盖", Type: "int", Min: 1, Max: 20, Step: 1, Desc: "每期留样/推荐的单式注数；注数越多期级覆盖越高，成本线性增加"},
		{Key: "distinct_extra", Label: "副球位去重", Group: "覆盖", Type: "bool", Desc: "蓝球/后区/特别号跨注尽量不重复；注级概率不变，提高期级至少中一注概率"},
		{Key: "diverse_weight_main", Label: "主球位分散权重", Group: "覆盖", Type: "float", Min: 0, Max: 10, Step: 0.5, Desc: "贪心选注时主球位新增号码的权重"},
		{Key: "diverse_weight_extra", Label: "副球位分散权重", Group: "覆盖", Type: "float", Min: 0, Max: 10, Step: 0.5, Desc: "贪心选注时副球位新增号码的权重"},
		{Key: "sum_sigma", Label: "和值 σ 倍数", Group: "形态", Type: "float", Min: 0.3, Max: 3, Step: 0.1, Desc: "理论均衡时将和值约束在均值 ±Nσ；越小越贴近中心"},
		{Key: "span_quantile_lo", Label: "跨度分位下界", Group: "形态", Type: "float", Min: 0.01, Max: 0.49, Step: 0.01, Desc: "跨度精确分布的分位下界（默认 P10）"},
		{Key: "span_quantile_hi", Label: "跨度分位上界", Group: "形态", Type: "float", Min: 0.51, Max: 0.99, Step: 0.01, Desc: "跨度精确分布的分位上界（默认 P90）"},
		{Key: "hyper_sigma", Label: "奇偶/大小 σ 倍数", Group: "形态", Type: "float", Min: 0.3, Max: 3, Step: 0.1, Desc: "超几何分布 ±Nσ 边界，规避全奇/全偶等扎堆形态"},
		{Key: "band_min_per", Label: "复式三区间保底", Group: "形态", Type: "int", Min: 0, Max: 3, Step: 1, Desc: "复式号池在低/中/高三个区间各保底选码数"},
		{Key: "target_spread", Label: "位选型目标跨度", Group: "形态", Type: "float", Min: 0, Max: 8, Step: 0.5, Desc: "3D/排列3 的和值目标覆盖总宽度（σ 单位，默认 2.0 即均值 ±1σ）"},
		{Key: "weight_floor", Label: "权重保底", Group: "抽样", Type: "float", Min: 0.01, Max: 1, Step: 0.01, Desc: "热/冷/遗漏加权时每号最低权重，避免硬性排除"},
		{Key: "candidate_count", Label: "候选池规模", Group: "抽样", Type: "int", Min: 20, Max: 600, Step: 20, Desc: "贪心选注前生成的候选候数量；越大计算越慢"},
		{Key: "shape_attempts", Label: "典型域尝试次数", Group: "抽样", Type: "int", Min: 20, Max: 500, Step: 20, Desc: "单注落入典型域的最大尝试次数"},
		{Key: "shape_penalty", Label: "形态惩罚系数", Group: "抽样", Type: "float", Min: 0, Max: 5, Step: 0.1, Desc: "后端留样核验中形态偏离的扣分权重"},
		{Key: "pool_keep", Label: "留样候选保留数", Group: "抽样", Type: "int", Min: 4, Max: 64, Step: 2, Desc: "后端留样每注从多少高分候选中挑选"},
	}
}

func clamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// Normalize 逐字段钳制到合法范围，保证下游无需重复防御。
func (c Config) Normalize() Config {
	switch Strategy(c.Strategy) {
	case Theory, Hot, Cold, Omit, Random:
	default:
		c.Strategy = string(Theory)
	}
	c.PickCount = clampInt(c.PickCount, 1, 20)
	c.WeightFloor = clamp(c.WeightFloor, 0.01, 1)
	c.SumSigma = clamp(c.SumSigma, 0.3, 3)
	c.SpanQuantileLo = clamp(c.SpanQuantileLo, 0.01, 0.49)
	c.SpanQuantileHi = clamp(c.SpanQuantileHi, 0.51, 0.99)
	if c.SpanQuantileHi-c.SpanQuantileLo < 0.02 {
		c.SpanQuantileHi = clamp(c.SpanQuantileLo+0.02, 0.51, 0.99)
	}
	c.HyperSigma = clamp(c.HyperSigma, 0.3, 3)
	c.CandidateCount = clampInt(c.CandidateCount, 20, 600)
	c.ShapeAttempts = clampInt(c.ShapeAttempts, 20, 500)
	c.DiverseWeightMain = clamp(c.DiverseWeightMain, 0, 10)
	c.DiverseWeightExtra = clamp(c.DiverseWeightExtra, 0, 10)
	c.ShapePenalty = clamp(c.ShapePenalty, 0, 5)
	c.PoolKeep = clampInt(c.PoolKeep, 4, 64)
	c.BandMinPer = clampInt(c.BandMinPer, 0, 3)
	c.TargetSpread = clamp(c.TargetSpread, 0, 8)
	return c
}

// ConfigResponse GET /api/v1/strategy/config 响应
type ConfigResponse struct {
	Default Config   `json:"default"`
	Active  Config   `json:"active"` // 当前持久化生效配置（自动抓取/前瞻台账使用）
	Presets []Preset `json:"presets"`
	Fields  []Field  `json:"fields"`
}

// Info 返回策略模块元信息；active 为当前生效配置。
func Info(active Config) ConfigResponse {
	return ConfigResponse{Default: Default(), Active: active.Normalize(), Presets: Presets(), Fields: Fields()}
}

// ParseJSON 解析完整策略配置并规范化；空字符串返回默认配置。
func ParseJSON(raw string) (Config, error) {
	cfg := Default()
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return cfg, nil
	}
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		return cfg, fmt.Errorf("策略配置 JSON 无效: %v", err)
	}
	return cfg.Normalize(), nil
}

// FromQuery 支持 config=<JSON> 与扁平 query 参数两种传法；未传参数时用默认配置。
func FromQuery(q url.Values) (Config, error) {
	cfg := Default()
	if raw := strings.TrimSpace(q.Get("config")); raw != "" {
		var err error
		cfg, err = ParseJSON(raw)
		if err != nil {
			return cfg, err
		}
	}
	// 扁平参数可覆盖 JSON 中的单项
	getInt := func(key string, dst *int) error {
		if q.Get(key) == "" {
			return nil
		}
		v, err := strconv.Atoi(q.Get(key))
		if err != nil {
			return fmt.Errorf("%s 需为整数", key)
		}
		*dst = v
		return nil
	}
	getFloat := func(key string, dst *float64) error {
		if q.Get(key) == "" {
			return nil
		}
		v, err := strconv.ParseFloat(q.Get(key), 64)
		if err != nil {
			return fmt.Errorf("%s 需为数字", key)
		}
		*dst = v
		return nil
	}
	if s := q.Get("strategy"); s != "" {
		cfg.Strategy = s
	}
	if s := q.Get("distinct_extra"); s != "" {
		b, err := strconv.ParseBool(s)
		if err != nil {
			return cfg, fmt.Errorf("distinct_extra 需为 true/false")
		}
		cfg.DistinctExtra = b
	}
	for _, p := range []struct {
		key string
		dst *int
	}{
		{"pick_count", &cfg.PickCount},
		{"candidate_count", &cfg.CandidateCount},
		{"shape_attempts", &cfg.ShapeAttempts},
		{"pool_keep", &cfg.PoolKeep},
		{"band_min_per", &cfg.BandMinPer},
	} {
		if err := getInt(p.key, p.dst); err != nil {
			return cfg, err
		}
	}
	for _, p := range []struct {
		key string
		dst *float64
	}{
		{"weight_floor", &cfg.WeightFloor},
		{"sum_sigma", &cfg.SumSigma},
		{"span_quantile_lo", &cfg.SpanQuantileLo},
		{"span_quantile_hi", &cfg.SpanQuantileHi},
		{"hyper_sigma", &cfg.HyperSigma},
		{"diverse_weight_main", &cfg.DiverseWeightMain},
		{"diverse_weight_extra", &cfg.DiverseWeightExtra},
		{"shape_penalty", &cfg.ShapePenalty},
		{"target_spread", &cfg.TargetSpread},
	} {
		if err := getFloat(p.key, p.dst); err != nil {
			return cfg, err
		}
	}
	return cfg.Normalize(), nil
}
