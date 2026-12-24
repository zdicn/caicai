<template>
  <div class="page-enter">
    <PageHeader :title="`留样核验 · ${strategyLabel}`" :subtitle="`每期留 ${pc} 注组号，下次开奖核验；参数可在首页「策略参数设置」调整`">
      <template #actions>
        <el-select v-model="rounds" size="small" style="width: 120px" @change="load">
          <el-option label="连续 10 次" :value="10" />
          <el-option label="连续 30 次" :value="30" />
          <el-option label="连续 50 次" :value="50" />
          <el-option label="连续 60 次" :value="60" />
          <el-option label="连续 100 次" :value="100" />
          <el-option label="连续 200 次" :value="200" />
          <el-option label="连续 500 次" :value="500" />
        </el-select>
        <el-date-picker
          v-model="fromDate"
          type="date"
          size="small"
          value-format="YYYY-MM-DD"
          placeholder="起始日期（默认末尾）"
          clearable
          style="width: 168px"
          @change="load"
        />
        <el-button size="small" @click="load">重新核验</el-button>
      </template>
    </PageHeader>

    <el-card style="margin-bottom: 16px">
      <div class="verify-kpis" v-loading="loading">
        <div class="verify-kpi">
          <div class="verify-kpi__label">中奖注数 / 留样总数</div>
          <div class="verify-kpi__value">{{ s.won_picks }}<small> / {{ s.total_picks }}</small></div>
          <div class="verify-kpi__sub">中奖率（注级正确率）{{ (s.hit_rate * 100).toFixed(1) }}%</div>
        </div>
        <div class="verify-kpi">
          <div class="verify-kpi__label">至少一注中奖的期数</div>
          <div class="verify-kpi__value">{{ s.won_rounds }}<small> / {{ result?.rounds ?? rounds }}</small></div>
          <div class="verify-kpi__sub">期级中奖率 {{ (s.round_win_rate * 100).toFixed(1) }}%</div>
        </div>
        <div class="verify-kpi">
          <div class="verify-kpi__label">头奖期数</div>
          <div class="verify-kpi__value">{{ s.jackpot_rounds }}</div>
          <div class="verify-kpi__sub">单注最高命中 {{ s.best_hit }} 个号</div>
        </div>
        <div class="verify-kpi">
          <div class="verify-kpi__label">平均每注命中</div>
          <div class="verify-kpi__value">{{ s.avg_hit.toFixed(2) }}<small> 个</small></div>
          <div class="verify-kpi__sub">理论期望 {{ s.expected_per_pick.toFixed(2) }} 个</div>
        </div>
        <div class="verify-kpi">
          <div class="verify-kpi__label">同口径随机基线</div>
          <div class="verify-kpi__value">{{ s.random_avg_hit.toFixed(2) }}<small> 个</small></div>
          <div class="verify-kpi__sub">差 {{ s.hit_diff >= 0 ? '+' : '' }}{{ s.hit_diff.toFixed(2) }} · z={{ s.hit_z.toFixed(2) }}</div>
        </div>
        <div class="verify-kpi">
          <div class="verify-kpi__label">投入 / 实测奖金</div>
          <div class="verify-kpi__value">¥{{ s.total_cost }}<small> / ¥{{ s.total_payout.toFixed(0) }}</small></div>
          <div class="verify-kpi__sub">其中浮动奖参考 ¥{{ s.floating_payout.toFixed(0) }}</div>
        </div>
        <div class="verify-kpi">
          <div class="verify-kpi__label">实测回报率（ROI）</div>
          <div class="verify-kpi__value">{{ (s.actual_roi * 100).toFixed(1) }}<small>%</small></div>
          <div class="verify-kpi__sub">理论 固定 {{ (s.fixed_roi * 100).toFixed(1) }}% / 含浮动 {{ (s.reference_roi * 100).toFixed(1) }}%</div>
        </div>
      </div>
    </el-card>

    <el-card v-if="result" style="margin-bottom: 16px" v-loading="loading">
      <template #header>
        <div class="card-header-inline">
          <span>稳健统计推断 · 是否真的优于随机</span>
          <el-tag :type="inf.significant ? 'warning' : 'success'" size="small" effect="plain">
            {{ inf.significant ? '检出显著差异' : '未检出显著差异' }}
          </el-tag>
        </div>
      </template>
      <div class="inference-grid">
        <div class="inference-cell">
          <div class="inference-cell__label">期级中奖率 95% Wilson 区间</div>
          <div class="inference-cell__value">{{ fmtPctCI(inf.wilson_round_win_ci) }}</div>
          <div class="inference-cell__sub">随机基线 {{ fmtPctCI(inf.random_round_win_ci) }}</div>
        </div>
        <div class="inference-cell">
          <div class="inference-cell__label">期级配对 McNemar 精确检验</div>
          <div class="inference-cell__value">p = {{ inf.mcnemar_p.toFixed(4) }}</div>
          <div class="inference-cell__sub">推荐独中 {{ inf.mcnemar_b }} 期 / 随机独中 {{ inf.mcnemar_c }} 期</div>
        </div>
        <div class="inference-cell">
          <div class="inference-cell__label">命中差区块 Bootstrap 95% 区间</div>
          <div class="inference-cell__value">{{ fmtDiffCI(inf.bootstrap_ci) }}</div>
          <div class="inference-cell__sub">区块长度 {{ inf.block_size }} · 期差 z={{ s.hit_z.toFixed(2) }}</div>
        </div>
      </div>
      <div class="theory-divider">结构感知精确理论基线 · 相对完整零假设的检验</div>
      <div class="inference-grid">
        <div class="inference-cell">
          <div class="inference-cell__label">精确理论期级中奖率</div>
          <div class="inference-cell__value">{{ (s.exact_round_win_prob * 100).toFixed(1) }}%</div>
          <div class="inference-cell__sub">独立注对照 {{ (s.independent_round_win_prob * 100).toFixed(1) }}% · 结构增益 {{ s.structure_gain >= 0 ? '+' : '' }}{{ (s.structure_gain * 100).toFixed(1) }}pp</div>
        </div>
        <div class="inference-cell">
          <div class="inference-cell__label">精确理论期望中奖期数</div>
          <div class="inference-cell__value">{{ s.exact_expected_wins.toFixed(1) }}<small> 期</small></div>
          <div class="inference-cell__sub">实测 {{ s.won_rounds }} 期 · 偏离 z={{ s.exact_theory_z.toFixed(2) }}</div>
        </div>
        <div class="inference-cell">
          <div class="inference-cell__label">泊松二项精确双侧检验</div>
          <div class="inference-cell__value">p = {{ inf.exact_theory_p.toFixed(4) }}</div>
          <div class="inference-cell__sub">随机基线精确理论 {{ (s.exact_random_round_win_prob * 100).toFixed(1) }}%</div>
        </div>
      </div>
      <div v-if="inf.exact_theory_verdict" class="verify-rule verify-rule--note">{{ inf.exact_theory_verdict }}</div>
      <div class="verify-rule verify-rule--note">{{ inf.verdict }}</div>
      <div v-if="versionText" class="verify-rule verify-rule--note">
        本区间跨奖级版本，逐期按开奖日期结算：{{ versionText }}
      </div>
    </el-card>

    <el-card style="margin-bottom: 16px" v-loading="loading">
      <template #header>
        <div class="card-header-inline">
          <span>单式 vs 小复式 vs 大复式 · 同期留样对照</span>
          <el-text type="info" size="small">复式提高期级中奖率，成本与期望奖金线性增加，回报率恒定</el-text>
        </div>
      </template>
      <el-table :data="compoundRows" size="small">
        <el-table-column prop="name" label="方案" width="150" />
        <el-table-column prop="combos" label="每期注数" width="90" align="right" />
        <el-table-column prop="cost" label="每期成本" width="95" align="right" />
        <el-table-column prop="totalCost" label="累计投入" width="100" align="right" />
        <el-table-column label="实测奖金" width="110" align="right">
          <template #default="{ row }">¥{{ row.totalPayout.toFixed(0) }}</template>
        </el-table-column>
        <el-table-column label="实测回报率" width="110" align="right">
          <template #default="{ row }">{{ (row.actualROI * 100).toFixed(1) }}%</template>
        </el-table-column>
        <el-table-column label="理论回报率（固定 / 参考）" width="170" align="right">
          <template #default="{ row }">{{ (row.fixedROI * 100).toFixed(1) }}% / {{ (row.refROI * 100).toFixed(1) }}%</template>
        </el-table-column>
        <el-table-column label="实测期级中奖率" width="140" align="right">
          <template #default="{ row }">{{ (row.actualRate * 100).toFixed(1) }}%（{{ row.wonRounds }}/{{ result?.rounds ?? rounds }} 期）</template>
        </el-table-column>
        <el-table-column label="理论期级中奖率" width="120" align="right">
          <template #default="{ row }">{{ row.theoryRate === null ? '—' : (row.theoryRate * 100).toFixed(2) }}%</template>
        </el-table-column>
        <el-table-column prop="winTickets" label="中奖注数" width="95" align="right" />
        <el-table-column prop="jackpotRounds" label="头奖期数" width="90" align="right" />
        <el-table-column label="实测 / 理论" min-width="130">
          <template #default="{ row }">
            <span v-if="row.theoryRate === null">—</span>
            <span v-else class="diff-num">
              {{ row.actualRate >= row.theoryRate ? '+' : '' }}{{ ((row.actualRate - row.theoryRate) * 100).toFixed(1) }} pp（样本波动）
            </span>
          </template>
        </el-table-column>
      </el-table>
      <div class="verify-rule verify-rule--note">
        同一批 {{ result?.rounds ?? rounds }} 期真实开奖、同一套「仅用历史期号确定性抽样」的号池口径；小/大复式按精确组合枚举逐注核验。奖金逐期按开奖日期适用的官方奖级版本结算（大乐透 2019 规则 9 级 / 2026 规则 7 级），固定奖为精确值，浮动奖按参考单注奖金估算（见「核验口径」），回报率＝实测奖金 ÷ 累计投入。实测与理论的偏差仅反映样本波动，不能据此推断下期走势。
      </div>

      <!-- 复式精确解码器 -->
      <div v-if="!isPositional" class="compound-decode">
        <div class="compound-decode__toolbar">
          <span class="compound-decode__title">复式精确解码 · 给定选号数看精确奖级分布</span>
          <el-input-number v-for="(b, i) in (lotteryStore.current?.balls || [])" :key="i" v-model="decodePools[i]"
            :min="b.count" :max="b.max - b.min + 1" size="small" controls-position="right" style="width: 100px" />
          <el-button size="small" type="primary" @click="loadCompoundDecode">解码</el-button>
        </div>
        <template v-if="compoundDecode">
          <div class="inference-grid" style="margin-top: 10px">
            <div class="inference-cell">
              <div class="inference-cell__label">复式注数 / 成本</div>
              <div class="inference-cell__value">{{ compoundDecode.combos }} 注 / ¥{{ compoundDecode.cost }}</div>
            </div>
            <div class="inference-cell">
              <div class="inference-cell__label">本期任意奖概率</div>
              <div class="inference-cell__value">{{ (compoundDecode.any_prize_prob * 100).toFixed(2) }}%</div>
            </div>
            <div class="inference-cell">
              <div class="inference-cell__label">头奖概率（1 / 倒数）</div>
              <div class="inference-cell__value">1 / {{ compoundDecode.jackpot_odds.toLocaleString() }}</div>
            </div>
            <div class="inference-cell">
              <div class="inference-cell__label">期望奖金</div>
              <div class="inference-cell__value">¥{{ compoundDecode.expected_pay.toFixed(1) }}</div>
            </div>
            <div class="inference-cell">
              <div class="inference-cell__label">参考回报率</div>
              <div class="inference-cell__value" :class="{ neg: compoundDecode.roi < 1 }">{{ (compoundDecode.roi * 100).toFixed(1) }}%</div>
            </div>
            <div class="inference-cell">
              <div class="inference-cell__label">固定奖回报率</div>
              <div class="inference-cell__value">{{ (compoundDecode.fixed_roi * 100).toFixed(1) }}%</div>
            </div>
          </div>
          <el-table :data="compoundDecode.rank_probs" size="small" style="margin-top: 10px">
            <el-table-column prop="name" label="奖级" min-width="110" />
            <el-table-column label="至少中 1 注概率" width="140" align="right">
              <template #default="{ row }">{{ (row.prob * 100).toFixed(4) }}%</template>
            </el-table-column>
            <el-table-column label="单注奖金（元）" width="130" align="right">
              <template #default="{ row }">¥{{ row.payout.toLocaleString() }}{{ row.floating ? '（参考）' : '' }}</template>
            </el-table-column>
            <el-table-column label="期望贡献（元）" width="120" align="right">
              <template #default="{ row }">¥{{ row.contribution.toFixed(2) }}</template>
            </el-table-column>
          </el-table>
          <el-table v-if="compoundDecode.split_plans.length" :data="compoundDecode.split_plans" size="small" style="margin-top: 8px">
            <el-table-column prop="name" label="方案" min-width="220" />
            <el-table-column label="注数" width="80" align="right"><template #default="{ row }">{{ row.tickets }}</template></el-table-column>
            <el-table-column label="期级中奖率" width="110" align="right"><template #default="{ row }">{{ (row.any_prize_prob * 100).toFixed(2) }}%</template></el-table-column>
            <el-table-column label="期望奖金" width="100" align="right"><template #default="{ row }">¥{{ row.expected_pay.toFixed(1) }}</template></el-table-column>
            <el-table-column label="参考回报率" width="110" align="right"><template #default="{ row }">{{ (row.roi * 100).toFixed(1) }}%</template></el-table-column>
          </el-table>
          <div class="verify-rule verify-rule--note">{{ compoundDecode.note }} 回本门槛：{{ compoundDecode.breakeven_text }}</div>
        </template>

        <!-- 拆单结构优化 -->
        <div class="compound-decode" v-loading="splitLoading">
          <div class="compound-decode__toolbar">
            <span class="compound-decode__title">拆单结构优化 · 同预算怎样拆出最高期级中奖率</span>
            <span class="tool-label">预算注数</span>
            <el-input-number v-model="splitBudget" :min="1" :max="500" size="small" controls-position="right" style="width: 100px" />
            <el-button size="small" type="primary" @click="loadSplit">拆单优化</el-button>
          </div>
          <template v-if="splitLab">
            <el-alert :title="splitLab.conclusion" type="info" :closable="false" show-icon style="margin-top: 8px" />
            <el-table :data="splitLab.schemes" size="small" style="margin-top: 10px" :row-class-name="splitRowClass">
              <el-table-column prop="name" label="方案" min-width="180" />
              <el-table-column label="注数" width="70" align="right"><template #default="{ row }">{{ row.tickets }}</template></el-table-column>
              <el-table-column label="主球组合数" width="100" align="right"><template #default="{ row }">{{ row.distinct_main }}</template></el-table-column>
              <el-table-column label="副球组合数" width="100" align="right"><template #default="{ row }">{{ row.distinct_extra }}</template></el-table-column>
              <el-table-column label="期级任意奖概率" width="130" align="right">
                <template #default="{ row }"><b class="mono">{{ (row.any_prize_prob * 100).toFixed(2) }}%</b></template>
              </el-table-column>
              <el-table-column prop="note" label="说明" min-width="220" />
            </el-table>
            <div class="verify-rule verify-rule--note">{{ splitLab.note }}</div>
          </template>
        </div>
      </div>
    </el-card>

    <el-card style="margin-bottom: 16px">
      <ChartGuide
        :lead="`每一轮都在「当期开奖前」按「${strategyLabel}」策略留 ${pc} 注单式，再用当期真实开奖核对，连续做 ${result?.rounds ?? rounds} 次。它检验这套组号是否真的优于随机，不是对下期的预测。`"
        :items="[
          { term: '留样（开奖前）', desc: `第 i 轮只使用第 i 期之前的开奖记录生成 ${pc} 注，绝不使用当期开奖号；种子由上一期期号确定，结果可复现。` },
          { term: '正确率定义', desc: `注级＝中奖注数 ÷ ${result?.summary.total_picks ?? rounds * pc} 注；期级＝至少 1 注中奖的期数 ÷ ${result?.rounds ?? rounds} 次。「中奖」按下方官方常规奖级表判定。` },
          { term: '为什么看期级', desc: `单注等概率，注级中奖率由期望线性性决定，任何选号法都无法改变；多注覆盖（${pc} 注分散、小/大复式）能提高「至少一注中奖」的期级概率，代价是投入线性增加、每元期望奖金与回报率不变。` },
          { term: '成本与回报率', desc: `成本＝注数 × ${TICKET_PRICE} 元；回报率（ROI）＝奖金 ÷ 成本。固定奖回报率由官方固定奖金与精确概率算出；含浮动参考回报率额外按标注的参考单注奖金估算一/二等奖，实际浮动奖由当期奖池与中奖注数决定。小/大复式与 ${pc} 注分散单式的理论回报率相同，差别只在胜负波动。` },
          { term: '随机基线与稳健推断', desc: `同样 ${result?.rounds ?? rounds} 轮 × ${pc} 注，仅号码改为均匀随机抽取，用同批开奖核验。除配对 z 值外，另给不依赖正态近似的 Wilson 95% 区间、期级配对 McNemar 精确检验、命中差移动区块 Bootstrap 95% 区间：前者判断「至少一注中奖」是否真的更高，后者判断「命中数」是否真的更多，两者分离可识别收益究竟来自分散覆盖还是号码命中率。` },
          { term: '结构感知精确理论基线', desc: '对每一期已生成的号码，枚举副球位全部等概率开奖结果，并用主球位 membership 单元分解 DP 精确算出「至少一注中奖」的概率，零蒙特卡洛误差。它把副球位去重、分散覆盖等注间负相关精确计入；再以逐期不同概率的泊松二项精确双侧检验，判断实测是否偏离完整理论零假设，避免用单次随机抽样当基线带来的噪声。' },
        ]"
        :note="result?.prize_rule || '每期独立随机，留样检验不产生预测能力；|z|≤2 表示与纯随机无显著差别。'"
      />
      <div ref="chartRef" style="height: 320px"></div>
    </el-card>

    <el-row :gutter="16" style="margin-bottom: 16px">
      <el-col :span="12">
        <el-card>
          <template #header><span>奖级分布（{{ s.total_picks }} 注）</span></template>
          <el-table :data="prizeRows" size="small" v-loading="loading">
            <el-table-column prop="name" label="奖级" />
            <el-table-column prop="count" label="注数" width="90" align="right" />
            <el-table-column label="占比" width="100" align="right">
              <template #default="{ row }">{{ (row.count / Math.max(1, s.total_picks) * 100).toFixed(1) }}%</template>
            </el-table-column>
          </el-table>
        </el-card>
      </el-col>
      <el-col :span="12">
        <el-card>
          <template #header><span>核验口径</span></template>
          <div class="verify-rule">{{ result?.prize_rule || '加载中…' }}</div>
            <div class="verify-rule verify-rule--note">
            统计区间：{{ windowStore.current.label }} · 核验 {{ result?.from }} ~ {{ result?.to }}（连续 {{ result?.rounds ?? rounds }} 期）。<br />
            策略：{{ strategyLabel }} · {{ pc }} 注<template v-if="strategyStore.config.distinct_extra"> · 副球位去重（蓝球/后区/特别号不重复）</template> · 和值 ±{{ strategyStore.config.sum_sigma }}σ / 跨度 {{ (strategyStore.config.span_quantile_lo * 100).toFixed(0) }}%~{{ (strategyStore.config.span_quantile_hi * 100).toFixed(0) }}% 分位。中奖率只描述上述 {{ result?.rounds ?? rounds }} 次的留样表现；样本量小、随机波动大，单次结果不能证明策略有效。<br />
            <template v-if="odds?.payout">奖金口径：{{ odds.payout.floating_assumptions }} 单注期望奖金 ¥{{ odds.payout.expected_payout_per_ticket.toFixed(2) }}，官方奖金计提 {{ (odds.payout.official_return_rate * 100).toFixed(0) }}%。</template>
          </div>
        </el-card>
      </el-col>
    </el-row>

    <el-card v-if="!isPositional" style="margin-bottom: 16px" v-loading="coverLoading">
      <template #header>
        <div class="card-header-inline">
          <span>旋转矩阵 · 缩水覆盖对照实验</span>
          <el-text type="info" size="small">同预算三方案共用副球位，分解「覆盖结构效应」与「候选池效应」</el-text>
        </div>
      </template>
      <div class="cover-controls">
        <span class="cover-controls__label">候选码数</span>
        <el-input-number v-model="coverPool" :min="6" :max="14" size="small" controls-position="right" style="width: 84px" />
        <span class="cover-controls__label">每期预算</span>
        <el-input-number v-model="coverBudget" :min="1" :max="200" :step="7" size="small" controls-position="right" style="width: 92px" />
        <span class="cover-controls__label">保底命中</span>
        <el-input-number v-model="coverKeep" :min="1" :max="6" size="small" controls-position="right" style="width: 84px" />
        <el-select v-model="coverPoolMode" size="small" style="width: 128px">
          <el-option label="三区间均衡池" value="balanced" />
          <el-option label="历史热号池" value="hot" />
          <el-option label="均匀随机池" value="random" />
        </el-select>
        <el-select v-model="coverRounds" size="small" style="width: 112px" @change="loadCover">
          <el-option label="连续 50 期" :value="50" />
          <el-option label="连续 100 期" :value="100" />
          <el-option label="连续 200 期" :value="200" />
        </el-select>
        <el-button size="small" type="primary" @click="loadCover">运行实验</el-button>
      </div>
      <template v-if="cover">
        <div class="cover-guarantee">
          <span>中 {{ cover.guarantee.draw_count }} 保 {{ cover.guarantee.keep_main }}（候选 {{ cover.guarantee.pool_size }} 码）</span>
          <span>全覆盖理论下界 <b>{{ cover.guarantee.min_tickets_lower }}</b> 注 · 贪心实际 <b>{{ cover.guarantee.greedy_tickets }}</b> 注 · 目标覆盖 <b>{{ (cover.guarantee.coverage * 100).toFixed(1) }}%</b></span>
          <span>前提概率 {{ (cover.guarantee.premise_theory_prob * 100).toFixed(4) }}% · 实测 {{ cover.guarantee.premise_observed }}/{{ cover.rounds }} 期（期望 {{ cover.guarantee.premise_expected }} 期）</span>
          <el-tag :type="cover.guarantee.guaranteed ? 'success' : 'info'" size="small" effect="plain">
            {{ cover.guarantee.guaranteed ? '保底已全覆盖' : '保底未全覆盖' }}
          </el-tag>
        </div>
        <el-table :data="cover.schemes" size="small">
          <el-table-column prop="name" label="方案" min-width="150" />
          <el-table-column label="期级中奖率" width="110" align="right">
            <template #default="{ row }">{{ (row.round_win_rate * 100).toFixed(1) }}%</template>
          </el-table-column>
          <el-table-column label="精确理论 / 检验 p" width="145" align="right">
            <template #default="{ row }">
              {{ (row.exact_round_win_prob * 100).toFixed(1) }}%
              <div class="sub-text">p={{ row.exact_theory_p.toFixed(4) }}</div>
            </template>
          </el-table-column>
          <el-table-column label="Wilson 95%" width="140" align="right">
            <template #default="{ row }">{{ fmtPctCI(row.wilson_95) }}</template>
          </el-table-column>
          <el-table-column label="注级中奖率" width="110" align="right">
            <template #default="{ row }">{{ (row.hit_rate * 100).toFixed(2) }}%</template>
          </el-table-column>
          <el-table-column label="实测 ROI" width="100" align="right">
            <template #default="{ row }">{{ (row.actual_roi * 100).toFixed(1) }}%</template>
          </el-table-column>
          <el-table-column label=" McNemar p（vs 全池随机）" width="170" align="right">
            <template #default="{ row }">{{ row.vs_random_mcnemar_p.toFixed(4) }}</template>
          </el-table-column>
          <el-table-column label="Bootstrap 95%" width="150" align="right">
            <template #default="{ row }">{{ fmtDiffCI(row.vs_random_bootstrap_ci) }}</template>
          </el-table-column>
        </el-table>
        <div class="verify-rule verify-rule--note">{{ cover.conclusion }}</div>

        <div v-if="coverExact" class="cover-exact">
          <div class="cover-exact__title">
            精确奖级分布与 ROI（候选池全前提，{{ coverExact.tickets }} 注，C({{ coverExact.pool_size }},{{ coverExact.k }})={{ coverExact.draw_subsets }} 种子集）
          </div>
          <div class="cover-exact__grid">
            <div class="inference-cell">
              <div class="inference-cell__label">前提成立期级中奖率</div>
              <div class="inference-cell__value">{{ (coverExact.exact_round_win_prob * 100).toFixed(2) }}%</div>
            </div>
            <div class="inference-cell">
              <div class="inference-cell__label">条件期望奖金</div>
              <div class="inference-cell__value">¥{{ coverExact.expected_win_payout.toFixed(1) }}</div>
            </div>
            <div class="inference-cell">
              <div class="inference-cell__label">条件 ROI（参考）</div>
              <div class="inference-cell__value" :class="{ neg: coverExact.exact_roi < 1 }">{{ (coverExact.exact_roi * 100).toFixed(1) }}%</div>
            </div>
            <div class="inference-cell">
              <div class="inference-cell__label">固定奖 ROI</div>
              <div class="inference-cell__value">{{ (coverExact.exact_fixed_roi * 100).toFixed(1) }}%</div>
            </div>
            <div class="inference-cell">
              <div class="inference-cell__label">保底覆盖 / 下界</div>
              <div class="inference-cell__value">{{ (coverExact.coverage * 100).toFixed(1) }}% / {{ coverExact.min_tickets_lower }} 注</div>
            </div>
            <div class="inference-cell">
              <div class="inference-cell__label">前提概率 C(m,k)/C(N,k)</div>
              <div class="inference-cell__value">{{ (coverExact.premise_prob * 100).toFixed(4) }}%</div>
            </div>
          </div>
          <el-table :data="coverExact.exact_rank_probs" size="small" style="margin-top: 10px">
            <el-table-column prop="name" label="奖级" min-width="110" />
            <el-table-column label="至少中 1 注概率" width="140" align="right">
              <template #default="{ row }">{{ (row.prob_given_premise * 100).toFixed(4) }}%</template>
            </el-table-column>
            <el-table-column label="单注奖金（元）" width="120" align="right">
              <template #default="{ row }">¥{{ row.payout.toLocaleString() }}{{ row.floating ? '（参考）' : '' }}</template>
            </el-table-column>
          </el-table>
          <div class="verify-rule verify-rule--note">{{ coverExact.note }}</div>
        </div>
      </template>
    </el-card>

    <el-card style="margin-bottom: 16px" v-loading="paramLoading">
      <template #header>
        <div class="card-header-inline">
          <span>策略参数敏感性 · 精确理论扫参</span>
          <el-text type="info" size="small">最近 {{ paramLab?.cutoffs?.length || 8 }} 期真实截止点 · 精确组合理论，无历史拟合/无种子运气</el-text>
          <div style="margin-left:auto; display:flex; align-items:center; gap:6px">
            <span style="font-size:var(--fs-xs); color:var(--color-muted)">样本期</span>
            <el-input-number v-model="paramSamples" :min="1" :max="30" size="small" controls-position="right" style="width:90px" />
            <el-button size="small" type="primary" plain @click="loadParamLab">重跑</el-button>
          </div>
        </div>
      </template>
      <template v-if="paramLab">
        <div class="inference-grid">
          <div class="inference-cell">
            <div class="inference-cell__label">当前配置 · 期级中奖率</div>
            <div class="inference-cell__value">{{ (paramLab.baseline.exact_round_win_prob * 100).toFixed(1) }}%</div>
            <div class="inference-cell__sub">独立注对照 {{ (paramLab.baseline.independent_prob * 100).toFixed(1) }}% · 结构增益 {{ paramLab.baseline.structure_gain >= 0 ? '+' : '' }}{{ (paramLab.baseline.structure_gain * 100).toFixed(1) }}pp · ¥{{ paramLab.baseline.cost }}/期</div>
          </div>
          <div class="inference-cell">
            <div class="inference-cell__label">纯随机基线 · 期级中奖率</div>
            <div class="inference-cell__value">{{ (paramLab.pure_random.exact_round_win_prob * 100).toFixed(1) }}%</div>
            <div class="inference-cell__sub">差 {{ paramLab.pure_random.delta_pp >= 0 ? '+' : '' }}{{ paramLab.pure_random.delta_pp.toFixed(2) }}pp · ¥{{ paramLab.pure_random.cost }}/期</div>
          </div>
          <div class="inference-cell">
            <div class="inference-cell__label">理论回报率（所有参数恒定）</div>
            <div class="inference-cell__value">{{ (paramLab.expected_roi * 100).toFixed(1) }}%</div>
            <div class="inference-cell__sub">固定奖 {{ (paramLab.fixed_roi * 100).toFixed(1) }}% · 期望奖金不随策略变化</div>
          </div>
        </div>
        <div class="param-sensitive">{{ paramLab.conclusion }}</div>
        <div class="param-sensitive" style="margin-bottom:8px">
          <b>结构杠杆</b>：<span v-if="(paramLab.most_sensitive || []).length">{{ (paramLab.most_sensitive || []).join('、') }}</span>
          <span v-else>无（所有参数极差 &lt;0.1pp，只改变随机路径，不改变期级中奖率）</span>
        </div>
        <el-table :data="paramLab.rows" size="small" max-height="360" style="width: 100%; margin-top: 8px">
          <el-table-column prop="label" label="参数" width="140" />
          <el-table-column prop="value" label="取值" width="96" />
          <el-table-column label="精确期级概率" width="120" align="right">
            <template #default="{ row }">{{ (row.exact_round_win_prob * 100).toFixed(2) }}%</template>
          </el-table-column>
          <el-table-column label="相对当前配置" width="120" align="right">
            <template #default="{ row }">
              <span :class="row.delta_pp > 0 ? 'delta-up' : row.delta_pp < 0 ? 'delta-down' : 'sub-text'">
                {{ row.delta_pp > 0 ? '+' : '' }}{{ row.delta_pp.toFixed(2) }}pp
              </span>
            </template>
          </el-table-column>
          <el-table-column label="结构增益" width="110" align="right">
            <template #default="{ row }">{{ (row.structure_gain * 100).toFixed(2) }}pp</template>
          </el-table-column>
          <el-table-column label="该参数极差" width="110" align="right">
            <template #default="{ row }">{{ (paramLab?.param_span_pp?.[row.param] ?? 0).toFixed(2) }}pp</template>
          </el-table-column>
          <el-table-column label="成本 / 每元覆盖" width="150" align="right">
            <template #default="{ row }">¥{{ row.cost }} / {{ (row.coverage_per_yuan * 100).toFixed(3) }}%</template>
          </el-table-column>
          <el-table-column label="期望中奖注" width="110" align="right">
            <template #default="{ row }">{{ row.expected_tickets.toFixed(3) }}</template>
          </el-table-column>
        </el-table>
        <div class="verify-rule verify-rule--note">{{ paramLab.note }}</div>
      </template>
    </el-card>

    <el-card>
      <template #header>
        <span>逐期核验明细 · 点击行展开 {{ pc }} 注号码</span>
      </template>
      <el-table :data="result?.periods || []" size="small" v-loading="loading" row-key="index" style="width: 100%">
        <el-table-column type="expand">
          <template #default="{ row }">
            <div class="verify-picks">
              <div class="verify-pick" v-for="(p, i) in row.picks" :key="i">
                <span class="verify-pick__idx">#{{ i + 1 }}</span>
                <span class="verify-pick__nums">
                  <span v-for="(g, gi) in p.groups" :key="gi" class="verify-pick__group">
                    <span class="ball-num" :class="gi === 0 ? 'ball-num--red' : 'ball-num--blue'">{{ pad(g[0] ?? 0) }}</span>
                    <template v-for="(n, ni) in g.slice(1)" :key="ni">
                      <span class="ball-num" :class="gi === 0 ? 'ball-num--red' : 'ball-num--blue'">{{ pad(n) }}</span>
                    </template>
                  </span>
                </span>
                <span class="verify-pick__hit">主 {{ p.main_hit }}<template v-if="p.extra_hit"> + 副 {{ p.extra_hit }}</template> = {{ p.hit }}</span>
                <el-tag :type="p.rank > 0 ? 'success' : 'info'" size="small">{{ p.prize }}<template v-if="p.rank > 0"> · ¥{{ p.payout.toFixed(0) }}{{ p.floating ? '（参考）' : '' }}</template></el-tag>
              </div>
            </div>
          </template>
        </el-table-column>
        <el-table-column prop="index" label="#" width="52" align="center" />
        <el-table-column prop="issue" label="期号" width="96" />
        <el-table-column prop="date" label="日期" width="110" />
        <el-table-column label="当期开奖" min-width="220">
          <template #default="{ row }">
            <span v-for="(g, gi) in row.actual" :key="gi" class="verify-pick__group">
              <span class="ball-num" :class="gi === 0 ? 'ball-num--red' : 'ball-num--blue'">{{ pad(g[0] ?? 0) }}</span>
              <template v-for="(n, ni) in g.slice(1)" :key="ni">
                <span class="ball-num" :class="gi === 0 ? 'ball-num--red' : 'ball-num--blue'">{{ pad(n) }}</span>
              </template>
            </span>
          </template>
        </el-table-column>
        <el-table-column prop="train_draws" label="留样时用历史" width="110" align="right" />
        <el-table-column :label="`${pc} 注最好结果`" width="130" align="center">
          <template #default="{ row }">
            <el-tag :type="row.won ? 'success' : 'info'" size="small">{{ row.best_prize || '未中奖' }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="best_hit" label="最高命中" width="90" align="right" />
        <el-table-column :label="`随机基线 ${pc} 注均值`" width="140" align="right">
          <template #default="{ row }">{{ (row.random_hits / Math.max(1, pc)).toFixed(2) }}</template>
        </el-table-column>
        <el-table-column label="投入 / 奖金" width="120" align="right">
          <template #default="{ row }">¥{{ row.cost }} / ¥{{ row.payout.toFixed(0) }}</template>
        </el-table-column>
        <el-table-column v-for="(tier, ti) in result?.compound || []" :key="tier.key" :label="`${tier.name}（¥${tier.cost_per_draw}）`" width="180" align="right">
          <template #default="{ row }">
            <template v-if="row.compound?.[ti]">
              <el-tag :type="row.compound[ti].won ? 'success' : 'info'" size="small" effect="plain">
                中 {{ row.compound[ti].win_tickets }} 注 · ¥{{ row.compound[ti].payout.toFixed(0) }} · {{ row.compound[ti].best_prize || '未中' }}
              </el-tag>
            </template>
          </template>
        </el-table-column>
      </el-table>
    </el-card>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, watch, onMounted, onBeforeUnmount, nextTick } from 'vue'
import { useRoute } from 'vue-router'
import * as echarts from 'echarts'
import {
  api,
  type VerifyResult,
  type CompoundOddsResult,
  type CoverLabResult,
  type CoverExactResult,
  type CompoundDecodeResult,
  type SplitLabResult,
  type InferenceResult,
  type ParamLabResult,
} from '@/api'
import { TICKET_PRICE, ticketCost } from '@/domain/lottery'
import { useLotteryStore } from '@/stores/lottery'
import { useStatsWindowStore } from '@/stores/statsWindow'
import { useStrategyStore } from '@/stores/strategy'
import { STRATEGY_LABELS } from '@/domain/strategy'
import { useChartTheme, tooltipStyle } from '@/composables/useChartTheme'
import PageHeader from '@/components/PageHeader.vue'
import ChartGuide from '@/components/ChartGuide.vue'
import { PALETTE } from '@/utils/chartPalette'

const lotteryStore = useLotteryStore()
const windowStore = useStatsWindowStore()
const strategyStore = useStrategyStore()
const { getTheme, isDark } = useChartTheme()
const code = computed(() => lotteryStore.currentCode)
const pc = computed(() => result.value?.pick_count ?? strategyStore.config.pick_count)
const strategyLabel = computed(() => STRATEGY_LABELS[result.value?.strategy_config?.strategy ?? strategyStore.config.strategy])
const route = useRoute()
const initRounds = Number(route.query.rounds)
const rounds = ref([10, 30, 50, 60, 100, 200, 500].includes(initRounds) ? initRounds : 30)
const initStart = typeof route.query.start_date === 'string' ? route.query.start_date : ''
const fromDate = ref<string | null>(/^\d{4}-\d{2}-\d{2}$/.test(initStart) ? initStart : null)
const result = ref<VerifyResult | null>(null)
const odds = ref<CompoundOddsResult | null>(null)
const loading = ref(false)
const cover = ref<CoverLabResult | null>(null)
const coverExact = ref<CoverExactResult | null>(null)
const compoundDecode = ref<CompoundDecodeResult | null>(null)
const decodePools = ref<number[]>([])
const splitLab = ref<SplitLabResult | null>(null)
const splitBudget = ref(20)
const splitLoading = ref(false)
const coverLoading = ref(false)
const coverPool = ref(10)
const coverBudget = ref(42)
const coverKeep = ref(5)
const coverPoolMode = ref<'balanced' | 'hot' | 'random'>('balanced')
const coverRounds = ref(100)
const paramLab = ref<ParamLabResult | null>(null)
const paramLoading = ref(false)
const paramSamples = ref(8)
const isPositional = computed(() => (lotteryStore.current?.balls?.[0]?.count ?? 6) === 1)
const emptyInference: InferenceResult = {
  wilson_round_win_ci: [0, 0], random_round_win_ci: [0, 0], mcnemar_b: 0, mcnemar_c: 0,
  mcnemar_p: 1, bootstrap_ci: [0, 0], block_size: 0, round_win_significant: false,
  hit_diff_significant: false, significant: false,
  exact_theory_p: 0, exact_theory_expected: 0, exact_theory_verdict: '', verdict: '',
}
const inf = computed(() => result.value?.inference ?? emptyInference)
const versionText = computed(() =>
  Object.entries(result.value?.prize_versions || {})
    .map(([k, v]) => `${k}: ${v} 期`)
    .join(' / ')
)
function fmtPctCI(ci: [number, number]) { return `${(ci[0] * 100).toFixed(1)}% ~ ${(ci[1] * 100).toFixed(1)}%` }
function fmtDiffCI(ci: [number, number]) { return `[${ci[0].toFixed(2)}, ${ci[1].toFixed(2)}]` }
const chartRef = ref<HTMLElement>()
let chart: echarts.ECharts | null = null
let seq = 0

const s = computed(() => result.value?.summary || {
  total_picks: 0, won_picks: 0, won_rounds: 0, hit_rate: 0, round_win_rate: 0,
  jackpot_rounds: 0, best_hit: 0, avg_hit: 0, expected_per_pick: 0,
  random_avg_hit: 0, random_hit_rate: 0, random_won_rounds: 0, random_round_win_rate: 0,
  exact_round_win_prob: 0, exact_random_round_win_prob: 0, independent_round_win_prob: 0,
  structure_gain: 0, exact_expected_wins: 0, exact_theory_z: 0, exact_theory_p: 0,
  hit_diff: 0, hit_z: 0, prize_counts: {},
  total_cost: 0, total_payout: 0, floating_payout: 0, actual_roi: 0,
  fixed_roi: odds.value?.payout?.fixed_roi ?? 0, reference_roi: odds.value?.payout?.reference_roi ?? 0,
})
const prizeRows = computed(() =>
  Object.entries(s.value.prize_counts)
    .map(([name, count]) => ({ name, count }))
    .sort((a, b) => b.count - a.count)
)
const compoundRows = computed(() => {
  const singleP = odds.value?.tiers?.[0]?.single_any_prize_prob ?? 0
  const singleTheory = singleP > 0 ? 1 - Math.pow(1 - singleP, pc.value) : null
  const p = odds.value?.payout
  const rows: {
    name: string; combos: number; cost: number; totalCost: number; totalPayout: number
    actualROI: number; fixedROI: number; refROI: number
    actualRate: number; theoryRate: number | null
    wonRounds: number; winTickets: number; jackpotRounds: number
  }[] = [
    {
      name: `${pc.value} 注单式（${strategyLabel.value}）`, combos: pc.value, cost: ticketCost(pc.value),
      totalCost: s.value.total_cost, totalPayout: s.value.total_payout,
      actualROI: s.value.actual_roi, fixedROI: p?.fixed_roi ?? 0, refROI: p?.reference_roi ?? 0,
      actualRate: s.value.round_win_rate, theoryRate: singleTheory,
      wonRounds: s.value.won_rounds, winTickets: s.value.won_picks, jackpotRounds: s.value.jackpot_rounds,
    },
  ]
  for (const c of result.value?.compound || []) {
    rows.push({
      name: c.name, combos: c.combos, cost: c.cost_per_draw,
      totalCost: c.total_cost, totalPayout: c.total_payout,
      actualROI: c.actual_roi, fixedROI: c.fixed_roi, refROI: c.reference_roi,
      actualRate: c.round_win_rate, theoryRate: c.theoretical_any_prob,
      wonRounds: c.won_rounds, winTickets: c.win_tickets, jackpotRounds: c.jackpot_rounds,
    })
  }
  return rows
})
function pad(n: number) { return String(n).padStart(2, '0') }

async function load() {
  if (!code.value) return
  const cur = ++seq
  loading.value = true
  try {
    const [res, oddsRes] = await Promise.all([
      api.verify({
        lottery_code: code.value,
        rounds: rounds.value,
        config: strategyStore.configJSON,
        ...(fromDate.value ? { start_date: fromDate.value } : {}),
      }),
      api.compoundOdds(code.value).catch(() => null),
    ])
    if (cur !== seq) return
    result.value = res
    odds.value = oddsRes
    await nextTick()
    renderChart()
  } finally {
    if (cur === seq) loading.value = false
  }
}

function resetCoverDefaults() {
  const k = lotteryStore.current?.balls?.[0]?.count ?? 6
  coverKeep.value = Math.max(1, k - 1)
  coverPool.value = Math.min(14, k + 5)
  coverBudget.value = k >= 7 ? 132 : 42
  cover.value = null
}

async function loadCover() {
  if (!code.value || isPositional.value) return
  coverLoading.value = true
  const params = {
    lottery_code: code.value,
    rounds: coverRounds.value,
    pool_size: coverPool.value,
    ticket_budget: coverBudget.value,
    keep_main: coverKeep.value,
    pool_mode: coverPoolMode.value,
  }
  try {
    cover.value = await api.coverLab(params)
    try {
      coverExact.value = await api.coverExact(params)
    } catch {
      coverExact.value = null
    }
  } finally {
    coverLoading.value = false
  }
}

async function loadParamLab() {
  if (!code.value) return
  paramLoading.value = true
  try {
    paramLab.value = await api.paramLab(code.value, paramSamples.value)
  } finally {
    paramLoading.value = false
  }
}

function renderChart() {
  if (!chartRef.value || !result.value) return
  if (!chart) chart = echarts.init(chartRef.value)
  const theme = getTheme()
  const periods = result.value.periods
  chart.setOption({
    title: { text: `逐轮命中对比（每轮 ${pc.value} 注）`, left: 'center', textStyle: { fontSize: 14, color: theme.textColor } },
    tooltip: { trigger: 'axis', ...tooltipStyle(isDark.value) },
    legend: { data: ['留样最高命中', '留样平均命中', '随机基线平均命中'], bottom: 0, textStyle: { color: theme.textColor } },
    grid: { left: 50, right: 20, top: 40, bottom: 50 },
    xAxis: { type: 'category', name: '核验次序', data: periods.map((p) => `#${p.index}`), axisLabel: { color: theme.textColor }, nameTextStyle: { color: theme.textColor } },
    yAxis: { type: 'value', name: '命中号数', nameTextStyle: { color: theme.textColor }, axisLabel: { color: theme.textColor }, splitLine: { lineStyle: { color: theme.splitLineColor } } },
    series: [
      {
        name: '留样最高命中', type: 'bar',
        data: periods.map((p) => p.best_hit),
        itemStyle: { color: PALETTE.amber },
      },
      {
        name: '留样平均命中', type: 'line', smooth: true, symbolSize: 5,
        data: periods.map((p) => +(p.picks.reduce((a, b) => a + b.hit, 0) / Math.max(1, p.picks.length)).toFixed(2)),
        itemStyle: { color: PALETTE.green },
      },
      {
        name: '随机基线平均命中', type: 'line', smooth: true, symbolSize: 5,
        data: periods.map((p) => +(p.random_hits / Math.max(1, pc.value)).toFixed(2)),
        itemStyle: { color: PALETTE.neutral },
        lineStyle: { type: 'dashed' },
      },
    ],
  }, true)
}

function resetDecodePools() {
  const balls = lotteryStore.current?.balls || []
  decodePools.value = balls.map((b) => Math.min(b.max - b.min + 1, b.count + 1))
}
async function loadCompoundDecode() {
  if (!code.value || isPositional.value) return
  try {
    compoundDecode.value = await api.compoundExact({ lottery_code: code.value, pool_sizes: decodePools.value.join(',') })
  } catch {
    compoundDecode.value = null
  }
}

function splitRowClass({ row }: { row: { key: string } }) {
  return row.key === (splitLab.value?.best_key || '') ? 'split-best-row' : ''
}
async function loadSplit() {
  if (!code.value || isPositional.value) return
  splitLoading.value = true
  try {
    splitLab.value = await api.splitLab({ lottery_code: code.value, pool_sizes: decodePools.value.join(','), budget: splitBudget.value })
  } catch {
    splitLab.value = null
  } finally {
    splitLoading.value = false
  }
}

function onResize() { chart?.resize() }
onMounted(async () => {
  await lotteryStore.load()
  resetCoverDefaults()
  resetDecodePools()
  load()
  loadCover()
  loadParamLab()
  loadCompoundDecode()
  loadSplit()
  window.addEventListener('resize', onResize)
})
watch([code, () => windowStore.window, () => strategyStore.configJSON], () => load())
watch(code, () => { resetCoverDefaults(); resetDecodePools(); loadCover(); loadParamLab(); loadCompoundDecode(); loadSplit() })
watch(() => strategyStore.configJSON, () => loadParamLab())
onBeforeUnmount(() => {
  window.removeEventListener('resize', onResize)
  chart?.dispose()
  chart = null
})
</script>

<style scoped>
.verify-kpis { display: grid; grid-template-columns: repeat(auto-fit, minmax(160px, 1fr)); gap: 12px; }
.verify-kpi { padding: 12px 14px; border: 1px solid var(--color-border); border-radius: var(--radius-sm); background: var(--color-surface); }
.verify-kpi__label { font-size: var(--fs-xs); color: var(--color-muted); letter-spacing: 0.02em; }
.verify-kpi__value { margin-top: 6px; font-family: var(--font-mono); font-size: var(--fs-xl); font-weight: 700; color: var(--color-text); }
.verify-kpi__value small { font-size: var(--fs-sm); font-weight: 500; color: var(--color-muted); }
.verify-kpi__sub { margin-top: 4px; font-size: var(--fs-xs); color: var(--color-muted); }
.verify-picks { padding: 8px 12px; display: flex; flex-direction: column; gap: 8px; }
.verify-pick { display: flex; align-items: center; flex-wrap: wrap; gap: 10px; font-size: var(--fs-xs); }
.verify-pick__idx { font-family: var(--font-mono); color: var(--color-muted); width: 28px; }
.verify-pick__nums { display: inline-flex; flex-wrap: wrap; gap: 6px; }
.verify-pick__group { display: inline-flex; gap: 3px; margin-right: 5px; }
.verify-pick__group + .verify-pick__group { padding-left: 6px; border-left: 1px solid var(--color-border); }
.verify-pick__hit { font-family: var(--font-mono); color: var(--color-text); }
.verify-rule { font-size: var(--fs-sm); line-height: 1.7; color: var(--color-text); }
.verify-rule--note { margin-top: 10px; padding-top: 10px; border-top: 1px solid var(--color-border); color: var(--color-muted); font-size: var(--fs-xs); }
.card-header-inline { display: flex; align-items: center; gap: 10px; flex-wrap: wrap; }
.diff-num { color: var(--color-muted); font-family: var(--font-mono); }
.inference-grid { display: grid; grid-template-columns: repeat(3, 1fr); gap: 12px; }
.theory-divider { margin: 16px 0 10px; padding-top: 12px; border-top: 1px dashed var(--color-border); font-size: var(--fs-sm); font-weight: 600; color: var(--color-text); }
.sub-text { font-size: var(--fs-xs); color: var(--color-muted); }
.inference-cell { padding: 12px 14px; border: 1px solid var(--color-border); border-radius: var(--radius-sm); background: var(--color-surface); }
.inference-cell__label { font-size: var(--fs-xs); color: var(--color-muted); }
.inference-cell__value { margin-top: 6px; font-family: var(--font-mono); font-size: var(--fs-lg); font-weight: 700; color: var(--color-text); }
.inference-cell__sub { margin-top: 4px; font-size: var(--fs-xs); color: var(--color-muted); }
.cover-controls { display: flex; align-items: center; flex-wrap: wrap; gap: 8px; margin-bottom: 12px; }
.cover-controls__label { font-size: var(--fs-xs); color: var(--color-muted); }
.cover-guarantee { display: flex; align-items: center; flex-wrap: wrap; gap: 10px 18px; padding: 10px 12px; margin-bottom: 12px; border: 1px solid var(--color-border); border-radius: var(--radius-sm); background: var(--color-surface); font-size: var(--fs-xs); color: var(--color-muted); }
.cover-guarantee b { font-family: var(--font-mono); color: var(--color-text); }
.param-sensitive { margin-top: 12px; font-size: var(--fs-xs); color: var(--color-muted); }
.cover-exact { margin-top: 14px; padding-top: 12px; border-top: 1px dashed var(--color-border); }
.cover-exact__title { font-size: var(--fs-sm); font-weight: 600; margin-bottom: 10px; color: var(--color-text); }
.cover-exact__grid { display: grid; grid-template-columns: repeat(3, 1fr); gap: 10px; }
.cover-exact .neg { color: var(--color-danger); }
.compound-decode { margin-top: 14px; padding-top: 12px; border-top: 1px dashed var(--color-border); }
.compound-decode__title { font-size: var(--fs-sm); font-weight: 600; margin-right: 6px; }
.compound-decode__toolbar { display: flex; align-items: center; flex-wrap: wrap; gap: 8px; margin-bottom: 8px; }
.compound-decode .neg { color: var(--color-danger); }
:deep(.split-best-row) { background: var(--color-accent-soft) !important; }
.delta-up { color: var(--color-danger); font-family: var(--font-mono); font-weight: 600; }
.delta-down { color: var(--color-good); font-family: var(--font-mono); font-weight: 600; }
:deep(.ball-num + .ball-num) { margin-left: 0; }
@media (max-width: 1100px) { .verify-kpis { grid-template-columns: repeat(3, 1fr); } .inference-grid { grid-template-columns: 1fr; } }
@media (max-width: 640px) { .verify-kpis { grid-template-columns: 1fr; } }
</style>
