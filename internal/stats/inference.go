package stats

import (
	"fmt"
	"math"
	"sort"
)

// InferenceResult 小样本稳健统计推断：不依赖正态近似，回答「策略是否真的优于随机」。
type InferenceResult struct {
	WilsonRoundWinCI    [2]float64 `json:"wilson_round_win_ci"`   // 推荐期级中奖率 Wilson 95% 区间
	RandomRoundWinCI    [2]float64 `json:"random_round_win_ci"`   // 随机基线期级中奖率 Wilson 95% 区间
	McNemarB            int        `json:"mcnemar_b"`             // 推荐中奖且随机未中奖的期数
	McNemarC            int        `json:"mcnemar_c"`             // 推荐未中奖且随机中奖的期数
	McNemarP            float64    `json:"mcnemar_p"`             // 精确双侧 McNemar p 值
	BootstrapCI         [2]float64 `json:"bootstrap_ci"`          // 配对区块 Bootstrap：平均每期命中差的 95% 区间
	BlockSize           int        `json:"block_size"`            // 区块长度
	RoundWinSignificant bool       `json:"round_win_significant"` // 期级中奖率是否显著优于随机（McNemar p<0.05 且 b>c）
	HitDiffSignificant  bool       `json:"hit_diff_significant"`  // 注级命中数差是否显著非零（Bootstrap 95% 区间不含 0）
	Significant         bool       `json:"significant"`           // 上述两项任一显著
	ExactTheoryP        float64    `json:"exact_theory_p"`        // 相对结构感知精确理论零假设的泊松二项双侧 p（0 表示未计算）
	ExactTheoryExpected float64    `json:"exact_theory_expected"` // 精确理论期望中奖期数
	ExactTheoryVerdict  string     `json:"exact_theory_verdict"`  // 相对精确理论的判读
	Verdict             string     `json:"verdict"`
}

// wilsonCI 二项比例的 Wilson score 95% 置信区间（小样本/0 中奖时仍稳健）
func wilsonCI(k, n int) [2]float64 {
	if n <= 0 {
		return [2]float64{0, 0}
	}
	z := 1.959963984540054
	p := float64(k) / float64(n)
	den := 1 + z*z/float64(n)
	center := p + z*z/(2*float64(n))
	half := z * math.Sqrt(p*(1-p)/float64(n)+z*z/(4*float64(n)*float64(n)))
	lo := (center - half) / den
	hi := (center + half) / den
	if lo < 0 {
		lo = 0
	}
	if hi > 1 {
		hi = 1
	}
	return [2]float64{round(lo, 4), round(hi, 4)}
}

// mcnemarExactP 配对 2×2 表的精确双侧二项检验（b=推荐中/随机未中，c=推荐未中/随机中）
func mcnemarExactP(b, c int) float64 {
	n := b + c
	if n == 0 {
		return 1
	}
	tail := b
	if c < tail {
		tail = c
	}
	sum := 0.0
	for i := 0; i <= tail; i++ {
		sum += comboFloat(n, i)
	}
	p := 2 * sum / math.Pow(2, float64(n))
	if p > 1 {
		p = 1
	}
	return round(p, 5)
}

// ComputeInference 计算留样对照的稳健统计推断。
// pairDiffs 为逐期「推荐合计命中 − 随机合计命中」，用于移动区块 Bootstrap，保留期间依赖结构。
func ComputeInference(roundWins, randWins []bool, pairDiffs []float64, seed uint32) InferenceResult {
	n := len(roundWins)
	res := InferenceResult{
		WilsonRoundWinCI: wilsonCI(countTrue(roundWins), n),
		RandomRoundWinCI: wilsonCI(countTrue(randWins), n),
		BootstrapCI:      [2]float64{0, 0},
	}
	for i := 0; i < n && i < len(randWins); i++ {
		if roundWins[i] && !randWins[i] {
			res.McNemarB++
		} else if !roundWins[i] && randWins[i] {
			res.McNemarC++
		}
	}
	res.McNemarP = mcnemarExactP(res.McNemarB, res.McNemarC)
	block := int(math.Round(math.Sqrt(float64(n))))
	if block < 3 {
		block = 3
	}
	if block > 12 {
		block = 12
	}
	res.BlockSize = block

	if len(pairDiffs) >= 4 {
		m := len(pairDiffs)
		if block > m {
			block = m
			res.BlockSize = block
		}
		rng := newVerifyRNG(seed)
		const B = 2000
		means := make([]float64, B)
		for b := 0; b < B; b++ {
			sum := 0.0
			filled := 0
			for filled < m {
				start := rng.intn(m - block + 1)
				for t := 0; t < block && filled < m; t++ {
					sum += pairDiffs[(start+t)%m]
					filled++
				}
			}
			means[b] = sum / float64(m)
		}
		sort.Float64s(means)
		loIdx := int(math.Floor(0.025 * float64(B-1)))
		hiIdx := int(math.Floor(0.975 * float64(B-1)))
		res.BootstrapCI = [2]float64{round(means[loIdx], 4), round(means[hiIdx], 4)}
		res.HitDiffSignificant = res.BootstrapCI[0] > 0 || res.BootstrapCI[1] < 0
	}
	res.RoundWinSignificant = res.McNemarP < 0.05 && res.McNemarB > res.McNemarC
	res.Significant = res.RoundWinSignificant || res.HitDiffSignificant
	worseRound := res.McNemarP < 0.05 && res.McNemarC > res.McNemarB
	switch {
	case res.RoundWinSignificant && !res.HitDiffSignificant:
		res.Verdict = "检出期级覆盖优势（McNemar p<0.05），但注级命中数差 Bootstrap 区间含 0：收益来自注间分散降低重叠（组合几何），而非号码命中率更高；不构成下期预测"
	case res.RoundWinSignificant && res.BootstrapCI[0] > 0:
		res.Verdict = "期级中奖率与注级命中数均检出优于随机的显著差异（5% 水平）；仍需更长独立样本复核，不构成下期预测"
	case worseRound:
		res.Verdict = "检出期级中奖率显著弱于随机基线（5% 水平），建议检查分散策略或弃用"
	case res.HitDiffSignificant && res.BootstrapCI[1] < 0:
		res.Verdict = "注级命中数显著低于随机基线；覆盖优化牺牲了边际均匀性"
	case res.HitDiffSignificant && res.BootstrapCI[0] > 0:
		res.Verdict = "注级命中数显著高于随机基线，需更多独立样本排除抽样波动"
	default:
		res.Verdict = "未检出与随机基线的显著差异（McNemar p≥0.05 且区块 Bootstrap 区间含 0）；符合独立同分布下任何选号法均无稳定优势的理论预期"
	}
	return res
}

func countTrue(arr []bool) int {
	c := 0
	for _, v := range arr {
		if v {
			c++
		}
	}
	return c
}

// inferenceSeed 推断重采样使用独立确定性种子，与组号种子解耦
func inferenceSeed(parts ...string) uint32 {
	all := append([]string{"inference"}, parts...)
	return verifySeed(all...)
}

// formatInferenceBrief 供日志与前端提示使用的单行摘要
func formatInferenceBrief(in InferenceResult) string {
	return fmt.Sprintf("McNemar p=%.4f, Bootstrap 95%% CI=[%.3f, %.3f]", in.McNemarP, in.BootstrapCI[0], in.BootstrapCI[1])
}
