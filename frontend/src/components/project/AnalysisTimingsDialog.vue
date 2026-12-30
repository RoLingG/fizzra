<script setup lang="ts">
// 历史单次扫描的分析器耗时明细弹窗
// 采用「顶部三 KPI 卡 + 双轨对比条 + 长尾快速分析器折叠」布局，配合轻量生长与聚焦动效
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'

import type { Analysis, AnalyzerTiming } from '@/api/types'
import { formatDuration, statusTagType } from '@/api/format'
import { useFormat } from '@/composables/useFormat'
import AnalysisTimingRow, {
  type TimingDeltaInfo,
  type TimingRowItem,
} from '@/components/project/AnalysisTimingRow.vue'

const FAST_THRESHOLD_MS = 2500
const FAST_FOLD_MIN_COUNT = 3
const COUNTUP_DURATION_MS = 520

const props = defineProps<{
  open: boolean
  analysis: Analysis | null
  prevAnalysis?: Analysis | null
}>()

const emit = defineEmits<{
  'update:open': [value: boolean]
}>()

const { t } = useI18n()
const { formatDate, triggerLabel } = useFormat()

const visible = computed({
  get: () => props.open,
  set: (v: boolean) => emit('update:open', v),
})

const showSkipped = ref(false)
const showFast = ref(false)
const showDeltaCol = ref(true)
const linkSlowest = ref(false)
const barsReady = ref(false)
const fastBarsReady = ref(false)

// 顶部三卡数字滚动展示值
const displayWallMs = ref(0)
const displaySlowestMs = ref(0)
const displaySpeedup = ref(0)

const rafIds = new Set<number>()

function cancelAnimations() {
  for (const id of rafIds) {
    cancelAnimationFrame(id)
  }
  rafIds.clear()
}

function prefersReducedMotion(): boolean {
  if (typeof window === 'undefined' || !window.matchMedia) return true
  return window.matchMedia('(prefers-reduced-motion: reduce)').matches
}

function easeOutExpo(progress: number): number {
  return progress >= 1 ? 1 : 1 - 2 ** (-10 * progress)
}

function animateNumber(target: number, onUpdate: (val: number) => void) {
  if (prefersReducedMotion() || target <= 0) {
    onUpdate(target)
    return
  }
  const start = performance.now()
  const step = (now: number) => {
    const p = Math.min(1, (now - start) / COUNTUP_DURATION_MS)
    onUpdate(target * easeOutExpo(p))
    if (p < 1) {
      const id = requestAnimationFrame(step)
      rafIds.add(id)
    }
  }
  const id = requestAnimationFrame(step)
  rafIds.add(id)
}

function buildDelta(curMs: number, prevMs: number): TimingDeltaInfo | null {
  if (prevMs <= 0) return null
  const diff = curMs - prevMs
  const abs = Math.abs(diff)
  const pct = Math.round((abs / prevMs) * 100)
  const sign = diff > 0 ? '+' : '-'
  const isFlat = abs < 200 || pct < 5
  // 亚秒且幅度不大的抖动不渲染成红绿文字，避免视觉噪声
  const isNoise = abs < 1000 && pct < 35
  const signedDiff = isFlat ? t('project.scanDurationSame') : `${sign}${formatDuration(abs)}`
  const pctText = isFlat ? '' : `${sign}${pct}%`
  const fullText = isFlat ? t('project.scanDurationSame') : `${signedDiff} (${pctText})`
  const tone: TimingDeltaInfo['tone'] = isFlat ? 'flat' : diff > 0 ? 'slower' : 'faster'
  const cleanTone: TimingDeltaInfo['cleanTone'] = isFlat || isNoise ? 'flat' : tone
  return {
    shortText: cleanTone === 'flat' ? '—' : signedDiff,
    fullText,
    signedDiff,
    pctText,
    tone,
    cleanTone,
    major: cleanTone === 'slower' && abs >= 10000,
  }
}

function formatTimingMs(ms: number, status: AnalyzerTiming['status']): string {
  if (status === 'skipped' && ms <= 0) return t('common.none')
  if (ms < 1) return '<1ms'
  return formatDuration(ms)
}

const totalDelta = computed<TimingDeltaInfo | null>(() => {
  if (!props.analysis || !props.prevAnalysis) return null
  return buildDelta(props.analysis.durationMs, props.prevAnalysis.durationMs)
})

const hasPrevTimings = computed(() => (props.prevAnalysis?.analyzerTimings?.length ?? 0) > 0)

const cumulativeMs = computed(() => {
  const list = props.analysis?.analyzerTimings ?? []
  return list
    .filter((item) => item.status !== 'skipped')
    .reduce((sum, item) => sum + Math.max(0, item.durationMs), 0)
})

const timingRows = computed<TimingRowItem[]>(() => {
  const list = props.analysis?.analyzerTimings ?? []
  if (list.length === 0) return []

  const prevList = props.prevAnalysis?.analyzerTimings ?? []
  const prevMap = new Map<string, AnalyzerTiming>()
  for (const item of prevList) {
    prevMap.set(`${item.analyzer}\0${item.module ?? ''}`, item)
  }

  const active = list.filter((item) => item.status !== 'skipped')
  let scaleMaxMs = active.reduce((acc, item) => (item.durationMs > acc ? item.durationMs : acc), 0)
  for (const item of active) {
    const prev = prevMap.get(`${item.analyzer}\0${item.module ?? ''}`)
    if (prev && prev.durationMs > scaleMaxMs) {
      scaleMaxMs = prev.durationMs
    }
  }
  const wallMs = props.analysis?.durationMs ?? 0
  const sumMs = cumulativeMs.value

  return list.map((item, idx) => {
    const mod = item.module ?? ''
    const key = `${item.analyzer}\0${mod}`
    const prev = prevMap.get(key)
    let delta: TimingDeltaInfo | null = null
    let prevDurationMs: number | null = null

    if (hasPrevTimings.value) {
      if (prev) {
        prevDurationMs = prev.durationMs
        delta = buildDelta(item.durationMs, prev.durationMs)
      } else if (item.status !== 'skipped') {
        const label = t('project.scanDurationNew')
        delta = {
          shortText: label,
          fullText: label,
          signedDiff: label,
          pctText: '',
          tone: 'new',
          cleanTone: 'new',
          major: false,
        }
      }
    }

    const barPercent =
      scaleMaxMs > 0 && item.durationMs > 0
        ? Math.min(100, Math.max(2, Number(((item.durationMs / scaleMaxMs) * 100).toFixed(2))))
        : 0
    const prevBarPercent =
      scaleMaxMs > 0 && prevDurationMs !== null && prevDurationMs > 0
        ? Math.min(100, Math.max(1, Number(((prevDurationMs / scaleMaxMs) * 100).toFixed(2))))
        : 0

    // 主轨内部用于悬停态标注的变慢超出区间占比
    const overrunPercent =
      delta?.cleanTone === 'slower' && prevDurationMs !== null && prevDurationMs > 0 && item.durationMs > prevDurationMs
        ? Math.max(0, Math.min(92, Math.round((1 - prevDurationMs / item.durationMs) * 100)))
        : 0

    const isSlowest =
      idx === 0 &&
      item.status !== 'skipped' &&
      active.length >= 2 &&
      wallMs > 0 &&
      item.durationMs >= wallMs * 0.35

    const sharePercent = sumMs > 0 && item.durationMs > 0 ? ((item.durationMs / sumMs) * 100).toFixed(1) : '0.0'

    return {
      key,
      analyzer: item.analyzer,
      module: mod,
      durationMs: item.durationMs,
      prevDurationMs,
      issues: item.issues,
      status: item.status,
      barPercent,
      prevBarPercent,
      overrunPercent,
      sharePercent,
      delta,
      isSlowest,
    }
  })
})

const activeRows = computed(() => timingRows.value.filter((row) => row.status !== 'skipped'))
const skippedRows = computed(() => timingRows.value.filter((row) => row.status === 'skipped'))

const shouldFoldFast = computed(() => {
  const major = activeRows.value.filter((r) => r.durationMs >= FAST_THRESHOLD_MS || r.status === 'failed')
  const fast = activeRows.value.filter((r) => r.durationMs < FAST_THRESHOLD_MS && r.status !== 'failed')
  return major.length > 0 && fast.length >= FAST_FOLD_MIN_COUNT
})

const primaryRows = computed(() =>
  shouldFoldFast.value
    ? activeRows.value.filter((r) => r.durationMs >= FAST_THRESHOLD_MS || r.status === 'failed')
    : activeRows.value,
)

const fastRows = computed(() =>
  shouldFoldFast.value
    ? activeRows.value.filter((r) => r.durationMs < FAST_THRESHOLD_MS && r.status !== 'failed')
    : [],
)

const fastTotalMs = computed(() => fastRows.value.reduce((sum, r) => sum + Math.max(0, r.durationMs), 0))
const slowestRow = computed<TimingRowItem | null>(() => activeRows.value[0] ?? null)

const slowestWallPct = computed(() => {
  const wall = props.analysis?.durationMs ?? 0
  const top = slowestRow.value
  if (!top || wall <= 0) return 0
  return Math.min(100, Math.round((top.durationMs / wall) * 100))
})

const speedupValue = computed(() => {
  const wall = props.analysis?.durationMs ?? 0
  if (wall <= 0 || cumulativeMs.value <= wall * 1.15) return 0
  return Number((cumulativeMs.value / wall).toFixed(1))
})

const showDeltaColumn = computed(() => hasPrevTimings.value && showDeltaCol.value)

function startEntryAnimations() {
  cancelAnimations()
  barsReady.value = false
  fastBarsReady.value = false

  animateNumber(props.analysis?.durationMs ?? 0, (v) => {
    displayWallMs.value = Math.round(v)
  })
  animateNumber(slowestRow.value?.durationMs ?? 0, (v) => {
    displaySlowestMs.value = Math.round(v)
  })
  animateNumber(speedupValue.value, (v) => {
    displaySpeedup.value = v
  })

  if (prefersReducedMotion()) {
    barsReady.value = true
    return
  }

  const id1 = requestAnimationFrame(() => {
    const id2 = requestAnimationFrame(() => {
      barsReady.value = true
    })
    rafIds.add(id2)
  })
  rafIds.add(id1)
}

function toggleFastRows() {
  showFast.value = !showFast.value
  if (!showFast.value) {
    fastBarsReady.value = false
    return
  }
  if (prefersReducedMotion()) {
    fastBarsReady.value = true
    return
  }
  fastBarsReady.value = false
  const id1 = requestAnimationFrame(() => {
    const id2 = requestAnimationFrame(() => {
      fastBarsReady.value = true
    })
    rafIds.add(id2)
  })
  rafIds.add(id1)
}

watch(
  () => [props.open, props.analysis?.id] as const,
  ([isOpen]) => {
    showSkipped.value = false
    showFast.value = false
    linkSlowest.value = false
    if (isOpen && props.analysis) {
      startEntryAnimations()
    } else {
      cancelAnimations()
      barsReady.value = false
      fastBarsReady.value = false
    }
  },
  { immediate: true },
)

onBeforeUnmount(() => {
  cancelAnimations()
})
</script>

<template>
  <el-dialog
    v-model="visible"
    :title="t('project.scanDurationDialogTitle')"
    width="min(760px, 92vw)"
    append-to-body
    destroy-on-close
    class="fz-dialog timings-dialog"
  >
    <div v-if="analysis" class="timings-body">
      <div class="timings-summary">
        <div class="summary-meta">
          <span class="summary-time">{{ formatDate(analysis.createdAt) }}</span>
          <el-tag :type="statusTagType(analysis.status)" size="small" effect="plain">
            {{ t(`status.${analysis.status}`) }}
          </el-tag>
          <span class="muted summary-trigger">
            {{
              analysis.scope === 'changed'
                ? `${triggerLabel(analysis.trigger)}/${t('project.scopeChangedBadge')}`
                : triggerLabel(analysis.trigger)
            }}
            <template v-if="activeRows.length">
              · {{ t('project.scanDurationAnalyzerCount', { count: activeRows.length }) }}
            </template>
          </span>
        </div>

        <div class="kpi-strip">
          <div class="kpi-card">
            <span class="kpi-label">{{ t('project.scanDurationTotal') }}</span>
            <div class="kpi-val-line">
              <strong class="kpi-val mono">{{ formatDuration(displayWallMs) }}</strong>
              <span
                v-if="totalDelta && totalDelta.tone !== 'flat'"
                class="kpi-delta mono"
                :class="`tone-${totalDelta.tone}`"
              >
                {{ totalDelta.signedDiff }}
              </span>
            </div>
            <span class="kpi-sub">
              <template v-if="prevAnalysis && totalDelta">
                {{ t('project.scanDurationPrevShort', { prev: formatDuration(prevAnalysis.durationMs) }) }}
                <template v-if="totalDelta.pctText"> · {{ totalDelta.pctText }}</template>
                <template v-else> · {{ t('project.scanDurationSame') }}</template>
              </template>
              <template v-else>{{ t('project.scanDurationBaseline') }}</template>
            </span>
          </div>

          <div
            v-if="slowestRow"
            class="kpi-card kpi-card-bottleneck"
            :title="t('project.scanDurationBottleneckHint')"
            @mouseenter="linkSlowest = true"
            @mouseleave="linkSlowest = false"
          >
            <span class="kpi-label">{{ t('project.scanDurationBottleneck') }}</span>
            <div class="kpi-val-line">
              <strong class="kpi-val kpi-val-name mono">{{ slowestRow.analyzer }}</strong>
              <span class="slow-pill mono">
                {{ formatTimingMs(displaySlowestMs, slowestRow.status) }}
              </span>
            </div>
            <span class="kpi-sub">
              <template v-if="slowestRow.module">{{ slowestRow.module }} · </template>
              {{ t('project.scanDurationWallShare', { pct: slowestWallPct }) }}
            </span>
          </div>

          <div v-if="cumulativeMs > 0" class="kpi-card">
            <span class="kpi-label">{{ t('project.scanDurationConcurrency') }}</span>
            <div class="kpi-val-line">
              <template v-if="speedupValue > 0">
                <strong class="kpi-val mono">{{ displaySpeedup.toFixed(1) }}×</strong>
                <span class="kpi-delta tone-faster">{{ t('project.scanDurationParallelTag') }}</span>
              </template>
              <template v-else>
                <strong class="kpi-val mono">{{ formatDuration(cumulativeMs) }}</strong>
              </template>
            </div>
            <span class="kpi-sub">
              {{ t('project.scanDurationCumulative', { sum: formatDuration(cumulativeMs) }) }}
            </span>
          </div>
        </div>
      </div>

      <section v-if="timingRows.length" class="fz-group timings-list-box">
        <div v-if="activeRows.length" class="timings-toolbar">
          <div class="dual-legend">
            <span class="dual-sample">
              <i class="swatch-cur" />
              {{ t('project.scanDurationLegendCurrent') }}
            </span>
            <span v-if="hasPrevTimings" class="dual-sample">
              <i class="swatch-prev" />
              {{ t('project.scanDurationLegendPrev') }}
            </span>
            <span class="toolbar-hint">{{ t('project.scanDurationHoverHint') }}</span>
          </div>

          <label v-if="hasPrevTimings" class="delta-toggle">
            <input v-model="showDeltaCol" type="checkbox" />
            <span>{{ t('project.scanDurationShowDelta') }}</span>
          </label>
        </div>

        <ul v-if="primaryRows.length" class="timing-list">
          <AnalysisTimingRow
            v-for="(row, idx) in primaryRows"
            :key="row.key"
            :row="row"
            :index="idx"
            :has-prev="hasPrevTimings"
            :show-delta="showDeltaColumn"
            :ready="barsReady"
            :linked="idx === 0 && linkSlowest"
          />
        </ul>

        <div v-if="fastRows.length" class="timing-fold-wrap">
          <button
            type="button"
            class="timing-fold-toggle"
            :aria-expanded="showFast"
            @click="toggleFastRows"
          >
            <span>
              {{
                showFast
                  ? t('project.scanDurationHideFast', {
                      count: fastRows.length,
                      sum: formatDuration(fastTotalMs),
                    })
                  : t('project.scanDurationShowFast', {
                      count: fastRows.length,
                      sum: formatDuration(fastTotalMs),
                    })
              }}
            </span>
            <svg
              class="timing-fold-chevron"
              :class="{ open: showFast }"
              viewBox="0 0 16 16"
              aria-hidden="true"
            >
              <path
                d="M4 6l4 4 4-4"
                fill="none"
                stroke="currentColor"
                stroke-width="1.6"
                stroke-linecap="round"
                stroke-linejoin="round"
              />
            </svg>
          </button>

          <div class="timing-collapse" :class="{ open: showFast }">
            <div class="timing-collapse-inner">
              <ul class="timing-list timing-list-fast">
                <AnalysisTimingRow
                  v-for="(row, idx) in fastRows"
                  :key="row.key"
                  :row="row"
                  :index="idx"
                  :has-prev="hasPrevTimings"
                  :show-delta="showDeltaColumn"
                  :ready="fastBarsReady"
                />
              </ul>
            </div>
          </div>

          <div v-if="!showFast" class="fast-chips">
            <span
              v-for="row in fastRows"
              :key="row.key"
              class="fast-chip mono"
              :title="`${row.analyzer}: ${formatTimingMs(row.durationMs, row.status)}${row.delta ? ` (${row.delta.fullText})` : ''}`"
            >
              {{ row.analyzer }}
              <span class="muted">{{ formatTimingMs(row.durationMs, row.status) }}</span>
            </span>
          </div>
        </div>

        <div v-if="skippedRows.length" class="timing-fold-wrap">
          <button
            type="button"
            class="timing-fold-toggle"
            :aria-expanded="showSkipped"
            @click="showSkipped = !showSkipped"
          >
            <span>
              {{
                showSkipped
                  ? t('project.scanDurationHideSkipped', { count: skippedRows.length })
                  : t('project.scanDurationShowSkipped', { count: skippedRows.length })
              }}
            </span>
            <svg
              class="timing-fold-chevron"
              :class="{ open: showSkipped }"
              viewBox="0 0 16 16"
              aria-hidden="true"
            >
              <path
                d="M4 6l4 4 4-4"
                fill="none"
                stroke="currentColor"
                stroke-width="1.6"
                stroke-linecap="round"
                stroke-linejoin="round"
              />
            </svg>
          </button>

          <div class="timing-collapse" :class="{ open: showSkipped }">
            <div class="timing-collapse-inner">
              <ul class="timing-list timing-list-skipped">
                <li v-for="row in skippedRows" :key="row.key" class="timing-row-skipped">
                  <div class="skipped-name">
                    <span class="mono skipped-analyzer">{{ row.analyzer }}</span>
                    <span v-if="row.module" class="skipped-module mono">{{ row.module }}</span>
                    <span class="skipped-badge">{{ t('project.scanDurationStatusSkipped') }}</span>
                  </div>
                  <span class="mono muted skipped-dur">
                    {{ formatTimingMs(row.durationMs, row.status) }}
                  </span>
                </li>
              </ul>
            </div>
          </div>
        </div>
      </section>

      <el-empty v-else :description="t('project.scanDurationEmpty')" />
    </div>
  </el-dialog>
</template>

<style scoped>
.timings-body {
  display: flex;
  flex-direction: column;
  gap: var(--s-md);
}

.timings-summary {
  display: flex;
  flex-direction: column;
  gap: 12px;
  padding: 13px 15px;
  border: 1px solid var(--border);
  border-radius: var(--r-md);
  background: var(--bg-sunken);
}

.summary-meta {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px;
}

.summary-time {
  font-size: 13px;
  font-weight: 600;
  color: var(--text);
}

.summary-trigger {
  font-size: 12px;
}

.kpi-strip {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 10px;
}

.kpi-card {
  padding: 10px 13px;
  border: 1px solid var(--border);
  border-radius: 10px;
  background: var(--surface);
  display: flex;
  flex-direction: column;
  gap: 3px;
  opacity: 0;
  transform: translateY(8px);
  animation: kpiFadeUp 0.42s var(--ease-out) forwards;
  transition:
    border-color 0.2s var(--ease-out),
    box-shadow 0.2s var(--ease-out);
}

.kpi-card:nth-child(1) {
  animation-delay: 20ms;
}

.kpi-card:nth-child(2) {
  animation-delay: 75ms;
}

.kpi-card:nth-child(3) {
  animation-delay: 130ms;
}

.kpi-card:hover {
  border-color: var(--line-strong);
  box-shadow: var(--shadow-sm);
}

.kpi-card-bottleneck {
  cursor: pointer;
}

@keyframes kpiFadeUp {
  from {
    opacity: 0;
    transform: translateY(8px);
  }
  to {
    opacity: 1;
    transform: translateY(0);
  }
}

.kpi-label {
  font-size: 11px;
  color: var(--text-muted);
}

.kpi-val-line {
  display: flex;
  align-items: baseline;
  gap: 7px;
  flex-wrap: wrap;
}

.kpi-val {
  font-size: 17px;
  font-weight: 700;
  letter-spacing: -0.3px;
  color: var(--text);
  font-variant-numeric: tabular-nums;
}

.kpi-val-name {
  font-size: 15px;
}

.kpi-delta {
  font-size: 11.5px;
  font-weight: 600;
  font-variant-numeric: tabular-nums;
}

.tone-faster {
  color: var(--sev-ok);
}

.tone-slower {
  color: var(--sev-critical);
}

.slow-pill {
  font-size: 10.5px;
  font-weight: 600;
  padding: 1px 6px;
  border-radius: var(--r-pill);
  background: var(--sev-warning-bg);
  color: var(--sev-warning);
}

.kpi-sub {
  font-size: 11.5px;
  color: var(--text-muted);
}

.timings-list-box {
  max-height: 54vh;
  overflow-y: auto;
  display: flex;
  flex-direction: column;
  gap: var(--s-xs);
}

.timings-toolbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 10px;
  padding: 0 8px 8px;
  border-bottom: 1px solid var(--border);
}

.dual-legend {
  display: inline-flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 12px;
  font-size: 11.5px;
  color: var(--text-muted);
}

.dual-sample {
  display: inline-flex;
  align-items: center;
  gap: 5px;
}

.swatch-cur,
.swatch-prev {
  display: inline-block;
  width: 14px;
  height: 4px;
  border-radius: var(--r-pill);
}

.swatch-cur {
  background: var(--text);
}

.swatch-prev {
  background: var(--text-soft);
  opacity: 0.45;
}

.toolbar-hint {
  font-size: 11px;
  color: var(--text-soft);
}

.delta-toggle {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  font-size: 11.5px;
  color: var(--text-muted);
  cursor: pointer;
  user-select: none;
}

.timing-list {
  list-style: none;
  margin: 0;
  padding: 0;
  display: flex;
  flex-direction: column;
  gap: 2px;
}

/* 列表悬停聚焦：非当前行轨道与差值轻微退让 */
.timing-list:hover :deep(.timing-row:not(:hover) .timing-cur-fill),
.timing-list:hover :deep(.timing-row:not(:hover) .timing-prev-fill) {
  opacity: 0.48;
}

.timing-list:hover :deep(.timing-row:not(:hover) .timing-delta) {
  opacity: 0.55;
}

.timing-fold-wrap {
  padding-top: 8px;
  border-top: 1px solid var(--border);
}

.timing-fold-toggle {
  width: 100%;
  display: inline-flex;
  align-items: center;
  justify-content: space-between;
  gap: 6px;
  border: 0;
  background: transparent;
  color: var(--text-muted);
  font: inherit;
  font-size: 12px;
  padding: 4px 6px;
  border-radius: var(--r-sm);
  cursor: pointer;
  transition:
    color 0.16s var(--ease-out),
    background 0.16s var(--ease-out);
}

.timing-fold-toggle:hover {
  color: var(--text);
  background: var(--bg-sunken);
}

.timing-fold-chevron {
  width: 14px;
  height: 14px;
  flex-shrink: 0;
  transition: transform 0.2s var(--ease-out);
}

.timing-fold-chevron.open {
  transform: rotate(180deg);
}

.timing-collapse {
  display: grid;
  grid-template-rows: 0fr;
  transition: grid-template-rows 0.26s var(--ease-out);
}

.timing-collapse.open {
  grid-template-rows: 1fr;
}

.timing-collapse-inner {
  overflow: hidden;
}

.timing-list-fast {
  padding-top: 6px;
}

.timing-list-skipped {
  padding-top: 8px;
  opacity: 0.78;
}

.timing-row-skipped {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 4px 8px;
}

.skipped-name {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}

.skipped-analyzer {
  font-size: 12.5px;
  font-weight: 600;
  color: var(--text);
}

.skipped-module {
  font-size: 10.5px;
  padding: 0 6px;
  border-radius: var(--r-pill);
  background: var(--surface-card);
  color: var(--text-muted);
}

.skipped-badge {
  font-size: 10.5px;
  font-weight: 600;
  padding: 1px 6px;
  border-radius: var(--r-pill);
  background: var(--surface-strong);
  color: var(--text-muted);
}

.skipped-dur {
  font-size: 12px;
}

.fast-chips {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  padding: 6px 4px 2px;
}

.fast-chip {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 3px 9px;
  border-radius: 8px;
  background: var(--bg-sunken);
  border: 1px solid var(--border);
  font-size: 11.5px;
  color: var(--text-body);
  cursor: default;
  transition:
    transform 0.16s var(--ease-out),
    border-color 0.16s var(--ease-out),
    background 0.16s var(--ease-out);
}

.fast-chip:hover {
  transform: translateY(-1px);
  border-color: var(--line-strong);
  background: var(--surface);
}

@media (max-width: 640px) {
  .kpi-strip {
    grid-template-columns: 1fr;
  }
}

@media (prefers-reduced-motion: reduce) {
  .kpi-card,
  .timing-collapse {
    animation: none;
    transition: none;
    opacity: 1;
    transform: none;
  }
}
</style>
