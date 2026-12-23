package importer

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"

	"caipiao/internal/model"
)

// ParseResult 导入结果
type ParseResult struct {
	Draws    []model.Draw
	Failed   []string // 失败行说明
	Total    int
	Inserted int // 去重后实际插入数（由 service 计算）
}

var (
	dateRe  = regexp.MustCompile(`^\d{4}[-/.]\d{1,2}[-/.]\d{1,2}$`)
	issueRe = regexp.MustCompile(`^\d{4,10}$`)
	numRe   = regexp.MustCompile(`^\d+$`)
	sepRe   = regexp.MustCompile(`[,，、\s|/]+`)
)

// ParseCSV 解析 CSV 内容为 Draw 列表
// 期望表头（中英文别名均可）：期号/issue、日期/date、号码/numbers、特别号/special(可选)
// 号码支持逗号分隔；无表头时按 期号,日期,号码[,特别号] 顺序解析
func ParseCSV(reader io.Reader, lottery *model.LotteryConfig) (*ParseResult, error) {
	// 去除 UTF-8 BOM
	buf := make([]byte, 3)
	n, _ := reader.Read(buf)
	if !(n == 3 && buf[0] == 0xEF && buf[1] == 0xBB && buf[2] == 0xBF) {
		reader = io.MultiReader(bytes.NewReader(buf[:n]), reader)
	}

	csvReader := csv.NewReader(reader)
	csvReader.FieldsPerRecord = -1 // 宽松模式：允许每行列数不同（号码可能含逗号）
	rows, err := csvReader.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("CSV 解析失败: %w", err)
	}
	if len(rows) == 0 {
		return nil, fmt.Errorf("CSV 为空")
	}

	res := &ParseResult{}
	hasHeader := false
	colIssue, colDate, colNum, colSpecial := -1, -1, -1, -1

	// 尝试识别表头
	first := rows[0]
	for i, c := range first {
		c = strings.ToLower(strings.TrimSpace(c))
		switch {
		case c == "期号" || c == "issue" || c == "period":
			colIssue = i
		case c == "日期" || c == "date" || c == "开奖日期":
			colDate = i
		case c == "号码" || c == "numbers" || c == "开奖号码" || c == "号码球":
			colNum = i
		case c == "特别号" || c == "special" || c == "蓝球" || c == "后区" || c == "特别号码":
			colSpecial = i
		}
	}
	if colIssue >= 0 && colDate >= 0 && colNum >= 0 {
		hasHeader = true
	}
	if !hasHeader {
		// 默认顺序：期号,日期,号码[,特别号]
		colIssue, colDate, colNum, colSpecial = 0, 1, 2, 3
	}

	start := 0
	if hasHeader {
		start = 1
	}
	for i := start; i < len(rows); i++ {
		row := rows[i]
		lineNo := i + 1
		if len(row) <= max(colIssue, colDate, colNum) {
			res.Failed = append(res.Failed, fmt.Sprintf("第 %d 行: 列数不足", lineNo))
			continue
		}
		issue := strings.TrimSpace(row[colIssue])
		dateStr := strings.TrimSpace(row[colDate])
		numStr := strings.TrimSpace(row[colNum])

		if !issueRe.MatchString(issue) {
			res.Failed = append(res.Failed, fmt.Sprintf("第 %d 行: 期号非法 %q", lineNo, issue))
			continue
		}
		if !dateRe.MatchString(dateStr) {
			res.Failed = append(res.Failed, fmt.Sprintf("第 %d 行: 日期非法 %q", lineNo, dateStr))
			continue
		}
		normalized, err := normalizeDate(dateStr)
		if err != nil {
			res.Failed = append(res.Failed, fmt.Sprintf("第 %d 行: %v", lineNo, err))
			continue
		}

		// 主号码校验：数字型彩种（balls[0].Count==1 且 balls>1）一行含多位数字，
		// 需校验全部位；普通彩种（红球6个）校验 balls[0]
		var mainSpec model.BallSpec
		if len(lottery.Balls) > 1 && lottery.Balls[0].Count == 1 {
			// 数字型：合并所有位的范围为 [0,9]，个数为总位数
			total := 0
			for _, b := range lottery.Balls {
				total += b.Count
			}
			mainSpec = model.BallSpec{Name: "主号码", Count: total, Max: 9, Min: 0}
		} else {
			mainSpec = lottery.Balls[0]
		}
		nums, err := parseNumbers(numStr, mainSpec)
		if err != nil {
			res.Failed = append(res.Failed, fmt.Sprintf("第 %d 行: %v", lineNo, err))
			continue
		}
		var special string
		if colSpecial >= 0 && colSpecial < len(row) {
			// 特别号按第二个球位定义校验（无第二个球位时不校验范围，宽松处理）
			spec := lottery.Balls[0]
			if len(lottery.Balls) > 1 {
				spec = lottery.Balls[1]
			}
			sp, err := parseNumbers(strings.TrimSpace(row[colSpecial]), spec)
			if err != nil {
				res.Failed = append(res.Failed, fmt.Sprintf("第 %d 行: 特别号 %v", lineNo, err))
				continue
			}
			special = strings.Join(sp, ",")
		}

		res.Draws = append(res.Draws, model.Draw{
			LotteryCode: lottery.Code,
			Issue:       issue,
			DrawDate:    normalized,
			Numbers:     strings.Join(nums, ","),
			Special:     special,
			Raw:         strings.Join(row, ","),
		})
		res.Total++
	}
	return res, nil
}

func normalizeDate(s string) (string, error) {
	s = strings.ReplaceAll(s, ".", "-")
	s = strings.ReplaceAll(s, "/", "-")
	parts := strings.Split(s, "-")
	if len(parts) != 3 {
		return "", fmt.Errorf("日期格式错误 %q", s)
	}
	y, _ := strconv.Atoi(parts[0])
	m, _ := strconv.Atoi(parts[1])
	d, _ := strconv.Atoi(parts[2])
	if y < 2000 || y > 2100 || m < 1 || m > 12 || d < 1 || d > 31 {
		return "", fmt.Errorf("日期超出范围 %q", s)
	}
	return fmt.Sprintf("%04d-%02d-%02d", y, m, d), nil
}

// parseNumbers 拆分号码字符串并按球位定义校验
// 规则：每个号码落在 [min,max] 内；个数严格等于 spec.Count
// 数字型彩种（如排列3）的 balls[0] 是"百位"count=1，但一行有 3 位号码 → 调用方需传入合并后的 spec
func parseNumbers(s string, spec model.BallSpec) ([]string, error) {
	if s == "" {
		return nil, fmt.Errorf("号码为空")
	}
	fields := sepRe.Split(s, -1)
	var nums []string
	for _, f := range fields {
		f = strings.TrimSpace(f)
		if f == "" {
			continue
		}
		if !numRe.MatchString(f) {
			return nil, fmt.Errorf("号码含非数字 %q", f)
		}
		n, err := strconv.Atoi(f)
		if err != nil {
			return nil, fmt.Errorf("号码解析失败 %q", f)
		}
		if n < spec.Min || n > spec.Max {
			return nil, fmt.Errorf("号码 %d 超出范围 [%d,%d]", n, spec.Min, spec.Max)
		}
		nums = append(nums, fmt.Sprintf("%02d", n))
	}
	if len(nums) == 0 {
		return nil, fmt.Errorf("无有效号码")
	}
	if len(nums) != spec.Count {
		return nil, fmt.Errorf("号码个数 %d，应为 %d", len(nums), spec.Count)
	}
	return nums, nil
}

// ParseDraws 校验并归一化一批已抓取的数据（抓取管道复用 CSV 的清洗规则）
//
// 规则与 ParseCSV 一致：期号/日期合法性、主号码个数与范围、特别号范围、%02d 归一。
// 主号码个数自适应：按数据实际位数匹配球位定义（福彩 3D 返回 3 位、配置为 5 位时自动取前 3 位）。
func ParseDraws(draws []model.Draw, lottery *model.LotteryConfig) (*ParseResult, error) {
	res := &ParseResult{}
	// 主号码校验规格：数字型（balls[0].Count==1）合并位范围 [0,9]
	var mainSpec model.BallSpec
	if len(lottery.Balls) > 1 && lottery.Balls[0].Count == 1 {
		total := 0
		for _, b := range lottery.Balls {
			total += b.Count
		}
		mainSpec = model.BallSpec{Name: "主号码", Count: total, Max: 9, Min: 0}
	} else if len(lottery.Balls) > 0 {
		mainSpec = lottery.Balls[0]
	} else {
		return nil, fmt.Errorf("无球位定义")
	}
	// 数字型彩种：若数据位数少于配置总位数，按实际位数校验（自适应）
	digitAdaptive := len(lottery.Balls) > 1 && lottery.Balls[0].Count == 1
	for i, d := range draws {
		lineNo := i + 1
		if !issueRe.MatchString(d.Issue) {
			res.Failed = append(res.Failed, fmt.Sprintf("第 %d 行: 期号非法 %q", lineNo, d.Issue))
			continue
		}
		if !dateRe.MatchString(d.DrawDate) {
			res.Failed = append(res.Failed, fmt.Sprintf("第 %d 行: 日期非法 %q", lineNo, d.DrawDate))
			continue
		}
		normalized, err := normalizeDate(d.DrawDate)
		if err != nil {
			res.Failed = append(res.Failed, fmt.Sprintf("第 %d 行: %v", lineNo, err))
			continue
		}
		// 数字型自适应：按实际号码个数裁剪 mainSpec.Count
		adaptSpec := mainSpec
		if digitAdaptive {
			fields := sepRe.Split(d.Numbers, -1)
			actual := 0
			for _, f := range fields {
				if strings.TrimSpace(f) != "" {
					actual++
				}
			}
			if actual > 0 && actual < mainSpec.Count {
				adaptSpec = model.BallSpec{Name: "主号码", Count: actual, Max: mainSpec.Max, Min: mainSpec.Min}
			}
		}
		nums, err := parseNumbers(d.Numbers, adaptSpec)
		if err != nil {
			res.Failed = append(res.Failed, fmt.Sprintf("第 %d 行: %v", lineNo, err))
			continue
		}
		var special string
		if d.Special != "" && len(lottery.Balls) > 1 {
			spec := lottery.Balls[1]
			sp, err := parseNumbers(d.Special, spec)
			if err != nil {
				res.Failed = append(res.Failed, fmt.Sprintf("第 %d 行: 特别号 %v", lineNo, err))
				continue
			}
			special = strings.Join(sp, ",")
		}
		res.Draws = append(res.Draws, model.Draw{
			LotteryCode: lottery.Code,
			Issue:       d.Issue,
			DrawDate:    normalized,
			Numbers:     strings.Join(nums, ","),
			Special:     special,
			Raw:         d.Raw,
		})
		res.Total++
	}
	return res, nil
}
