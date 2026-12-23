package lottery

// Comb 组合数 C(n,k)，越界返回 0
func Comb(n, k int) int64 {
	if k < 0 || k > n || n < 0 {
		return 0
	}
	if k > n-k {
		k = n - k
	}
	var r int64 = 1
	for i := 1; i <= k; i++ {
		r = r * int64(n-k+i) / int64(i)
	}
	return r
}

// TotalCombos 彩种全部可能的完整组合数：∏ C(n_i, k_i)
func TotalCombos(counts, ranges []int) int64 {
	if len(counts) == 0 || len(counts) != len(ranges) {
		return 0
	}
	total := int64(1)
	for i := range counts {
		total *= Comb(ranges[i], counts[i])
	}
	return total
}

// TierAdds 小复式 / 大复式各球位在每注取号数基础上增加的选号个数
var TierAdds = [2]int{1, 2}

// TierKeys / TierNames 与 TierAdds 一一对应
var TierKeys = [2]string{"small", "large"}
var TierNames = [2]string{"小复式", "大复式"}

// PoolSizes 按各球位「每注取号数 + add」生成复式号池长度（不超过号段长度）
func PoolSizes(add int, counts, ranges []int) []int {
	out := make([]int, len(counts))
	for i, k := range counts {
		m := k + add
		if m > ranges[i] {
			m = ranges[i]
		}
		if m < k {
			m = k
		}
		out[i] = m
	}
	return out
}

// TicketCount 复式号池覆盖的完整注数：∏ C(m_i, k_i)
func TicketCount(pools, counts []int) int64 {
	if len(pools) == 0 || len(pools) != len(counts) {
		return 0
	}
	n := int64(1)
	for i, m := range pools {
		n *= Comb(m, counts[i])
	}
	return n
}

// Cost 按每注 2 元计算投入成本
func Cost(combos int64) int64 {
	return int64(TicketPrice) * combos
}
