<script setup lang="ts">
// 项目概览标签页：评分维度构成、严重级别与分析器分布、高频规则、扫描耗时对比及趋势图
import { computed, defineAsyncComponent, ref } from 'vue'
import { useI18n } from 'vue-i18n'

import type { Analysis, AnalyzerTiming, IssueStats, TrendPoint } from '@/api/types'
import { formatDuration, formatPercent } from '@/api/format'
import SeverityBar from '@/components/SeverityBar.vue'

const TrendChart = defineAsyncComponent(() => import('@/components/TrendChart.vue'))

const props = defineProps<{
  latest: Analysis | null
  stats: IssueStats | null
  trend: TrendPoint[]
  history?: Analysis[]
  minScore?: number
}>()

const { t } = useI18n()

const metrics = computed(() => props.latest?.metrics ?? null)

// 维度名取自翻译目录，权重需与 api/format.ts 中的评分算法保持一致
const scoreDimensions = computed(() => {
  const a = props.latest
  if (!a) return []
  return [
    {
      name: t('quality.security'),
      weight: 0.3,
      detail: t('project.hintCriticalError', {
        critical: a.criticalIssues,
        errors: a.errorIssues,
      }),
    },
    {
      name: t('quality.bugs'),
      weight: 0.3,
      detail: t('dashboard.issuesCount', a.warningIssues),
    },
    {
      name: t('quality.maintainability'),
      weight: 0.2,
      detail: `${formatPercent(metrics.value?.duplication ?? 0)} ${t('project.mDuplication').toLowerCase()}`,
    },
    {
      name: t('quality.complexity'),
      weight: 0.12,
      detail: `avg ${(metrics.value?.avgComplexity ?? 0).toFixed(1)}, worst ${metrics.value?.maxComplexity ?? 0}`,
    },
    {
      name: t('quality.coverage'),
      weight: 0.08,
      detail: metrics.value?.coverage
        ? formatPercent(metrics.value.coverage)
        : t('quality.notMeasured'),
    },
  ]
})

// 查找最近一次先于当前扫描且执行成功的历史记录，作为耗时增减对比基准
const previousSuccess = computed<Analysis | null>(() => {
  const cur = props.latest
  const list = props.history ?? []
  if (!cur || list.length === 0) return null
  const curTime = Date.parse(cur.startedAt)
  const candidates = list.filter((item) => {
    if (item.id === cur.id || item.status !== 'success') return false
    const ts = Date.parse(item.startedAt)
    if (Number.isFinite(curTime) && Number.isFinite(ts)) {
      return ts <= curTime
    }
    return true
  })
  candidates.sort((a, b) => Date.parse(b.startedAt) - Date.parse(a.startedAt))
  return candidates[0] ?? null
})

type DeltaTone = 'good' | 'warn' | 'flat' | 'new'

interface DurationDelta {
  text: string
  tone: DeltaTone
}

// formatSignedDuration 将耗时差值格式化为带正负号的紧凑文本（ms / s / m s）
function formatSignedDuration(diffMs: number): string {
  const sign = diffMs > 0 ? '+' : '-'
  const abs = Math.abs(diffMs)
  if (abs < 1000) return `${sign}${Math.round(abs)} ms`
  const seconds = abs / 1000
  if (seconds < 60) return `${sign}${seconds.toFixed(1)} s`
  const minutes = Math.floor(seconds / 60)
  const rest = Math.round(seconds % 60)
  return `${sign}${minutes}m ${rest}s`
}

// formatTimingDuration 格式化单个分析器的执行耗时，跳过项显示占位符，亚毫秒耗时显示 < 1 ms
function formatTimingDuration(ms: number, status: AnalyzerTiming['status']): string {
  if (status === 'skipped' && ms <= 0) return '—'
  if (ms === 0) return '< 1 ms'
  return formatDuration(ms)
}

// buildDelta 计算本次与上次成功扫描的耗时变化及配色语气，忽略微小抖动避免视觉噪声
function buildDelta(currentMs: number, prevMs: number | undefined, includePercent: boolean): DurationDelta | null {
  if (prevMs === undefined) return null
  const diff = currentMs - prevMs
  // 200ms 且幅度小于 3% 以内视为正常抖动，避免无意义红绿跳动
  const pct = prevMs > 0 ? Math.round((diff / prevMs) * 100) : 0
  if (Math.abs(diff) < 200 && Math.abs(pct) < 3) {
    return { text: includePercent ? t('project.scanDurationSame') : '≈', tone: 'flat' }
  }
  const signed = formatSignedDuration(diff)
  const text = includePercent && prevMs > 0 ? `${signed} (${pct > 0 ? `+${pct}` : pct}%)` : signed
  return { text, tone: diff < 0 ? 'good' : 'warn' }
}

// 计算本次总耗时相较于上一次成功扫描的增减与百分比
const totalDurationDelta = computed<DurationDelta | null>(() => {
  const cur = props.latest
  const prev = previousSuccess.value
  if (!cur || !prev || prev.durationMs <= 0) return null
  return buildDelta(cur.durationMs, prev.durationMs, true)
})

interface TimingRow {
  key: string
  analyzer: string
  module: string
  durationMs: number
  issues: number
  status: AnalyzerTiming['status']
  barPercent: number
  delta: DurationDelta | null
}

const showSkippedTimings = ref(false)

// 组装各分析器耗时行：仅以已执行分析器的最大耗时做主进度条基准，跳过项独立沉底折叠展示
const timingRows = computed<TimingRow[]>(() => {
  const list = props.latest?.analyzerTimings ?? []
  if (list.length === 0) return []

  const prevList = previousSuccess.value?.analyzerTimings ?? []
  const hasPrevTimings = prevList.length > 0
  const prevMap = new Map<string, AnalyzerTiming>()
  for (const item of prevList) {
    prevMap.set(`${item.analyzer}\0${item.module ?? ''}`, item)
  }

  const activeMaxMs = list
    .filter((item) => item.status !== 'skipped')
    .reduce((acc, item) => (item.durationMs > acc ? item.durationMs : acc), 0)
  const maxMs =
    activeMaxMs > 0
      ? activeMaxMs
      : list.reduce((acc, item) => (item.durationMs > acc ? item.durationMs : acc), 0)

  return list.map((item) => {
    const mod = item.module ?? ''
    const key = `${item.analyzer}\0${mod}`
    const prev = prevMap.get(key)
    let delta: DurationDelta | null = null
    if (hasPrevTimings) {
      if (prev) {
        delta = buildDelta(item.durationMs, prev.durationMs, false)
      } else if (item.status !== 'skipped') {
        delta = { text: t('project.scanDurationNew'), tone: 'new' }
      }
    }
    const barPercent =
      maxMs > 0 && item.durationMs > 0
        ? Math.min(100, Math.max(2, Math.round((item.durationMs / maxMs) * 100)))
        : 0
    return {
      key,
      analyzer: item.analyzer,
      module: mod,
      durationMs: item.durationMs,
      issues: item.issues,
      status: item.status,
      barPercent,
      delta,
    }
  })
})

const activeTimingRows = computed(() => timingRows.value.filter((row) => row.status !== 'skipped'))
const skippedTimingRows = computed(() => timingRows.value.filter((row) => row.status === 'skipped'))
</script>

<template>
  <div data-tab="overview" class="overview triple" v-reveal>
    <section class="card panel stagger-item" :style="{ '--i': 0 }">
      <h3 class="section-title">{{ t('project.scoreContribution') }}</h3>
      <p class="muted sub">{{ t('project.scoreContributionSub') }}</p>
      <div class="card-scroll">
        <table class="breakdown">
          <thead>
            <tr>
              <th>{{ t('project.colDimension') }}</th>
              <th>{{ t('project.colWeight') }}</th>
              <th>{{ t('project.colDetail') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="dim in scoreDimensions" :key="dim.name">
              <td>{{ dim.name }}</td>
              <td>{{ (dim.weight * 100).toFixed(0) }}%</td>
              <td class="muted">{{ dim.detail }}</td>
            </tr>
          </tbody>
        </table>
      </div>
    </section>

    <section v-if="stats" class="card panel stagger-item" :style="{ '--i': 1 }">
      <h3 class="section-title">{{ t('project.issueDistribution') }}</h3>
      <SeverityBar :counts="stats.bySeverity" legend />
      <h4 class="sub-title">{{ t('project.byAnalyzer') }}</h4>
      <!-- 分析器数量随项目增长，列表单独滚动，柱状图保持可见 -->
      <div class="card-scroll">
        <ul class="analyzer-list">
          <li v-for="(count, name) in stats.byAnalyzer" :key="name">
            <span class="mono">{{ name }}</span>
            <strong>{{ count }}</strong>
          </li>
        </ul>
      </div>
    </section>

    <section
      v-if="stats?.topRules?.length"
      class="card panel stagger-item"
      :style="{ '--i': 2 }"
    >
      <h3 class="section-title">{{ t('project.mostFrequentRules') }}</h3>
      <div class="card-scroll">
        <table class="breakdown">
          <thead>
            <tr>
              <th>{{ t('issue.colRule') }}</th>
              <th>{{ t('issue.colAnalyzer') }}</th>
              <th>{{ t('project.colCount') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="rule in stats.topRules.slice(0, 12)" :key="`${rule.analyzer}-${rule.rule}`">
              <td>{{ rule.rule }}</td>
              <td class="muted">{{ rule.analyzer }}</td>
              <td>{{ rule.count }}</td>
            </tr>
          </tbody>
        </table>
      </div>
    </section>

    <!-- 扫描总耗时与各分析器执行耗时及历史增减 -->
    <section v-if="latest" class="card panel wide timing-panel stagger-item" :style="{ '--i': 3 }">
      <div class="timing-head">
        <div class="timing-head-copy">
          <h3 class="section-title">{{ t('project.scanDurationHeading') }}</h3>
          <p class="muted sub timing-sub">{{ t('project.scanDurationSub') }}</p>
        </div>
        <div class="timing-total">
          <span class="timing-total-label">{{ t('project.scanDurationTotal') }}</span>
          <strong class="timing-total-value mono">{{ formatDuration(latest.durationMs) }}</strong>
          <span
            v-if="totalDurationDelta"
            class="delta-pill"
            :class="`delta-${totalDurationDelta.tone}`"
            :title="
              previousSuccess
                ? t('project.scanDurationDeltaHint', { prev: formatDuration(previousSuccess.durationMs) })
                : undefined
            "
          >
            {{ totalDurationDelta.text }}
          </span>
          <span v-else class="delta-pill delta-flat">{{ t('project.scanDurationBaseline') }}</span>
        </div>
      </div>

      <div v-if="timingRows.length" class="timing-scroll">
        <ul v-if="activeTimingRows.length" class="timing-list">
          <li v-for="row in activeTimingRows" :key="row.key" class="timing-row">
            <div class="timing-name">
              <span class="mono timing-analyzer">{{ row.analyzer }}</span>
              <span v-if="row.module" class="timing-module mono">{{ row.module }}</span>
              <span
                v-if="row.status === 'failed'"
                class="timing-status timing-status-failed"
              >
                {{ t('project.scanDurationStatusFailed') }}
              </span>
            </div>

            <div class="timing-bar-track" aria-hidden="true">
              <div
                class="timing-bar-fill"
                :class="`timing-bar-${row.status}`"
                :style="{ width: `${row.barPercent}%` }"
              />
            </div>

            <div class="timing-meta">
              <span class="timing-duration mono">
                {{ formatTimingDuration(row.durationMs, row.status) }}
              </span>
              <span
                v-if="row.delta"
                class="delta-pill delta-compact mono"
                :class="`delta-${row.delta.tone}`"
              >
                {{ row.delta.text }}
              </span>
              <span v-else class="delta-placeholder" />
              <span v-if="row.issues > 0" class="timing-issues muted">
                {{ t('project.scanDurationIssues', { count: row.issues }) }}
              </span>
            </div>
          </li>
        </ul>

        <div v-if="skippedTimingRows.length" class="timing-skipped-wrap">
          <button
            type="button"
            class="timing-skipped-toggle"
            :aria-expanded="showSkippedTimings"
            @click="showSkippedTimings = !showSkippedTimings"
          >
            <span>
              {{
                showSkippedTimings
                  ? t('project.scanDurationHideSkipped', { count: skippedTimingRows.length })
                  : t('project.scanDurationShowSkipped', { count: skippedTimingRows.length })
              }}
            </span>
            <svg
              class="timing-skipped-chevron"
              :class="{ open: showSkippedTimings }"
              viewBox="0 0 16 16"
              aria-hidden="true"
            >
              <path d="M4 6l4 4 4-4" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" />
            </svg>
          </button>

          <div class="timing-skipped-collapse" :class="{ open: showSkippedTimings }">
            <div class="timing-skipped-inner">
              <ul class="timing-list timing-list-skipped">
                <li v-for="row in skippedTimingRows" :key="row.key" class="timing-row">
                  <div class="timing-name">
                    <span class="mono timing-analyzer">{{ row.analyzer }}</span>
                    <span v-if="row.module" class="timing-module mono">{{ row.module }}</span>
                    <span class="timing-status timing-status-skipped">
                      {{ t('project.scanDurationStatusSkipped') }}
                    </span>
                  </div>

                  <div class="timing-bar-track" aria-hidden="true">
                    <div
                      class="timing-bar-fill timing-bar-skipped"
                      :style="{ width: `${row.barPercent}%` }"
                    />
                  </div>

                  <div class="timing-meta">
                    <span class="timing-duration mono">
                      {{ formatTimingDuration(row.durationMs, row.status) }}
                    </span>
                    <span v-if="row.delta" class="delta-pill delta-compact mono" :class="`delta-${row.delta.tone}`">
                      {{ row.delta.text }}
                    </span>
                    <span v-else class="delta-placeholder" />
                  </div>
                </li>
              </ul>
            </div>
          </div>
        </div>
      </div>
      <p v-else class="muted timing-empty">{{ t('project.scanDurationEmpty') }}</p>
    </section>

    <section class="card panel wide trend-panel no-card-wave stagger-item" :style="{ '--i': 4 }">
      <Suspense>
        <TrendChart :trend="trend" :min-score="minScore" />
        <template #fallback><div class="skeleton" /></template>
      </Suspense>
    </section>
  </div>
</template>

<style scoped>
.panel {
  padding: var(--s-lg);
}

.panel.wide {
  grid-column: 1 / -1;
}

.trend-panel {
  padding-top: var(--s-md);
}

.overview {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: var(--s-md);
}

/* 概览页顶部三张表并排，趋势图等宽幅卡片仍占整行 */
.overview.triple {
  grid-template-columns: repeat(3, minmax(0, 1fr));
}

/* 没有统计数据时只剩评分构成一张，让它独占一行而不是挤在三分之一处 */
.overview.triple > .stagger-item:only-child {
  grid-column: 1 / -1;
}

/* 概览页三张表统一限高。卡片定高，主体内容撑满剩余空间并自行滚动，
   某一列条目变多时不会把整行网格一起拉高 */
.overview.triple > .stagger-item:not(.wide) {
  height: 310px;
  display: flex;
  flex-direction: column;
  min-height: 0;
}

.card-scroll {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  /* 给滚动条留出位置，表格右缘不会和卡片内边距贴死 */
  padding-right: var(--s-xxs);
}

/* 滚动时表头留在顶部，读者仍能对上是哪一列 */
.card-scroll thead th {
  position: sticky;
  top: 0;
  z-index: 1;
  background: var(--surface);
}

.sub {
  font-size: 12px;
  margin: 0 0 12px;
  padding-bottom: 10px;
  border-bottom: 1px solid var(--border);
}

.sub-title {
  font-size: 12px;
  font-weight: 600;
  letter-spacing: 0.03em;
  text-transform: uppercase;
  color: var(--text-muted);
  margin: 18px 0 6px;
}

.breakdown {
  width: 100%;
  border-collapse: collapse;
  font-size: 13px;
}

.breakdown th {
  text-align: left;
  font: var(--t-caption-up);
  letter-spacing: var(--ls-caption-up);
  text-transform: uppercase;
  color: var(--text-muted);
  padding: var(--s-xxs) var(--s-xs) 6px 0;
  border-bottom: 1px solid var(--border);
}

/* 三列布局下表格变窄，长规则名和路径要能换行而不是把表格撑出卡片 */
.breakdown td {
  padding: 7px var(--s-xs) 7px 0;
  border-bottom: 1px solid var(--border-soft);
  overflow-wrap: anywhere;
}

.breakdown tr:last-child td {
  border-bottom: none;
}

.analyzer-list {
  list-style: none;
  padding: 0;
  margin: 0;
  display: flex;
  flex-direction: column;
}

.analyzer-list li {
  display: flex;
  justify-content: space-between;
  padding: 5px 0;
  border-bottom: 1px solid var(--border);
  font-size: 13px;
}

.analyzer-list li:last-child {
  border-bottom: none;
}

.timing-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: var(--s-md);
  flex-wrap: wrap;
  padding-bottom: 12px;
  margin-bottom: var(--s-sm);
  border-bottom: 1px solid var(--border);
}

.timing-head-copy {
  min-width: 0;
}

.timing-sub {
  margin-bottom: 0;
  padding-bottom: 0;
  border-bottom: 0;
}

.timing-total {
  display: flex;
  align-items: center;
  gap: var(--s-xs);
  flex-wrap: wrap;
}

.timing-total-label {
  font: var(--t-caption);
  color: var(--text-muted);
}

.timing-total-value {
  font-size: 18px;
  font-weight: 600;
  color: var(--text);
  font-variant-numeric: tabular-nums;
}

.delta-pill {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  padding: 2px 8px;
  border-radius: var(--r-pill);
  font-size: 11px;
  font-weight: 600;
  line-height: 1.4;
  white-space: nowrap;
  font-variant-numeric: tabular-nums;
}

.delta-compact {
  min-width: 66px;
  padding: 1px 7px;
}

.delta-good {
  background: var(--ok-bg);
  color: var(--ok);
}

.delta-warn {
  background: var(--warn-bg);
  color: var(--warn);
}

.delta-flat {
  background: var(--bg-sunken);
  color: var(--text-muted);
  border: 1px solid var(--border);
}

.delta-new {
  background: var(--info-bg);
  color: var(--info);
}

.delta-placeholder {
  display: inline-block;
  min-width: 66px;
}

.timing-scroll {
  max-height: 280px;
  overflow-y: auto;
  padding-right: var(--s-xxs);
}

.timing-list {
  list-style: none;
  padding: 0;
  margin: 0;
  display: flex;
  flex-direction: column;
}

.timing-row {
  display: grid;
  grid-template-columns: minmax(160px, 230px) minmax(80px, 1fr) minmax(190px, auto);
  align-items: center;
  gap: var(--s-sm);
  padding: 7px 0;
  border-bottom: 1px solid var(--border-soft);
  font-size: 13px;
}

.timing-row:last-child {
  border-bottom: none;
}

.timing-name {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
  flex-wrap: wrap;
}

.timing-analyzer {
  color: var(--text);
  font-weight: 500;
}

.timing-module {
  font-size: 11px;
  padding: 1px 6px;
  border-radius: var(--r-xs);
  background: var(--bg-sunken);
  border: 1px solid var(--border);
  color: var(--text-muted);
}

.timing-status {
  font-size: 10px;
  font-weight: 600;
  padding: 1px 6px;
  border-radius: var(--r-pill);
  white-space: nowrap;
}

.timing-status-skipped {
  background: var(--warn-bg);
  color: var(--warn);
}

.timing-status-failed {
  background: var(--danger-bg);
  color: var(--danger);
}

.timing-bar-track {
  height: 6px;
  border-radius: var(--r-pill);
  background: var(--bg-sunken);
  border: 1px solid var(--border-soft);
  overflow: hidden;
}

.timing-bar-fill {
  height: 100%;
  border-radius: var(--r-pill);
  background: var(--text);
  transition: width 0.25s var(--ease-out);
}

.timing-bar-failed {
  background: var(--danger);
}

.timing-bar-skipped {
  background: var(--line-strong);
}

.timing-meta {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: var(--s-xs);
  white-space: nowrap;
}

.timing-duration {
  min-width: 62px;
  text-align: right;
  font-variant-numeric: tabular-nums;
  color: var(--text);
}

.timing-issues {
  min-width: 64px;
  text-align: right;
  font-size: 12px;
  font-variant-numeric: tabular-nums;
}

.timing-skipped-wrap {
  margin-top: 8px;
  padding-top: 8px;
  border-top: 1px dashed var(--border);
}

.timing-skipped-toggle {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  border: 0;
  background: none;
  padding: 4px 8px;
  border-radius: var(--r-sm);
  font-size: 12px;
  color: var(--text-muted);
  cursor: pointer;
  transition:
    color 0.15s var(--ease-out),
    background-color 0.15s var(--ease-out);
}

.timing-skipped-toggle:hover {
  color: var(--text);
  background: var(--bg-sunken);
}

.timing-skipped-chevron {
  width: 13px;
  height: 13px;
  transition: transform 0.24s cubic-bezier(0.16, 1, 0.3, 1);
}

.timing-skipped-chevron.open {
  transform: rotate(180deg);
}

.timing-skipped-collapse {
  display: grid;
  grid-template-rows: 0fr;
  opacity: 0;
  transition:
    grid-template-rows 0.26s cubic-bezier(0.16, 1, 0.3, 1),
    opacity 0.2s var(--ease-out);
}

.timing-skipped-collapse.open {
  grid-template-rows: 1fr;
  opacity: 1;
}

.timing-skipped-inner {
  overflow: hidden;
}

.timing-list-skipped {
  margin-top: 4px;
  opacity: 0.78;
}

.timing-empty {
  margin: var(--s-xs) 0 0;
  font-size: 13px;
}

.skeleton {
  height: 220px;
  border-radius: var(--r-md);
  background: var(--bg);
}

/* 中等宽度下三列过于拥挤，退回两列 */
@media (max-width: 1200px) {
  .overview.triple {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}

@media (max-width: 900px) {
  .overview,
  .overview.triple {
    grid-template-columns: 1fr;
  }

  .timing-row {
    grid-template-columns: 1fr auto;
    gap: 6px var(--s-xs);
  }

  .timing-bar-track {
    grid-column: 1 / -1;
    order: 3;
  }
}
</style>
