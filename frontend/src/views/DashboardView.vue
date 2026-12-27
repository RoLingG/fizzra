<script setup lang="ts">
// 总览页：总分、项目分布与趋势（顶部评分与风险主区委托给 DashboardHero）
import { computed, defineAsyncComponent, onBeforeUnmount, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { storeToRefs } from 'pinia'

import { projectApi, reportError } from '@/api/client'
import type { ProjectSummary } from '@/api/types'
import { scoreClass, statusTagType } from '@/api/format'
import { useFormat } from '@/composables/useFormat'
import { useSystemStore } from '@/stores/system'
import DashboardHero from '@/components/dashboard/DashboardHero.vue'
import StatTile from '@/components/StatTile.vue'
import SeverityBar from '@/components/SeverityBar.vue'

const TrendChart = defineAsyncComponent(() => import('@/components/TrendChart.vue'))

const SCORE_FALLBACK_MS = 1600

const router = useRouter()
const { t } = useI18n()

const { formatRelative } = useFormat()
const systemStore = useSystemStore()
const { minScore } = storeToRefs(systemStore)

const loading = ref(true)
const projects = ref<ProjectSummary[]>([])
const chartHost = ref<HTMLElement | null>(null)
const chartReady = ref(false)

let unmounted = false
let chartObserver: IntersectionObserver | null = null
let chartFallbackTimer = 0
let chartIdleHandle = 0
let chartIdleByRaf = false

/** 清理趋势图延迟加载的观察器与定时器 */
function clearChartDeferral() {
  chartObserver?.disconnect()
  chartObserver = null
  if (chartFallbackTimer) {
    window.clearTimeout(chartFallbackTimer)
    chartFallbackTimer = 0
  }
  if (chartIdleHandle) {
    if (chartIdleByRaf && typeof window.cancelIdleCallback === 'function') {
      window.cancelIdleCallback(chartIdleHandle)
    } else {
      window.clearTimeout(chartIdleHandle)
    }
    chartIdleHandle = 0
    chartIdleByRaf = false
  }
}

/** 触发趋势图挂载并释放延迟调度资源 */
function enableChart() {
  if (chartReady.value) return
  chartReady.value = true
  clearChartDeferral()
}

/** 评分环落定后按视口可见性或主线程空闲时机挂载趋势图 */
function onScoreSettled() {
  if (unmounted || chartReady.value) return
  if (chartFallbackTimer) {
    window.clearTimeout(chartFallbackTimer)
    chartFallbackTimer = 0
  }
  const host = chartHost.value
  if (!host || typeof IntersectionObserver === 'undefined') {
    enableChart()
    return
  }
  chartObserver?.disconnect()
  chartObserver = new IntersectionObserver(
    (entries) => {
      if (entries.some((e) => e.isIntersecting)) enableChart()
    },
    { rootMargin: '240px 0px' },
  )
  chartObserver.observe(host)

  if (typeof window.requestIdleCallback === 'function') {
    chartIdleByRaf = true
    chartIdleHandle = window.requestIdleCallback(() => enableChart(), { timeout: 600 })
  } else {
    chartIdleByRaf = false
    chartIdleHandle = window.setTimeout(() => enableChart(), 250)
  }
}

onMounted(async () => {
  try {
    projects.value = await projectApi.list()
  } catch (error) {
    reportError(error, t('errors.loadProjects'))
  } finally {
    loading.value = false
  }
  if (!unmounted && projects.value.length && !chartReady.value) {
    chartFallbackTimer = window.setTimeout(onScoreSettled, SCORE_FALLBACK_MS)
  }
  try {
    await systemStore.fetch()
  } catch {
    // 门禁线是附加信息，取不到时静默跳过
  }
})

onBeforeUnmount(() => {
  unmounted = true
  clearChartDeferral()
})

const analysed = computed(() => projects.value.filter((p) => p.latest))

const totalIssues = computed(() =>
  analysed.value.reduce(
    (acc, p) => {
      const a = p.latest
      if (!a) return acc
      acc.critical += a.criticalIssues
      acc.error += a.errorIssues
      acc.warning += a.warningIssues
      acc.info += a.infoIssues
      return acc
    },
    { critical: 0, error: 0, warning: 0, info: 0 } as Record<string, number>,
  ),
)

const issueCount = computed(() => Object.values(totalIssues.value).reduce((a, b) => a + b, 0))

// 只取各项目最新一次分析的平均分，与下方全历史统计口径不同
const averageScore = computed(() => {
  if (!analysed.value.length) return null
  return analysed.value.reduce((acc, p) => acc + (p.latest?.score ?? 0), 0) / analysed.value.length
})

const gatesPassing = computed(() => analysed.value.filter((p) => p.latest?.gateStatus === 'passed').length)

// 汇总全部历史，与上方平均分的口径不同
const history = computed(() => {
  const stats = projects.value.map((p) => p.stats).filter(Boolean)
  const runs = stats.reduce((a, s) => a + s.runs, 0)
  const passed = stats.reduce((a, s) => a + s.passedRuns, 0)
  const scored = stats.filter((s) => s.runs > 0)

  return {
    best: scored.length ? Math.max(...scored.map((s) => s.bestScore)) : null,
    worst: scored.length ? Math.min(...scored.map((s) => s.worstScore)) : null,
    runs,
    passed,
  }
})

const criticalProjects = computed(() =>
  analysed.value
    .filter((p) => (p.latest?.criticalIssues ?? 0) > 0)
    .map((p) => ({ id: p.id, name: p.name, count: p.latest!.criticalIssues }))
    .sort((a, b) => b.count - a.count || a.name.localeCompare(b.name)),
)

// 每个分支用完整句子而非拼接翻译碎片，中英文语序不同，拼接会读不通
const securityRisk = computed(() => {
  const { critical, error } = totalIssues.value

  if (critical > 0) {
    return {
      label: t('dashboard.security.highLabel'),
      headline: t('dashboard.security.highHeadline', { count: critical }),
      detail: t('dashboard.security.highDetail', { count: critical, errors: error }),
    }
  }
  if (error > 0) {
    return {
      label: t('dashboard.security.elevatedLabel'),
      headline: t('dashboard.security.elevatedHeadline', { count: error }),
      detail: t('dashboard.security.elevatedDetail', { count: error }),
    }
  }
  if (!analysed.value.length) {
    return {
      label: t('dashboard.security.unknownLabel'),
      headline: t('dashboard.security.unknownHeadline'),
      detail: t('dashboard.security.unknownDetail'),
    }
  }
  return {
    label: t('dashboard.security.lowLabel'),
    headline: t('dashboard.security.lowHeadline'),
    detail: t('dashboard.security.lowDetail'),
  }
})

// 排除没有覆盖率报告的项目而非记零，未测量不等于未覆盖
const coverage = computed(() => {
  const measured = analysed.value.map((p) => p.latest?.metrics?.coverage ?? 0).filter((c) => c > 0)

  if (!measured.length) {
    return {
      display: t('dashboard.coverageNotAvailable'),
      tone: '',
      hint: t('dashboard.coverageHint'),
    }
  }

  const mean = measured.reduce((a, b) => a + b, 0) / measured.length
  return {
    display: `${mean.toFixed(0)}%`,
    tone: mean >= 80 ? 'score-good' : mean >= 60 ? 'score-ok' : 'score-warn',
    hint: t('dashboard.coverageMeasured', {
      measured: measured.length,
      total: analysed.value.length,
    }),
  }
})

const criticalSummary = computed(() => {
  const offenders = analysed.value
    .filter((p) => (p.latest?.criticalIssues ?? 0) > 0)
    .map((p) => `${p.name} (${p.latest!.criticalIssues})`)

  if (!offenders.length) return ''
  return t('dashboard.criticalSummary', {
    count: totalIssues.value.critical,
    projects: offenders.join(', '),
  })
})

const needsAttention = computed(() =>
  [...analysed.value].sort((a, b) => (a.latest?.score ?? 0) - (b.latest?.score ?? 0)).slice(0, 5),
)

// 按分析时间戳分组，同一时间的多个项目合并为一个点
const aggregateTrend = computed(() => {
  const byDate = new Map<
    string,
    { score: number[]; total: number; critical: number; errors: number; warnings: number; gates: string[] }
  >()

  for (const project of analysed.value) {
    const latest = project.latest
    if (!latest) continue
    const key = latest.createdAt
    const entry = byDate.get(key) ?? { score: [], total: 0, critical: 0, errors: 0, warnings: 0, gates: [] }
    entry.score.push(latest.score)
    entry.total += latest.totalIssues
    entry.critical += latest.criticalIssues
    entry.errors += latest.errorIssues
    entry.warnings += latest.warningIssues
    entry.gates.push(latest.gateStatus)
    byDate.set(key, entry)
  }

  return [...byDate.entries()]
    .sort(([a], [b]) => a.localeCompare(b))
    .map(([at, entry]) => ({
      analysisId: at,
      at,
      score: entry.score.reduce((a, b) => a + b, 0) / entry.score.length,
      total: entry.total,
      critical: entry.critical,
      errors: entry.errors,
      warnings: entry.warnings,
      gateStatus: (entry.gates.every((g) => g === 'passed') ? 'passed' : 'failed') as
        | 'passed'
        | 'failed'
        | 'skipped',
    }))
})

const recent = computed(() =>
  analysed.value
    .map((p) => ({ project: p, analysis: p.latest! }))
    .sort((a, b) => new Date(b.analysis.createdAt).getTime() - new Date(a.analysis.createdAt).getTime())
    .slice(0, 8),
)

function openProject(id: string) {
  router.push({ name: 'project-detail', params: { id } })
}
</script>

<template>
  <div v-loading="loading" class="dashboard">
    <section v-if="!loading && !projects.length" class="card empty-band" v-reveal>
      <h1 class="display-md">{{ t('dashboard.emptyTitle') }}</h1>
      <p class="lead">{{ t('dashboard.emptyBody') }}</p>
      <pre class="code-block empty-code">fizzra scan ./your-project</pre>
      <el-button type="primary" size="large" @click="router.push({ name: 'projects' })">
        {{ t('dashboard.addProject') }}
      </el-button>
    </section>

    <template v-else-if="projects.length">
      <DashboardHero
        :analysed="analysed"
        :average-score="averageScore"
        :min-score="minScore"
        :gates-passing="gatesPassing"
        :history="history"
        :security-risk="securityRisk"
        :critical-projects="criticalProjects"
        @open-project="openProject"
        @open-projects="router.push({ name: 'projects' })"
        @score-settled="onScoreSettled"
      />

      <!-- 严重问题提示：不用整片红底——在黑白页面上那是最重的色块，
           会抢走评分环的注意力。改成「一条红边 + 墨色正文」：
           颜色只留在左侧 3px 的线和标题前的图标上，页面其余部分仍是黑白。 -->
      <aside v-if="totalIssues.critical > 0" class="critical-note" v-reveal role="status">
        <span class="critical-note-mark" aria-hidden="true">
          <svg viewBox="0 0 16 16" width="16" height="16">
            <circle cx="8" cy="8" r="7" fill="none" stroke="currentColor" stroke-width="1.6" />
            <path d="M8 4.4v4.4" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" />
            <circle cx="8" cy="11.6" r="0.95" fill="currentColor" />
          </svg>
        </span>
        <div class="critical-note-body">
          <p class="critical-note-title">{{ t('dashboard.criticalAlertTitle') }}</p>
          <p class="critical-note-text">{{ criticalSummary }}</p>
        </div>
      </aside>

      <section class="tiles" v-reveal>
        <StatTile
          :label="t('dashboard.statOpenIssues')"
          :value="issueCount"
          :hint="t('dashboard.statAcross', { count: analysed.length })"
        />
        <StatTile
          :label="t('dashboard.statCritical')"
          :value="totalIssues.critical"
          :tone="totalIssues.critical > 0 ? 'score-bad' : 'score-good'"
          :hint="t('dashboard.statRequiresAction')"
        />
        <StatTile
          :label="t('dashboard.statHigh')"
          :value="totalIssues.error"
          :tone="totalIssues.error > 0 ? 'score-warn' : 'score-good'"
          :hint="t('dashboard.statErrorLevel')"
        />
        <StatTile
          :label="t('dashboard.statProjects')"
          :value="projects.length"
          :hint="t('dashboard.statAnalysed', { count: analysed.length })"
        />
        <StatTile
          :label="t('dashboard.statCoverage')"
          :value="coverage.display"
          :tone="coverage.tone"
          :hint="coverage.hint"
        />
      </section>

      <section class="card section" v-reveal>
        <h2 class="section-title">{{ t('dashboard.sectionIssueMix') }}</h2>
        <p class="section-sub">{{ t('dashboard.sectionIssueMixSub') }}</p>
        <SeverityBar :counts="totalIssues" legend />
      </section>

      <section ref="chartHost" class="card section no-card-wave" v-reveal>
        <h2 class="section-title">{{ t('dashboard.sectionScoreHistory') }}</h2>
        <p class="section-sub">{{ t('dashboard.sectionScoreHistorySub') }}</p>
        <Suspense v-if="chartReady">
          <TrendChart :trend="aggregateTrend" />
          <template #fallback>
            <div class="chart-skeleton" />
          </template>
        </Suspense>
        <div v-else class="chart-skeleton" />
      </section>

      <div class="split">
        <section class="card section" v-reveal>
          <h2 class="section-title">{{ t('dashboard.sectionNeedsAttention') }}</h2>
          <p class="section-sub">{{ t('dashboard.sectionNeedsAttentionSub') }}</p>
          <ul class="plain-list">
            <li
              v-for="(project, i) in needsAttention"
              :key="project.id"
              class="plain-row clickable stagger-item"
              :style="{ '--i': i }"
              @click="openProject(project.id)"
            >
              <span class="sev-dot" :style="{ background: project.color }" />
              <span class="grow truncate">{{ project.name }}</span>
              <span class="score" :class="scoreClass(project.latest?.score ?? 0)">
                {{ project.latest?.score.toFixed(1) }}
              </span>
              <!-- 扫描进行中时没有门禁结果，显示 gate 键会渲染成未解析的 `gate.` -->
              <el-tag
                v-if="project.latest?.gateStatus"
                :type="statusTagType(project.latest.gateStatus)"
                size="small"
                effect="plain"
              >
                {{ t(`gate.${project.latest.gateStatus}`) }}
              </el-tag>
              <el-tag
                v-else-if="project.latest"
                :type="statusTagType(project.latest.status)"
                size="small"
                effect="plain"
              >
                {{ t(`status.${project.latest.status}`) }}
              </el-tag>
            </li>
          </ul>
        </section>

        <section class="card section" v-reveal>
          <h2 class="section-title">{{ t('dashboard.sectionRecent') }}</h2>
          <p class="section-sub">{{ t('dashboard.sectionRecentSub') }}</p>
          <ul class="plain-list">
            <li
              v-for="(item, i) in recent"
              :key="item.analysis.id"
              class="plain-row clickable stagger-item"
              :style="{ '--i': i }"
              @click="openProject(item.project.id)"
            >
              <div class="stack grow">
                <span class="truncate">{{ item.project.name }}</span>
                <span class="soft body-sm">{{ formatRelative(item.analysis.createdAt) }}</span>
              </div>
              <span class="score" :class="scoreClass(item.analysis.score)">
                {{ item.analysis.score.toFixed(1) }}
              </span>
              <span class="soft body-sm">
                {{ t('dashboard.issuesCount', item.analysis.totalIssues) }}
              </span>
            </li>
          </ul>
        </section>
      </div>
    </template>
  </div>
</template>

<style scoped>
.dashboard {
  display: flex;
  flex-direction: column;
  gap: var(--s-lg);
}

.empty-band {
  padding: var(--s-xxl) var(--s-xl);
  text-align: center;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: var(--s-md);
}

.empty-band h1 {
  margin: 0;
}

.lead {
  margin: 0;
  max-width: 52ch;
  color: var(--text-body);
}

.empty-code {
  background: var(--surface);
  color: var(--text-body);
  max-width: 100%;
}

.tiles {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(170px, 1fr));
  gap: var(--s-md);
}

.section {
  padding: var(--s-lg);
}

.section > .section-sub {
  padding-bottom: 12px;
  margin-bottom: 14px;
  border-bottom: 1px solid var(--border);
}

/* 严重问题提示。整片红底在黑白页面上是最重的色块，会和右侧强调卡、评分环
   抢注意力；这里只把颜色留在左侧一条 3px 的红线和图标上，文字用墨色。
   阅读顺序仍是「先看到线，再读结论」——但页面主色保持黑白。 */
.critical-note {
  display: flex;
  align-items: flex-start;
  gap: var(--s-sm);
  padding: var(--s-sm) var(--s-md) var(--s-sm) var(--s-md);
  border-left: 3px solid var(--sev-critical);
  border-radius: 0 var(--r-md) var(--r-md) 0;
  background: var(--bg-sunken);
}

.critical-note-mark {
  flex: 0 0 auto;
  display: flex;
  margin-top: 1px;
  color: var(--sev-critical);
}

.critical-note-body {
  min-width: 0;
}

.critical-note-title {
  margin: 0 0 2px;
  font: var(--t-title-sm);
  font-weight: 600;
  color: var(--text);
}

.critical-note-text {
  margin: 0;
  font: var(--t-body-sm);
  color: var(--text-muted);
  line-height: 1.55;
}

/* .section-title / .section-sub 定义在 main.css，全站共用一套尺度 */

.split {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: var(--s-md);
}

.plain-list {
  list-style: none;
  margin: 0;
  padding: 0;
}

.plain-row {
  display: flex;
  align-items: center;
  gap: var(--s-sm);
  padding: 10px 0;
  border-bottom: 1px solid var(--border-soft);
}

.plain-row:last-child {
  border-bottom: none;
}

.clickable {
  cursor: pointer;
  margin: 0 calc(var(--s-xs) * -1);
  padding-left: var(--s-xs);
  padding-right: var(--s-xs);
  border-radius: var(--r-sm);
}

.clickable:hover {
  background: var(--surface-soft);
}

.grow {
  flex: 1 1 auto;
  min-width: 0;
}

.truncate {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  /* flex 子项默认 min-width: auto，长项目名会把整行撑宽而不是收成省略号 */
  min-width: 0;
}

.score {
  font-variant-numeric: tabular-nums;
  font-weight: 600;
}

.chart-skeleton {
  height: 220px;
  border-radius: var(--r-md);
  background: var(--surface-soft);
}

@media (max-width: 1000px) {
  .split {
    grid-template-columns: 1fr;
  }
}
</style>
