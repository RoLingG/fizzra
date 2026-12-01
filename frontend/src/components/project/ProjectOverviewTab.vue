<script setup lang="ts">
// 项目概览标签页：评分维度构成、严重级别与分析器分布、高频规则及趋势图
import { computed, defineAsyncComponent } from 'vue'
import { useI18n } from 'vue-i18n'

import type { Analysis, IssueStats, TrendPoint } from '@/api/types'
import { formatPercent } from '@/api/format'
import SeverityBar from '@/components/SeverityBar.vue'

const TrendChart = defineAsyncComponent(() => import('@/components/TrendChart.vue'))

const props = defineProps<{
  latest: Analysis | null
  stats: IssueStats | null
  trend: TrendPoint[]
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
</script>

<template>
  <!-- 卡片按 DOM 顺序错峰出现，时序写在 `.stagger-item` 的 CSS 里，
       不再和 v-reveal 各写一套 transform -->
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

    <!-- 两张图的标题由 TrendChart 自带，外层不可再加标题 -->
    <section class="card panel wide trend-panel stagger-item" :style="{ '--i': 3 }">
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
}
</style>
