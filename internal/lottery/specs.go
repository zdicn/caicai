// Package lottery 是国内热门彩种的固定业务规则层（单一事实来源）。
//
// 本包只声明「不随统计口径、界面或策略变化的客观规则」：球位规格、每注价格、
// 官方奖金计提、官方奖级与中奖条件、有效统计起点、纯组合数学与复式档位口径。
// 不依赖项目内其他包，不访问数据库与网络；规则变更只需改本包，
// 后端统计/留样核验与前端展示均从同一份声明派生。
package lottery

// TicketPrice 每注单式投注金额（元）。5 个彩种现行均为 2 元/注。
const TicketPrice = 2.0

// BallSpec 球位定义（与持久化模型字段一致）
type BallSpec struct {
	Name  string `json:"name"`  // 红球/前区/百位...
	Count int    `json:"count"` // 每期开出个数
	Max   int    `json:"max"`   // 号码上限
	Min   int    `json:"min"`   // 号码下限（数字型为 0）
}

// Range 返回该球位号段长度
func (b BallSpec) Range() int { return b.Max - b.Min + 1 }

// Positional 是否按位直选型（每位取 1 个号）
func (b BallSpec) Positional() bool { return b.Count == 1 }

// Spec 彩种完整固定规则：基础规格 + 奖级表 + 说明文案
type Spec struct {
	Code               string
	Name               string
	Source             string
	Sort               int
	Balls              []BallSpec
	PricePerTicket     float64
	OfficialReturnRate float64
	CurrentPrizeRate   float64
	EffectiveFrom      string // 经验证的有效统计起点（结构断点之后）
	FloatingAssumptions string
	RuleDesc           string
	Levels             []PrizeLevel
}

var baseSpecs = []Spec{
	{
		Code: "ssq", Name: "双色球", Sort: 1,
		Source: "手动导入 CSV / 中彩网",
		Balls: []BallSpec{
			{Name: "红球", Count: 6, Max: 33, Min: 1},
			{Name: "蓝球", Count: 1, Max: 16, Min: 1},
		},
		PricePerTicket: TicketPrice, OfficialReturnRate: 0.51, CurrentPrizeRate: 0.49,
	},
	{
		Code: "dlt", Name: "大乐透", Sort: 2,
		Source: "手动导入 CSV / 体彩官网",
		Balls: []BallSpec{
			{Name: "前区", Count: 5, Max: 35, Min: 1},
			{Name: "后区", Count: 2, Max: 12, Min: 1},
		},
		PricePerTicket: TicketPrice, OfficialReturnRate: 0.51, CurrentPrizeRate: 0.49,
		EffectiveFrom: "2014-01-01", // 2007-2013 前区和值均值 +10.9σ，2014 起回到理论值
	},
	{
		Code: "fc3d", Name: "福彩3D", Sort: 3,
		Source: "手动导入 CSV / 中彩网",
		Balls: []BallSpec{
			{Name: "百位", Count: 1, Max: 9, Min: 0},
			{Name: "十位", Count: 1, Max: 9, Min: 0},
			{Name: "个位", Count: 1, Max: 9, Min: 0},
		},
		PricePerTicket: TicketPrice, OfficialReturnRate: 0.53, CurrentPrizeRate: 0.52,
	},
	{
		Code: "pl3", Name: "排列3", Sort: 4,
		Source: "手动导入 CSV / 体彩官网",
		Balls: []BallSpec{
			{Name: "百位", Count: 1, Max: 9, Min: 0},
			{Name: "十位", Count: 1, Max: 9, Min: 0},
			{Name: "个位", Count: 1, Max: 9, Min: 0},
		},
		PricePerTicket: TicketPrice, OfficialReturnRate: 0.53, CurrentPrizeRate: 0.52,
	},
	{
		Code: "qlc", Name: "七乐彩", Sort: 5,
		Source: "手动导入 CSV / 中彩网",
		Balls: []BallSpec{
			{Name: "号码", Count: 7, Max: 30, Min: 1},
			{Name: "特别号", Count: 1, Max: 30, Min: 1},
		},
		PricePerTicket: TicketPrice, OfficialReturnRate: 0.50, CurrentPrizeRate: 0.49,
	},
}

// All 返回全部预置彩种的完整规则（按 Sort 升序，副本安全）
func All() []Spec {
	out := make([]Spec, len(baseSpecs))
	for i, s := range baseSpecs {
		fillRules(&s)
		out[i] = s
	}
	return out
}

// ByCode 取指定彩种的完整规则
func ByCode(code string) (Spec, bool) {
	for _, s := range baseSpecs {
		if s.Code == code {
			fillRules(&s)
			return s, true
		}
	}
	return Spec{}, false
}

// EffectiveFrom 取经验证的有效统计起点（无结构断点返回空串）
func EffectiveFrom(code string) string {
	s, ok := ByCode(code)
	if !ok {
		return ""
	}
	return s.EffectiveFrom
}
