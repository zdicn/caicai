"""多因素 × 多窗口实证体检（纯 stdlib，可复现）。

用法: python scripts/factor_audit.py
目的: 用可证伪的统计检验判断历史开奖中哪些「因素」在哪些窗口下存在超出噪声的信号，
      并给出统计功效（最小可检出相对偏差），作为统计区间与指标设计的依据。
"""
import math
import random
import sqlite3
from collections import Counter

DB = "data/caipiao.db"
RNG = random.Random(20261224)

CFG = {
    "ssq":  dict(N=33, k=6, pos=False, special=(16, 1), valid=None),
    "dlt":  dict(N=35, k=5, pos=False, special=(12, 2), valid="2014-01-01"),
    "qlc":  dict(N=30, k=7, pos=False, special=(30, 1), valid=None),
    "fc3d": dict(N=10, k=3, pos=True,  special=None,    valid=None),
    "pl3":  dict(N=10, k=3, pos=True,  special=None,    valid=None),
}


def chi2_sf(x, df):
    """Wilson-Hilferty 近似，df>=1 足够用于筛查。"""
    if x <= 0:
        return 1.0
    z = ((x / df) ** (1 / 3) - (1 - 2 / (9 * df))) / math.sqrt(2 / (9 * df))
    return 0.5 * math.erfc(z / math.sqrt(2))


def norm_sf(z):
    return 0.5 * math.erfc(z / math.sqrt(2))


def bh(pv):
    m = len(pv)
    order = sorted(range(m), key=lambda i: pv[i])
    adj = [0.0] * m
    prev = 1.0
    for rank, i in enumerate(reversed(order), 1):
        idx = m - rank + 1
        prev = min(prev, pv[i] * m / idx)
        adj[i] = prev
    return adj


def comb(n, k):
    return math.comb(n, k)


def span_theory(N, k):
    tot = comb(N, k)
    mean = var = 0.0
    for s in range(k - 1, N):
        p = (N - s) * comb(s - 1, k - 2) / tot
        mean += s * p
        var += s * s * p
    return mean, var - mean * mean


def factor_of(nums):
    """形态因子。选号型输入号码集合；位选型输入三位数字列表。"""
    s = sorted(nums)
    diffs = set()
    for i in range(len(s)):
        for j in range(i + 1, len(s)):
            diffs.add(s[j] - s[i])
    return {
        "sum": sum(s),
        "span": max(s) - min(s),
        "odd": sum(v % 2 for v in s),
        "big": sum(1 for v in s if v > (sum(s) / len(s))),
        "run": sum(1 for i in range(len(s) - 1) if s[i + 1] - s[i] == 1),
        "ac": len(diffs) - (len(s) - 1),
    }


def mc_factor_null(N, k, n, reps, pos=False):
    keys = ["sum", "span", "odd", "big", "run", "ac"]
    acc = {key: [0.0, 0.0] for key in keys}
    for _ in range(reps):
        draws = [[RNG.randrange(N) for _ in range(k)] for _ in range(n)] if pos else \
                [RNG.sample(range(1, N + 1), k) for _ in range(n)]
        for d in draws:
            f = factor_of(d)
            for key in keys:
                acc[key][0] += f[key]
                acc[key][1] += f[key] ** 2
    out = {}
    for key in keys:
        mean = acc[key][0] / (n * reps)
        var = acc[key][1] / (n * reps) - mean * mean
        out[key] = (mean, max(var, 1e-9))
    return out


def load(code):
    rows = CFG[code]
    data = sqlite3.connect(DB).execute(
        "select issue, draw_date, numbers, special from draws where lottery_code=? order by issue",
        (code,),
    ).fetchall()
    parsed = []
    for iss, dt, nums, sp in data:
        main = [int(x) for x in nums.split(",")]
        special = [int(x) for x in sp.split(",")] if sp else []
        parsed.append((iss, dt, main, special))
    return parsed, rows


def windows(code, data):
    cfg = CFG[code]
    anchor = max(d[1] for d in data)
    year = anchor[:4]
    valid_from = cfg["valid"] or "0000-00-00"
    return [
        ("当年", [d for d in data if d[1].startswith(year)]),
        ("近200", data[-200:]),
        ("近500", data[-500:]),
        ("有效区间", [d for d in data if d[1] >= valid_from]),
        ("全量", data),
    ]


def chi2_uniform(counts, expected):
    return sum((c - expected) ** 2 / expected for c in counts)


def serial_autocorr(seqs, max_lag=5):
    mx = 0.0
    detail = ""
    for name, seq in seqs:
        n = len(seq)
        if n < 30:
            continue
        mu = sum(seq) / n
        den = sum((v - mu) ** 2 for v in seq)
        if den <= 0:
            continue
        for lag in range(1, max_lag + 1):
            r = sum((seq[i] - mu) * (seq[i - lag] - mu) for i in range(lag, n)) / den
            z = r * math.sqrt(n - lag)
            if abs(z) > abs(mx):
                mx, detail = z, f"{name}/lag{lag}"
    m = max(1, len(seqs) * max_lag)
    return mx, detail, min(1.0, m * 2 * norm_sf(abs(mx)))


def pair_max_z(sets, N, k, reps=200):
    n = len(sets)
    pairs = [(i, j) for i in range(1, N + 1) for j in range(i + 1, N + 1)]
    ep = n * k * (k - 1) / (N * (N - 1))
    sd = math.sqrt(max(ep * (1 - k * (k - 1) / (N * (N - 1))), 1e-9))
    obs = Counter()
    for s in sets:
        ss = set(s)
        for p in pairs:
            if p[0] in ss and p[1] in ss:
                obs[p] += 1
    top = max(abs(obs[p] - ep) / sd for p in pairs)
    null = []
    for _ in range(reps):
        c2 = Counter()
        for _ in range(n):
            s = set(RNG.sample(range(1, N + 1), k))
            for p in pairs:
                if p[0] in s and p[1] in s:
                    c2[p] += 1
        null.append(max(abs(c2[p] - ep) / sd for p in pairs))
    return top, sum(1 for v in null if v >= top) / reps


def changepoint_scan(sets, N, k, W=200, reps=150):
    n = len(sets)
    if n < W + 20:
        return 0.0, 0, 1.0
    e = W * k / N
    best = (0.0, 0)
    for st in range(0, n - W + 1, max(1, W // 20)):
        cc = Counter(v for s in sets[st:st + W] for v in s)
        x2 = chi2_uniform([cc[v] for v in range(1, N + 1)], e)
        if x2 > best[0]:
            best = (x2, st)
    null = []
    for _ in range(reps):
        cc = Counter(v for _ in range(W) for v in RNG.sample(range(1, N + 1), k))
        null.append(chi2_uniform([cc[v] for v in range(1, N + 1)], e))
    return best[0], best[1], sum(1 for v in null if v >= best[0]) / reps


def oos_power(data, code, cut_ratio=0.7):
    cfg = CFG[code]
    N, k, pos = cfg["N"], cfg["k"], cfg["pos"]
    cut = int(len(data) * cut_ratio)
    tr, te = data[:cut], data[cut:]
    if len(te) < 20:
        return {}
    out = {}
    if pos:
        for strat in ["hot", "cold", "omit", "rand"]:
            hits = tot = 0
            for _, _, s, _ in te:
                if strat == "rand":
                    picks = [RNG.randrange(N) for _ in range(k)]
                else:
                    picks = []
                    for p in range(k):
                        cnt = Counter(x[p] for _, _, x, _ in tr)
                        score = {v: (cnt[v] if strat == "hot" else -cnt[v] if strat == "cold"
                                     else -(cut + cnt[v])) for v in range(N)}
                        picks.append(max(score, key=score.get))
                hits += sum(1 for p in range(k) if s[p] == picks[p])
                tot += k
            exp = 1 / N
            out[strat] = (hits / tot - exp) / math.sqrt(exp * (1 - exp) / tot)
        return out
    cnt = Counter(v for _, _, s, _ in tr for v in s)
    for strat in ["hot", "cold", "omit", "rand"]:
        if strat == "rand":
            hits = sum(len(set(RNG.sample(range(1, N + 1), k)) & set(s)) for _, _, s, _ in te)
        else:
            score = {v: (cnt[v] if strat == "hot" else -cnt[v] if strat == "cold"
                         else -(cut + cnt[v])) for v in range(1, N + 1)}
            pick = set(sorted(score, key=score.get, reverse=True)[:k])
            hits = sum(len(pick & set(s)) for _, _, s, _ in te)
        exp = k / N
        out[strat] = (hits / (len(te) * k) - exp) / math.sqrt(exp * (1 - exp) / (len(te) * k))
    return out


def audit_selection(code, data, name):
    cfg = CFG[code]
    N, k = cfg["N"], cfg["k"]
    n = len(data)
    sets = [d[2] for d in data]
    cnt = Counter(v for s in sets for v in s)
    e = n * k / N
    x2 = chi2_uniform([cnt[v] for v in range(1, N + 1)], e)
    p_uni = chi2_sf(x2, N - 1)
    zs = sorted(((cnt[v] - e) / math.sqrt(e * (1 - k / N)), v) for v in range(1, N + 1))
    # 形态因子 Z（MC 零分布）
    null = mc_factor_null(N, k, n, 300)
    fz = {}
    for key in ["sum", "span", "odd", "run", "ac"]:
        vals = [factor_of(s)[key] for s in sets]
        mu, var = null[key]
        fz[key] = (sum(vals) / n - mu) / math.sqrt(var / n)
    max_fz = max(fz.items(), key=lambda kv: abs(kv[1]))
    # 滞后自相关
    seqs = [(key, [factor_of(s)[key] for s in sets]) for key in ["sum", "span", "odd"]]
    az, adet, ap = serial_autocorr(seqs)
    # 重号
    ov = [len(set(sets[i]) & set(sets[i - 1])) for i in range(1, n)]
    eov = k * k / N
    varov = eov * (1 - k / N) ** 2 + k * (k - 1) / N * (1 - k / N)
    zov = (sum(ov) / len(ov) - eov) / math.sqrt(varov / len(ov))
    # 对共现 & 变点
    pz, pp = pair_max_z(sets, N, k, reps=150)
    cx, ci, cp = changepoint_scan(sets, N, k)
    # 最小可检出相对偏差（Bonferroni z=3.0）
    sens = 3.0 / math.sqrt(n * k / N / (1 - k / N))
    oos = oos_power(data, code)
    return dict(name=name, n=n, p_uni=p_uni, maxnum=zs[-1][1], znum=zs[-1][0],
                factor=max_fz[0], fz=max_fz[1], az=az, adet=adet, ap=ap,
                zov=zov, pz=pz, pp=pp, cp=cp, ci=ci, sens=sens, oos=oos)


def audit_positional(code, data, name):
    n = len(data)
    sets = [d[2] for d in data]
    allp = []
    for p in range(3):
        cc = Counter(s[p] for s in sets)
        allp.append(chi2_sf(chi2_uniform([cc[v] for v in range(10)], n / 10), 9))
    p_uni = min(bh(allp))
    ip = []
    for a, b in [(0, 1), (0, 2), (1, 2)]:
        tab = Counter((s[a], s[b]) for s in sets)
        ip.append(chi2_sf(chi2_uniform([tab.get((i, j), 0) for i in range(10) for j in range(10)], n / 100), 81))
    p_ind = min(bh(ip))
    null = mc_factor_null(10, 3, n, 300, pos=True)
    fz = {}
    for key in ["sum", "span", "odd", "run", "ac"]:
        vals = [factor_of(s)[key] for s in sets]
        mu, var = null[key]
        fz[key] = (sum(vals) / n - mu) / math.sqrt(var / n)
    max_fz = max(fz.items(), key=lambda kv: abs(kv[1]))
    seqs = [(f"位{p + 1}", [s[p] for s in sets]) for p in range(3)] + \
           [("和值", [sum(s) for s in sets])]
    az, adet, ap = serial_autocorr(seqs)
    # 相邻期跨位转移独立性（本期百位 × 下期个位）
    tab = Counter((sets[i][0], sets[i - 1][2]) for i in range(1, n))
    p_trans = chi2_sf(chi2_uniform([tab.get((i, j), 0) for i in range(10) for j in range(10)], (n - 1) / 100), 81)
    # 变点（百位）
    W = 200
    if n >= W + 20:
        best = (0.0, 0)
        for st in range(0, n - W + 1, 10):
            cc = Counter(s[0] for s in sets[st:st + W])
            x2 = chi2_uniform([cc[v] for v in range(10)], W / 10)
            if x2 > best[0]:
                best = (x2, st)
        nullx = []
        for _ in range(150):
            cc = Counter(RNG.randrange(10) for _ in range(W))
            nullx.append(chi2_uniform([cc[v] for v in range(10)], W / 10))
        cp = sum(1 for v in nullx if v >= best[0]) / len(nullx)
    else:
        cp = 1.0
    sens = 3.0 / math.sqrt(n * 0.3 / 0.9)
    return dict(name=name, n=n, p_uni=p_uni, znum=0, maxnum=0,
                factor=max_fz[0], fz=max_fz[1], az=az, adet=adet, ap=ap,
                zov=0, pz=0, pp=1, cp=cp, ci=0, sens=sens,
                oos=oos_power(data, code), p_ind=p_ind, p_trans=p_trans)


if __name__ == "__main__":
    print(f"{'彩种/窗口':<16}{'n':>5} {'均匀p':>7} {'形态maxZ':>9} {'自相关p':>8} {'对共现p':>8} {'变点p':>7} {'样本外max|z|':>12} {'检出阈':>7}")
    print("-" * 88)
    for code in CFG:
        data, _ = load(code)
        for name, sub in windows(code, data):
            r = audit_positional(code, sub, name) if CFG[code]["pos"] else audit_selection(code, sub, name)
            oos = max(abs(v) for v in r["oos"].values()) if r["oos"] else 0
            flag = "*" if (r["p_uni"] < 0.01 or r["cp"] < 0.01 or r["pp"] < 0.01) else " "
            print(f"{code + '/' + name:<16}{r['n']:>5} {r['p_uni']:>7.3f} {r['fz']:>+9.2f} "
                  f"{r['ap']:>8.3f} {r['pp']:>8.3f} {r['cp']:>7.3f} {oos:>12.2f} {r['sens'] * 100:>6.0f}% {flag}")
            if r["oos"]:
                print(f"{'':<16}" + "  样本外 z: " + " ".join(f"{s}={v:+.2f}" for s, v in r["oos"].items()))
        print()
