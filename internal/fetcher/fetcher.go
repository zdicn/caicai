package fetcher

import (
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"regexp"
	"strings"
	"time"

	"caipiao/internal/model"
)

// Source 数据源定义：彩种代码 → 抓取方式
type Source struct {
	Code string // 彩种代码
	Name string // 显示名
	Kind string // cwl（福彩）/ sporttery（体彩）
	Game string // 福彩: ssq/fc3d/qlc；体彩: gameNo（85 大乐透 / 35 排列3）
}

// 内置数据源（配置驱动：新增彩种只加一条 Source）
var sources = map[string]Source{
	"ssq":  {Code: "ssq", Name: "双色球", Kind: "cwl", Game: "ssq"},
	"fc3d": {Code: "fc3d", Name: "福彩3D", Kind: "cwl", Game: "3d"},
	"qlc":  {Code: "qlc", Name: "七乐彩", Kind: "cwl", Game: "qlc"},
	"dlt":  {Code: "dlt", Name: "大乐透", Kind: "sporttery", Game: "85"},
	"pl3":  {Code: "pl3", Name: "排列3", Kind: "sporttery", Game: "35"},
}

// SourceList 全部可抓取彩种
func SourceList() []Source {
	return []Source{
		sources["ssq"], sources["dlt"], sources["fc3d"], sources["qlc"], sources["pl3"],
	}
}

// Supported 是否支持自动抓取
func Supported(code string) bool {
	_, ok := sources[code]
	return ok
}

var dateRe = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}`)

// MaxLimit 单次接口最大返回量（福彩 issueCount 实测支持 1000+；
// 彩票历史数据 2003 年至今约 3500 期，回补需分页循环）
const MaxLimit = 1000

// Fetch 抓取彩种最近 limit 期开奖数据（带指数退避重试）
func Fetch(code string, limit int) ([]model.Draw, error) {
	src, ok := sources[code]
	if !ok {
		return nil, fmt.Errorf("彩种 %s 暂不支持自动抓取（支持: ssq/dlt/fc3d/qlc/pl3）", code)
	}
	if limit <= 0 || limit > MaxLimit {
		limit = 30
	}
	var draws []model.Draw
	var err error
	// 重试 3 次：1s / 3s / 9s 指数退避
	for attempt := 0; attempt < 3; attempt++ {
		switch src.Kind {
		case "cwl":
			draws, err = fetchCWL(src.Code, src.Game, limit)
		case "sporttery":
			draws, err = fetchSporttery(src.Code, src.Game, limit)
		default:
			return nil, fmt.Errorf("未知数据源类型 %s", src.Kind)
		}
		if err == nil {
			return draws, nil
		}
		if attempt < 2 {
			time.Sleep(time.Duration(math.Pow(3, float64(attempt))) * time.Second)
		}
	}
	return nil, fmt.Errorf("抓取失败（重试 3 次）: %w", err)
}

// Backfill 历史回补：分页抓取该彩种全部可得历史数据（最多 maxTotal 期）
// 福彩单请求上限 1000 期；体彩按 pageSize=100 翻页直到无更多数据。
func Backfill(code string, maxTotal int) ([]model.Draw, error) {
	src, ok := sources[code]
	if !ok {
		return nil, fmt.Errorf("彩种 %s 暂不支持自动抓取", code)
	}
	if maxTotal <= 0 || maxTotal > 20000 {
		maxTotal = 5000
	}
	switch src.Kind {
	case "cwl":
		// 福彩接口单请求最多 1000 期，直接取满
		n := Min(MaxLimit, maxTotal)
		draws, err := fetchCWL(code, src.Game, n)
		if err != nil {
			return nil, err
		}
		if len(draws) > maxTotal {
			draws = draws[:maxTotal]
		}
		return draws, nil
	case "sporttery":
		return backfillSporttery(code, src.Game, maxTotal)
	}
	return nil, fmt.Errorf("未知数据源类型 %s", src.Kind)
}

// backfillSporttery 体彩分页回补：每页 100 期，翻页直到取满或接口无更多数据
func backfillSporttery(code, gameNo string, maxTotal int) ([]model.Draw, error) {
	const pageSize = 100
	all := make([]model.Draw, 0, min(maxTotal, pageSize*2))
	for page := 1; len(all) < maxTotal; page++ {
		var draws []model.Draw
		var err error
		for attempt := 0; attempt < 3; attempt++ {
			draws, err = fetchSportteryPage(code, gameNo, pageSize, page)
			if err == nil {
				break
			}
			if attempt < 2 {
				time.Sleep(time.Duration(math.Pow(3, float64(attempt))) * time.Second)
			}
		}
		if err != nil {
			return nil, fmt.Errorf("第 %d 页抓取失败: %w", page, err)
		}
		if len(draws) == 0 {
			break // 无更多历史
		}
		all = append(all, draws...)
		if len(draws) < pageSize {
			break // 末页
		}
		time.Sleep(300 * time.Millisecond) // 翻页间隔防限流
	}
	if len(all) > maxTotal {
		all = all[:maxTotal]
	}
	return all, nil
}

// fetchSportteryPage 抓取体彩指定页（page 从 1 起）
func fetchSportteryPage(code, gameNo string, pageSize, page int) ([]model.Draw, error) {
	return fetchSportteryPaged(code, gameNo, pageSize, page)
}

func Min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// ===== 福彩官网接口（中彩网 cwl.gov.cn）=====

type cwlResp struct {
	State  int       `json:"state"`
	Result []cwlDraw `json:"result"`
}

type cwlDraw struct {
	Code string // 期号
	Date string // "2026-12-22(二)"
	Red  string // "09,10,17,19,29,33"（数字型为 "4,2,7"）
	Blue string // 蓝球/特别号，可能为空
}

// cwlDraw 自定义反序列化：兼容接口返回的 PascalCase 与 snake_case 两种命名
func (r *cwlDraw) UnmarshalJSON(data []byte) error {
	var raw map[string]interface{}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	pick := func(keys ...string) string {
		for _, k := range keys {
			if v, ok := raw[k]; ok && v != nil {
				if s, ok := v.(string); ok {
					return s
				}
			}
		}
		return ""
	}
	r.Code = pick("code", "Code")
	r.Date = pick("date", "Date")
	r.Red = pick("red", "Red")
	r.Blue = pick("blue", "Blue")
	return nil
}

func fetchCWL(code, game string, limit int) ([]model.Draw, error) {
	url := fmt.Sprintf("https://www.cwl.gov.cn/cwl_admin/front/cwlkj/search/kjxx/findDrawNotice?name=%s&issueCount=%d", game, limit)
	body, err := httpGet(url)
	if err != nil {
		return nil, err
	}
	var resp cwlResp
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("解析福彩响应失败: %w", err)
	}
	if len(resp.Result) == 0 {
		return nil, fmt.Errorf("福彩接口无数据")
	}
	draws := make([]model.Draw, 0, len(resp.Result))
	for _, r := range resp.Result {
		draws = append(draws, model.Draw{
			LotteryCode: code,
			Issue:       r.Code,
			DrawDate:    normalizeDate(r.Date),
			Numbers:     normalizeNumbers(r.Red),
			Special:     normalizeNumbers(r.Blue),
			Raw:         r.Red,
		})
	}
	return draws, nil
}

// ===== 体彩官网接口（sporttery.cn）=====

type stResp struct {
	Value struct {
		List []stDraw `json:"list"`
	} `json:"value"`
}

type stDraw struct {
	Num    string
	Time   string
	Result string
}

// stDraw 自定义反序列化：兼容接口返回的 PascalCase 与 snake_case
func (r *stDraw) UnmarshalJSON(data []byte) error {
	var raw map[string]interface{}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	pick := func(keys ...string) string {
		for _, k := range keys {
			if v, ok := raw[k]; ok && v != nil {
				if s, ok := v.(string); ok {
					return s
				}
			}
		}
		return ""
	}
	r.Num = pick("lotteryDrawNum", "lottery_draw_num")
	r.Time = pick("lotteryDrawTime", "lottery_draw_time")
	r.Result = pick("lotteryDrawResult", "lottery_draw_result")
	return nil
}

func fetchSporttery(code, gameNo string, limit int) ([]model.Draw, error) {
	return fetchSportteryPaged(code, gameNo, limit, 1)
}

func fetchSportteryPaged(code, gameNo string, pageSize, pageNo int) ([]model.Draw, error) {
	url := fmt.Sprintf("https://webapi.sporttery.cn/gateway/lottery/getHistoryPageListV1.qry?gameNo=%s&provinceId=0&pageSize=%d&isVerify=1&pageNo=%d", gameNo, pageSize, pageNo)
	body, err := httpGetHeader(url, map[string]string{
		"Referer": "https://static.sporttery.cn/",
	})
	if err != nil {
		return nil, err
	}
	var resp stResp
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("解析体彩响应失败: %w", err)
	}
	if len(resp.Value.List) == 0 {
		return nil, fmt.Errorf("体彩接口无数据")
	}
	draws := make([]model.Draw, 0, len(resp.Value.List))
	for _, r := range resp.Value.List {
		nums := splitFields(r.Result)
		var main, special string
		if code == "dlt" && len(nums) > 5 {
			// 大乐透：前 5 前区 + 后 2 后区
			main = strings.Join(nums[:5], ",")
			special = strings.Join(nums[5:], ",")
		} else {
			main = strings.Join(nums, ",")
		}
		draws = append(draws, model.Draw{
			LotteryCode: code,
			Issue:       r.Num,
			DrawDate:    normalizeDate(r.Time),
			Numbers:     main,
			Special:     special,
			Raw:         r.Result,
		})
	}
	return draws, nil
}

// ===== 工具 =====

var httpClient = &http.Client{Timeout: 15 * time.Second}

func httpGet(url string) ([]byte, error) {
	return httpGetHeader(url, nil)
}

func httpGetHeader(url string, extra map[string]string) ([]byte, error) {
	req, _ := http.NewRequest("GET", url, nil)
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64)")
	for k, v := range extra {
		req.Header.Set(k, v)
	}
	res, err := httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("请求接口失败: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("接口返回状态 %d", res.StatusCode)
	}
	body, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, fmt.Errorf("读取响应失败: %w", err)
	}
	return body, nil
}

// normalizeDate 提取 YYYY-MM-DD（兼容 "2026-12-22(二)"）
func normalizeDate(s string) string {
	m := dateRe.FindString(s)
	if m != "" {
		return m
	}
	return s
}

// normalizeNumbers 归一化号码：空格/逗号统一为逗号，去空项
func normalizeNumbers(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	fields := splitFields(s)
	return strings.Join(fields, ",")
}

func splitFields(s string) []string {
	s = strings.ReplaceAll(s, ",", " ")
	parts := strings.Fields(s)
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

