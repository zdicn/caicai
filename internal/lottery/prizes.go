package lottery

import "fmt"

// Match 一组中奖命中条件：(Main, Extra) 分别为主球位与副球位命中数。
// -1 表示「任意命中数」，用于按位直选与「中任意主号数 + 中蓝球」这类条件。
type Match struct {
	Main  int
	Extra int
}

// PrizeLevel 官方奖级：命中条件、单注奖金与浮动标记。
// 浮动奖 Amount 为显式标注的参考假设值，由当期奖池与中奖注数均分决定。
type PrizeLevel struct {
	Rank      int     `json:"rank"`
	Name      string  `json:"name"`
	Condition string  `json:"condition"`
	Amount    float64 `json:"amount"`
	Floating  bool    `json:"floating"`
	Matches   []Match `json:"-"`
}

type prizeRules struct {
	Levels              []PrizeLevel
	RuleDesc            string
	FloatingAssumptions string
}

// 现行官方奖级表（截至 2026-12）。命中条件与奖金从中奖规则派生，
// 判定、概率、回报率、回本门槛全部共用这一份声明。
var prizeRuleTable = map[string]prizeRules{
	"ssq": {
		RuleDesc:            "双色球：6红+1蓝。一等奖 6+1，二等奖 6+0，三等奖 5+1，四等奖 5+0/4+1，五等奖 4+0/3+1，六等奖中蓝球",
		FloatingAssumptions: "双色球一、二等奖为浮动奖，按参考单注奖金估算：一等奖 500 万元（单注两部分合计最高 1000 万元）、二等奖 15 万元；实际由当期奖池与中奖注数均分决定。特别规定期间的「福运奖」未计入。",
		Levels: []PrizeLevel{
			{Rank: 1, Name: "一等奖", Condition: "6+1", Amount: 5000000, Floating: true, Matches: []Match{{6, 1}}},
			{Rank: 2, Name: "二等奖", Condition: "6+0", Amount: 150000, Floating: true, Matches: []Match{{6, 0}}},
			{Rank: 3, Name: "三等奖", Condition: "5+1", Amount: 3000, Matches: []Match{{5, 1}}},
			{Rank: 4, Name: "四等奖", Condition: "5+0 / 4+1", Amount: 200, Matches: []Match{{5, 0}, {4, 1}}},
			{Rank: 5, Name: "五等奖", Condition: "4+0 / 3+1", Amount: 10, Matches: []Match{{4, 0}, {3, 1}}},
			{Rank: 6, Name: "六等奖", Condition: "中蓝球", Amount: 5, Matches: []Match{{-1, 1}}},
		},
	},
	"dlt": {
		// 2026-01-31 第 26014 期起新规：9 级合并为 7 级
		RuleDesc:            "大乐透（2026 新规 7 级）：一等奖 5+2，二等奖 5+1，三等奖 5+0/4+2，四等奖 4+1，五等奖 4+0/3+2，六等奖 3+1/2+2，七等奖 3+0/2+1/1+2/0+2",
		FloatingAssumptions: "大乐透一、二等奖为浮动奖，按中性情景单注奖金估算：一等奖 700 万元、二等奖 10 万元（若按一等奖封顶 1000 万、二等奖 15 万的高位情景，参考回报率约 58.1%）；固定奖取奖池 <8 亿元口径（5000/300/150/15/5 元，奖池 ≥8 亿元时为 6666/380/200/18/7 元）。追加投注未计入。",
		Levels: []PrizeLevel{
			{Rank: 1, Name: "一等奖", Condition: "5+2", Amount: 7000000, Floating: true, Matches: []Match{{5, 2}}},
			{Rank: 2, Name: "二等奖", Condition: "5+1", Amount: 100000, Floating: true, Matches: []Match{{5, 1}}},
			{Rank: 3, Name: "三等奖", Condition: "5+0 / 4+2", Amount: 5000, Matches: []Match{{5, 0}, {4, 2}}},
			{Rank: 4, Name: "四等奖", Condition: "4+1", Amount: 300, Matches: []Match{{4, 1}}},
			{Rank: 5, Name: "五等奖", Condition: "4+0 / 3+2", Amount: 150, Matches: []Match{{4, 0}, {3, 2}}},
			{Rank: 6, Name: "六等奖", Condition: "3+1 / 2+2", Amount: 15, Matches: []Match{{3, 1}, {2, 2}}},
			{Rank: 7, Name: "七等奖", Condition: "3+0 / 2+1 / 1+2 / 0+2", Amount: 5, Matches: []Match{{3, 0}, {2, 1}, {1, 2}, {0, 2}}},
		},
	},
	"qlc": {
		// 官方仅 7 个奖等（一至三浮动，四至七固定 200/50/10/5 元）
		RuleDesc:            "七乐彩（7 个奖等）：一等奖 7 基本全中，二等奖 6+特别，三等奖 6 基本，四等奖 5+特别，五等奖 5 基本，六等奖 4+特别，七等奖 4 基本",
		FloatingAssumptions: "七乐彩一至三等奖为浮动奖，按参考单注奖金估算：一等奖 100 万元（封顶 500 万元）、二等奖 5000 元、三等奖 1000 元；实际按当期高奖等奖金与中奖注数均分。",
		Levels: []PrizeLevel{
			{Rank: 1, Name: "一等奖", Condition: "7 基本号", Amount: 1000000, Floating: true, Matches: []Match{{7, -1}}},
			{Rank: 2, Name: "二等奖", Condition: "6 基本 + 特别", Amount: 5000, Floating: true, Matches: []Match{{6, 1}}},
			{Rank: 3, Name: "三等奖", Condition: "6 基本号", Amount: 1000, Floating: true, Matches: []Match{{6, 0}}},
			{Rank: 4, Name: "四等奖", Condition: "5 基本 + 特别", Amount: 200, Matches: []Match{{5, 1}}},
			{Rank: 5, Name: "五等奖", Condition: "5 基本号", Amount: 50, Matches: []Match{{5, 0}}},
			{Rank: 6, Name: "六等奖", Condition: "4 基本 + 特别", Amount: 10, Matches: []Match{{4, 1}}},
			{Rank: 7, Name: "七等奖", Condition: "4 基本号", Amount: 5, Matches: []Match{{4, 0}}},
		},
	},
	"fc3d": positionalPrizeRules,
	"pl3":  positionalPrizeRules,
}

var positionalPrizeRules = prizeRules{
	RuleDesc:            "福彩3D / 排列3：按「按位直选全中」（3 位顺序完全一致）判中奖，按位命中数单独列出",
	FloatingAssumptions: "福彩3D / 排列3 均为固定奖，无浮动奖假设；本工具按「按位直选全中」（单选，1040 元）计奖，组选 3（346 元）/ 组选 6（173 元）不在此口径内。",
	Levels: []PrizeLevel{
		{Rank: 1, Name: "直选", Condition: "3 位按位全中", Amount: 1040, Matches: []Match{{3, -1}}},
	},
}

// datedPrizeVersion 按开奖日期生效的历史奖级版本（仅大乐透有已核实的版本切换）。
// 字符串日期采用 YYYY-MM-DD，字典序即时间序；To 为空表示至今有效。
type datedPrizeVersion struct {
	Key    string
	From   string
	To     string
	Approx bool // 早于已知最早版本的日期，回退到该版本时标记为近似
	Rules  prizeRules
}

var dlt2019Rules = prizeRules{
	RuleDesc:            "大乐透（2019 规则 9 级，适用 2019-02-20 至 2026-01-30）：一等奖 5+2，二等奖 5+1，三等奖 5+0，四等奖 4+2，五等奖 4+1，六等奖 3+2，七等奖 4+0，八等奖 3+1/2+2，九等奖 3+0/2+1/1+2/0+2",
	FloatingAssumptions: "大乐透 2019 规则一、二等奖为浮动奖，按中性情景单注奖金估算：一等奖 700 万元、二等奖 10 万元；固定奖 10000/3000/300/200/100/15/5 元。追加投注未计入。",
	Levels: []PrizeLevel{
		{Rank: 1, Name: "一等奖", Condition: "5+2", Amount: 7000000, Floating: true, Matches: []Match{{5, 2}}},
		{Rank: 2, Name: "二等奖", Condition: "5+1", Amount: 100000, Floating: true, Matches: []Match{{5, 1}}},
		{Rank: 3, Name: "三等奖", Condition: "5+0", Amount: 10000, Matches: []Match{{5, 0}}},
		{Rank: 4, Name: "四等奖", Condition: "4+2", Amount: 3000, Matches: []Match{{4, 2}}},
		{Rank: 5, Name: "五等奖", Condition: "4+1", Amount: 300, Matches: []Match{{4, 1}}},
		{Rank: 6, Name: "六等奖", Condition: "3+2", Amount: 200, Matches: []Match{{3, 2}}},
		{Rank: 7, Name: "七等奖", Condition: "4+0", Amount: 100, Matches: []Match{{4, 0}}},
		{Rank: 8, Name: "八等奖", Condition: "3+1 / 2+2", Amount: 15, Matches: []Match{{3, 1}, {2, 2}}},
		{Rank: 9, Name: "九等奖", Condition: "3+0 / 2+1 / 1+2 / 0+2", Amount: 5, Matches: []Match{{3, 0}, {2, 1}, {1, 2}, {0, 2}}},
	},
}

var datedPrizeVersions = map[string][]datedPrizeVersion{
	"dlt": {
		{Key: "dlt-2019-9", From: "2019-02-20", To: "2026-01-30", Rules: dlt2019Rules},
		{Key: "dlt-2026-7", From: "2026-01-31", Rules: prizeRuleTable["dlt"]},
	},
}

// versionOn 返回指定彩种、开奖日期适用的奖级版本。date 为空时返回现行版本。
func versionOn(code, date string) (prizeRules, string, bool) {
	versions := datedPrizeVersions[code]
	if date == "" || len(versions) == 0 {
		return prizeRuleTable[code], "current", false
	}
	if date >= versions[len(versions)-1].From {
		last := versions[len(versions)-1]
		return last.Rules, last.Key, false
	}
	for i := range versions {
		v := versions[i]
		if date >= v.From && (v.To == "" || date <= v.To) {
			return v.Rules, v.Key, false
		}
	}
	// 早于已建模的最早版本：回退并标记近似（2014-05-07~2019-02-19 大乐透为 6 级）
	first := versions[0]
	approxCopy := first.Rules
	approxCopy.RuleDesc = "【近似】" + first.Rules.RuleDesc + "；该日期早于已建模版本，回退按最早版本结算"
	return approxCopy, first.Key + "+approx", true
}

// JudgeOn 按开奖日期适用版本判定 (主球命中, 副球命中) 的奖级。
// 返回奖级名、奖级序号、版本键、是否近似版本。date 为空等价于现行 Judge。
func JudgeOn(code, date string, m, e int) (string, int, string, bool) {
	r, key, approx := versionOn(code, date)
	for _, lv := range r.Levels {
		for _, mt := range lv.Matches {
			if (mt.Main < 0 || mt.Main == m) && (mt.Extra < 0 || mt.Extra == e) {
				return lv.Name, lv.Rank, key, approx
			}
		}
	}
	return "未中奖", 0, key, approx
}

// LevelsOn 按开奖日期适用版本返回奖级表副本（含命中条件 Matches），供统计层按
// 「实际命中数」(主球命中 mh, 副球命中 eh) 做精确奖级聚合；与 JudgeOn 的入参语义不同，
// 后者传入的是开奖号数而不是命中数。
func LevelsOn(code, date string) ([]PrizeLevel, bool) {
	if _, ok := prizeRuleTable[code]; !ok {
		return nil, false
	}
	v, _, _ := versionOn(code, date)
	return append([]PrizeLevel(nil), v.Levels...), true
}

// PayoutOn 按开奖日期适用版本返回指定奖级的单注奖金及是否浮动奖。
func PayoutOn(code, date string, rank int) (float64, bool) {
	if rank <= 0 {
		return 0, false
	}
	r, _, _ := versionOn(code, date)
	for _, lv := range r.Levels {
		if lv.Rank == rank {
			return lv.Amount, lv.Floating
		}
	}
	return 0, false
}

// RuleDescOn 按开奖日期返回奖级说明、版本键与是否近似版本。
func RuleDescOn(code, date string) (string, string, bool) {
	r, key, approx := versionOn(code, date)
	return r.RuleDesc, key, approx
}

func fillRules(s *Spec) {
	if r, ok := prizeRuleTable[s.Code]; ok {
		s.Levels = r.Levels
		s.RuleDesc = r.RuleDesc
		s.FloatingAssumptions = r.FloatingAssumptions
	}
}

// Judge 按官方奖级表判定 (主球位命中数 m, 副球位命中数 e) 对应奖级。
// 按 Rank 升序匹配首个满足条件的奖级；未中奖返回 ("未中奖", 0)。
// 按位直选型只传 m（命中位数），e 传 0 即可。
func Judge(code string, m, e int) (string, int) {
	r, ok := prizeRuleTable[code]
	if !ok {
		return "未中奖", 0
	}
	for _, lv := range r.Levels {
		for _, mt := range lv.Matches {
			if (mt.Main < 0 || mt.Main == m) && (mt.Extra < 0 || mt.Extra == e) {
				return lv.Name, lv.Rank
			}
		}
	}
	return "未中奖", 0
}

// RuleDesc 返回该彩种的奖级说明文案
func RuleDesc(code string) string {
	if r, ok := prizeRuleTable[code]; ok {
		return r.RuleDesc
	}
	return ""
}

// PayoutTable 返回官方奖级奖金表、返奖率与浮动奖假设（复制，避免外部修改）
func PayoutTable(code string) ([]PrizeLevel, float64, float64, string, bool) {
	s, ok := ByCode(code)
	if !ok {
		return nil, 0, 0, "", false
	}
	levels := append([]PrizeLevel(nil), s.Levels...)
	return levels, s.OfficialReturnRate, s.CurrentPrizeRate, s.FloatingAssumptions, true
}

// PayoutOfRank 返回指定奖级的单注奖金及是否浮动奖
func PayoutOfRank(code string, rank int) (float64, bool) {
	if rank <= 0 {
		return 0, false
	}
	levels, _, _, _, ok := PayoutTable(code)
	if !ok {
		return 0, false
	}
	for _, lv := range levels {
		if lv.Rank == rank {
			return lv.Amount, lv.Floating
		}
	}
	return 0, false
}

// BreakevenText 给出「本期中 1 注即回本」的最低奖级门槛
func BreakevenText(code string, cost int64) string {
	levels, _, _, _, ok := PayoutTable(code)
	if !ok || cost <= 0 {
		return ""
	}
	for i := len(levels) - 1; i >= 0; i-- {
		lv := levels[i]
		if lv.Amount >= float64(cost) {
			suffix := ""
			if lv.Floating {
				suffix = "（浮动奖参考值）"
			}
			return fmt.Sprintf("中 1 注%s（¥%.0f）%s即回本", lv.Name, lv.Amount, suffix)
		}
	}
	return "单注奖金不足以覆盖本期投入，需多注中奖或浮动奖超参考值方可回本"
}
