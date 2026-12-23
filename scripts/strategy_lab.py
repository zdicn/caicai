"""固定 5 注单式的覆盖策略对照实验（纯 stdlib，可复现）。

科学前提：均匀独立开奖下，任意单注的中奖概率完全相同，选号无法改变单注概率。
可优化的是 5 注之间的「覆盖结构」：主球位并集分散、副球位去重，降低多注相关性。

用法: python scripts/strategy_lab.py
先校准 current 与 Go API 逐期结果一致，再进行多窗口策略对照。
"""
import json
import math
import sqlite3
import urllib.request
from collections import Counter

DB = "data/caipiao.db"
API = "http://localhost:8080/api/v1/stats/verify"
MASK = 0xFFFFFFFF

CFG = {
    "ssq":  dict(main=(6, 1, 33), extra=(1, 1, 16), pos=False, valid="2014-01-01"),
    "dlt":  dict(main=(5, 1, 35), extra=(2, 1, 12), pos=False, valid="2014-01-01"),
    "qlc":  dict(main=(7, 1, 30), extra=(1, 1, 30), pos=False, valid=None),
    "fc3d": dict(pos=True, valid=None),
    "pl3":  dict(pos=True, valid=None),
}

class RNG:
    """与 Go verify.go mulberry32 逐位一致。"""
    def __init__(self, seed):
        self.s = seed & MASK
    def next(self):
        self.s = (self.s + 0x6D2B79F5) & MASK
        t = self.s
        t = ((t ^ (t >> 15)) * (t | 1)) & MASK
        t ^= (t + (((t ^ (t >> 7)) * (t | 61)) & MASK)) & MASK
        return ((t ^ (t >> 14)) & MASK) / 4294967296.0
    def intn(self, n):
        return int(self.next() * n) if n > 0 else 0

def fnv_seed(*parts):
    h = 0xCBF29CE484222325
    for s in parts:
        for b in (s + "|").encode("utf-8"):
            h ^= b
            h = (h * 0x100000001B3) & 0xFFFFFFFFFFFFFFFF
    return h & MASK

def sample_no_replace(rng, lo, hi, k):
    N = hi - lo + 1
    k = min(k, N)
    pool = list(range(lo, hi + 1))
    for i in range(k):
        j = i + rng.intn(N - i)
        pool[i], pool[j] = pool[j], pool[i]
    return pool[:k]

def combo(n, k):
    if k < 0 or k > n: return 0.0
    k = min(k, n - k)
    v = 1.0
    for i in range(1, k + 1):
        v = v * (n - k + i) / i
    return v

def span_bounds(N, k):
    if k < 2 or N < k: return 0.0, 0.0, float(N)
    w = [0.0] * (N + 1)
    total = mean = 0.0
    for s in range(k - 1, N):
        w[s] = (N - s) * combo(s - 1, k - 2)
        total += w[s]
        mean += s * w[s]
    if total <= 0: return 0.0, 0.0, float(N)
    mean /= total
    cum, lo, hi = 0.0, float(k - 1), float(N - 1)
    for s in range(k - 1, N):
        cum += w[s] / total
        if lo == float(k - 1) and cum >= 0.1: lo = float(s)
        if cum >= 0.9:
            hi = float(s)
            break
    return mean, lo, hi

def prob_odd(lo, hi):
    return sum(1 for v in range(lo, hi + 1) if v % 2) / (hi - lo + 1)

def prob_big(lo, hi):
    mid = (lo + hi) // 2
    return (hi - mid) / (hi - lo + 1)

def load_draws(conn, code):
    cfg = CFG[code]
    rows = conn.execute(
        "select issue, draw_date, numbers, special from draws where lottery_code=? order by draw_date, issue",
        (code,),
    ).fetchall()
    if cfg["valid"]:
        rows = [r for r in rows if r[1] >= cfg["valid"]]
    out = []
    for issue, date, nums, sp in rows:
        m = [int(x) for x in nums.split(",") if x.strip()]
        e = [int(x) for x in sp.split(",") if x.strip()] if sp else []
        out.append(dict(issue=issue, date=date, groups=[m, e] if not cfg["pos"] else [[v] for v in m[:3]]))
    return out

def prize_rule(code):
    if code == "ssq":
        def rule(m, e):
            if m == 6 and e == 1: return 1
            if m == 6 and e == 0: return 2
            if m == 5 and e == 1: return 3
            if (m == 5 and e == 0) or (m == 4 and e == 1): return 4
            if (m == 4 and e == 0) or (m == 3 and e == 1): return 5
            if e == 1: return 6
            return 0
    elif code == "dlt":
        def rule(m, e):
            if m == 5 and e == 2: return 1
            if m == 5 and e == 1: return 2
            if m == 5 and e == 0: return 3
            if m == 4 and e == 2: return 4
            if m == 4 and e == 1: return 5
            if m == 3 and e == 2: return 6
            if m == 4 and e == 0: return 7
            if (m == 3 and e == 1) or (m == 2 and e == 2): return 8
            if (m == 3 and e == 0) or (m == 2 and e == 1) or (m == 1 and e == 2) or (m == 0 and e == 2): return 9
            return 0
    elif code == "qlc":
        def rule(m, e):
            if m == 7: return 1
            if m == 6 and e == 1: return 2
            if m == 6 and e == 0: return 3
            if m == 5 and e == 1: return 4
            if m == 5 and e == 0: return 5
            if m == 4 and e == 1: return 6
            if m == 4 and e == 0: return 7
            if m == 3 and e == 1: return 8
            return 0
    else:
        def rule(m, e): return 1 if m == 3 else 0
    return rule

def hit_counts(pick, actual, pos):
    if pos:
        return sum(1 for a, b in zip(pick, actual) if a[0] == b[0]), 0
    m = len(set(pick[0]) & set(actual[0]))
    e = sum(len(set(a) & set(b)) for a, b in zip(pick[1:], actual[1:]))
    return m, e

# ---------- 策略参数：current 与 Go 逐位一致；其余为最小改动变体 ----------
STRATS = {
    "current":          dict(shape=True,  extra="indep",    gain_weight=1.0, score_weight=0.5, pos_shape=True),
    "no_shape":         dict(shape=False, extra="indep",    gain_weight=1.0, score_weight=0.0, pos_shape=False),
    "extra_distinct":   dict(shape=True,  extra="distinct", gain_weight=1.0, score_weight=0.5, pos_shape=True),
    "spread_main":      dict(shape=True,  extra="distinct", gain_weight=2.0, score_weight=0.2, pos_shape=True),
    "no_shape_spread":  dict(shape=False, extra="distinct", gain_weight=2.0, score_weight=0.0, pos_shape=False),
    "no_shape_posdist": dict(shape=False, extra="distinct", gain_weight=1.0, score_weight=0.0, pos_shape=False, pos_distinct=True),
}

def distinct_extra(rng, lo, hi, ec, n):
    """副球位近似去重：按洗牌顺序循环取，使 n 注尽量覆盖不同号。"""
    pool = list(range(lo, hi + 1))
    for i in range(len(pool) - 1, 0, -1):
        j = rng.intn(i + 1)
        pool[i], pool[j] = pool[j], pool[i]
    out = [[] for _ in range(n)]
    idx = 0
    for _ in range(n):
        for _ in range(ec):
            out[_ if False else (idx // ec)].append(pool[idx % len(pool)])
            idx += 1
    for g in out: g.sort()
    return out

def generate_selection(rng, code, cfg_strat):
    """严格按 Go generateSelectionPicks 的 rng 调用顺序；变体只切换参数。"""
    spec = CFG[code]["main"]
    k, lo, hi = spec
    N = hi - lo + 1
    n = 5
    mu = k * (lo + hi) / 2.0
    sigma = math.sqrt(k * (N - k) * (N + 1) / 12.0)
    span_mu, span_lo, span_hi = span_bounds(N, k)
    mid = (lo + hi) // 2
    odd_p, big_p = prob_odd(lo, hi), prob_big(lo, hi)
    corr = (N - k) / (N - 1) if N > 1 else 1.0
    odd_mu, odd_sigma = k * odd_p, math.sqrt(k * odd_p * (1 - odd_p) * corr)
    big_mu, big_sigma = k * big_p, math.sqrt(k * big_p * (1 - big_p) * corr)
    zs = [-1 + 2 * i / (n - 1) for i in range(n)] if n > 1 else [0.0]
    shape = cfg_strat["shape"]
    cands = []
    for z in zs:
        target = mu + z * sigma
        pool = []
        for _ in range(160):
            main = sample_no_replace(rng, lo, hi, k)
            main.sort()
            total, odd, big = sum(main), 0, 0
            for v in main:
                if v % 2 == 1: odd += 1
                if v > mid: big += 1
            span = main[-1] - main[0]
            penalty = 0.0
            score = 0.0
            if shape:
                if span < span_lo or span > span_hi:
                    penalty += 0.6 + abs(span - span_mu) / max(1, span_hi - span_lo)
                if odd_sigma > 0 and abs(odd - odd_mu) > odd_sigma:
                    penalty += 0.35
                if big_sigma > 0 and abs(big - big_mu) > big_sigma:
                    penalty += 0.35
                score = abs(total - target) / max(1, sigma) + penalty
            else:
                score = 0.0
            pool.append((score, main))
        pool.sort(key=lambda x: x[0])
        cands.append(pool[:16])

    el, eh, ec = CFG[code]["extra"]
    if cfg_strat["extra"] == "distinct":
        # 仍按 Go 的调用次数消耗 rng，但号码来自去重池
        indep = [sorted(sample_no_replace(rng, el, eh, ec)) for _ in range(n)]
        pool = list(range(el, eh + 1))
        for i in range(len(pool) - 1, 0, -1):
            j = rng.intn(i + 1)
            pool[i], pool[j] = pool[j], pool[i]
        extras = [sorted(pool[(idx * ec + j) % len(pool)] for j in range(ec)) for idx in range(n)]
        _ = indep
    else:
        extras = [sorted(sample_no_replace(rng, el, eh, ec)) for _ in range(n)]

    used, picked = set(), []
    for idx in range(n):
        best, best_metric = 0, -1e18
        for ci, (score, m) in enumerate(cands[idx]):
            gain = sum(1 for v in m if v not in used)
            metric = cfg_strat["gain_weight"] * gain - cfg_strat["score_weight"] * score
            if metric > best_metric:
                best_metric, best = metric, ci
        main = cands[idx][best][1]
        used.update(main)
        picked.append([main, extras[idx]])
    return picked

def generate_positional(rng, cfg_strat):
    """严格按 Go generatePositionalPicks 的 rng 调用顺序。"""
    L, N, n = 3, 10, 5
    sigma = math.sqrt(float(L * (N - L) * (N + 1)) / 12.0)
    mean = 13.5
    used = [set(), set(), set()]
    out = []
    for i in range(n):
        if cfg_strat.get("pos_distinct"):
            # 每位取 5 个不同数字，和值尽量接近理论档
            z = -1 + 2 * i / (n - 1)
            target = mean + z * sigma
            best, best_diff = None, 1e18
            for _ in range(80):
                cand = [rng.intn(10) for _ in range(3)]
                diff = abs(sum(cand) - target) + 4 * sum(1 for j, v in enumerate(cand) if v in used[j])
                if diff < best_diff:
                    best_diff, best = diff, cand
                    if diff == 0: break
        else:
            z = 0.0 if not cfg_strat["pos_shape"] else -1 + 2 * i / (n - 1)
            target = mean + z * sigma
            best, best_diff = [0, 0, 0], 1e18
            for t in range(80):
                cand = []
                for j in range(3):
                    v = rng.intn(10)
                    tries = 0
                    while tries < 12 and v in used[j] and t < 60:
                        v = rng.intn(10)
                        tries += 1
                    cand.append(v)
                diff = abs(sum(cand) - target)
                if diff < best_diff:
                    best_diff, best = diff, cand
                    if diff == 0: break
        for j, v in enumerate(best): used[j].add(v)
        out.append([[v] for v in best])
    return out

def generate_picks(rng, code, strategy):
    cs = STRATS[strategy]
    return generate_positional(rng, cs) if CFG[code]["pos"] else generate_selection(rng, code, cs)

def gen_baseline(rng, code):
    cfg = CFG[code]
    n = 5
    if cfg["pos"]:
        return [[[rng.intn(10)] for _ in range(3)] for _ in range(n)]
    k, lo, hi = cfg["main"]
    ec, elo, ehi = cfg["extra"]
    return [[sorted(sample_no_replace(rng, lo, hi, k)), sorted(sample_no_replace(rng, elo, ehi, ec))] for _ in range(n)]

def baseline_hits_won(actual, code, rule, pos, issue):
    rng = RNG(fnv_seed(code, "uniform", issue))
    picks = gen_baseline(rng, code)
    return sum(sum(hit_counts(p, actual, pos)) for p in picks), sum(1 for p in picks if rule(*hit_counts(p, actual, pos)) > 0)

def verify_against_api(conn):
    ok = True
    for code in CFG:
        d = json.load(urllib.request.urlopen(f"{API}?lottery_code={code}&window=effective&rounds=50&start_date=2025-06-01"))["data"]
        draws = load_draws(conn, code)
        start = next(i for i, r in enumerate(draws) if r["date"] >= d["from"])
        rule = prize_rule(code); pos = CFG[code]["pos"]
        won = 0; pick_diff = 0
        api_picks = {p["issue"]: [x["groups"] for x in p["picks"]] for p in d["periods"]}
        for step, row in enumerate(draws[start:start + 50]):
            idx = start + step
            rng = RNG(fnv_seed(code, "theory", draws[idx - 1]["issue"]))
            picks = generate_picks(rng, code, "current")
            if picks != api_picks[row["issue"]]:
                pick_diff += 1
            for pick in picks:
                if rule(*hit_counts(pick, row["groups"], pos)) > 0: won += 1
        match = won == d["summary"]["won_picks"] and pick_diff == 0
        ok &= match
        print(f"  [calibrate] {code}: picks_diff={pick_diff} won={won} api={d['summary']['won_picks']} {'OK' if match else 'DIFF'}")
    return ok

WINDOWS = [
    ("2025-06-01", 50), ("2025-06-01", 100), ("2025-06-01", 200),
    ("2024-06-01", 50), ("2023-06-01", 200),
]

def main():
    conn = sqlite3.connect(DB)
    print("== 校准：逐注复现 Go API current 策略 2025-06 起 50 期 ==")
    if not verify_against_api(conn):
        print("校准失败，终止对照。")
        return
    print("\n== 多窗口策略对照（中奖注数 / 总注数）==")
    for code in CFG:
        strats = [s for s in STRATS if not (CFG[code]["pos"] ^ STRATS[s]["pos_shape"] and not s.startswith("no_shape") )]
        if CFG[code]["pos"]:
            strats = ["current", "no_shape", "no_shape_posdist"]
        print(f"\n--- {code} ---")
        print("窗口".ljust(20) + "".join(s.rjust(19) for s in strats) + "随机基线".rjust(12))
        totals = {s: [0, 0] for s in strats}
        base_tot = [0, 0]
        for start, rounds in WINDOWS:
            draws = load_draws(conn, code)
            st = next((i for i, r in enumerate(draws) if r["date"] >= start), None)
            if st is None or st + rounds > len(draws): continue
            rule = prize_rule(code); pos = CFG[code]["pos"]
            wins = {s: 0 for s in strats}
            bw = 0
            for step in range(rounds):
                idx = st + step
                row = draws[idx]
                _, w0 = baseline_hits_won(row["groups"], code, rule, pos, row["issue"])
                bw += w0
                for s in strats:
                    rng = RNG(fnv_seed(code, "theory", draws[idx - 1]["issue"]))
                    picks = generate_picks(rng, code, s)
                    wins[s] += sum(1 for p in picks if rule(*hit_counts(p, row["groups"], pos)) > 0)
            total = rounds * 5
            line = f"{start}+{rounds}".ljust(20)
            for s in strats:
                line += f"{wins[s]}/{total} ({wins[s]/total*100:.1f}%)".rjust(19)
                totals[s][0] += wins[s]; totals[s][1] += total
            base_tot[0] += bw; base_tot[1] += total
            line += f"{bw}/{total} ({bw/total*100:.1f}%)".rjust(14)
            print(line)
        print("合计".ljust(20) + "".join(f"{totals[s][0]}/{totals[s][1]} ({totals[s][0]/totals[s][1]*100:.2f}%)".rjust(19) for s in strats) + f"{base_tot[0]}/{base_tot[1]} ({base_tot[0]/base_tot[1]*100:.2f}%)".rjust(14))

if __name__ == "__main__":
    main()
