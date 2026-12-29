<script setup lang="ts">
// 历史单次扫描的分析器耗时明细弹窗
// 按耗时降序呈现各分析器耗时条、占比、较上次增减与并发加速比
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'

import type { Analysis, AnalyzerTiming } from '@/api/types'
import { formatDuration, statusTagType } from '@/api/format'
import { useFormat } from '@/composables/useFormat'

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

watch(
  () => props.analysis?.id,
  () => {
    showSkipped.value = false
  },
)

interface DurationDelta {
  text: string
  tone: 'faster' | 'slower' | 'flat' | 'new'
}

function buildDelta(curMs: number, prevMs: number): DurationDelta | null {
  if (prevMs <= 0) return null
  const diff = curMs - prevMs
  const abs = Math.abs(diff)
  const pct = Math.round((abs / prevMs) * 100)
  if (abs < 200 || pct < 5) {
    return { text: t('project.scanDurationSame'), tone: 'flat' }
  }
  const sign = diff > 0 ? '+' : '-'
  return {
    text: `${sign}${formatDuration(abs)} (${sign}${pct}%)`,
    tone: diff > 0 ? 'slower' : 'faster',
  }
}

function formatTimingMs(ms: number, status: AnalyzerTiming['status']): string {
  if (status === 'skipped' && ms <= 0) return t('common.none')
  if (ms < 1) return '<1ms'
  return formatDuration(ms)
}

interface TimingRow {
  key: string
  analyzer: string
  module: string
  durationMs: number
  issues: number
  status: AnalyzerTiming['status']
  barPercent: number
  delta: DurationDelta | null
  isSlowest: boolean
}

const totalDelta = computed<DurationDelta | null>(() => {
  if (!props.analysis || !props.prevAnalysis) return null
  return buildDelta(props.analysis.durationMs, props.prevAnalysis.durationMs)
})

const timingRows = computed<TimingRow[]>(() => {
  const list = props.analysis?.analyzerTimings ?? []
  if (list.length === 0) return []

  const prevList = props.prevAnalysis?.analyzerTimings ?? []
  const hasPrev = prevList.length > 0
  const prevMap = new Map<string, AnalyzerTiming>()
  for (const item of prevList) {
    prevMap.set(`${item.analyzer}\0${item.module ?? ''}`, item)
  }

  const active = list.filter((item) => item.status !== 'skipped')
  const maxMs = active.reduce((acc, item) => (item.durationMs > acc ? item.durationMs : acc), 0)
  const wallMs = props.analysis?.durationMs ?? 0

  return list.map((item, idx) => {
    const mod = item.module ?? ''
    const key = `${item.analyzer}\0${mod}`
    const prev = prevMap.get(key)
    let delta: DurationDelta | null = null
    if (hasPrev) {
      if (prev) {
        delta = buildDelta(item.durationMs, prev.durationMs)
      } else if (item.status !== 'skipped') {
        delta = { text: t('project.scanDurationNew'), tone: 'new' }
      }
    }
    const barPercent =
      maxMs > 0 && item.durationMs > 0
        ? Math.min(100, Math.max(2, Math.round((item.durationMs / maxMs) * 100)))
        : 0
    const isSlowest =
      idx === 0 &&
      item.status !== 'skipped' &&
      active.length >= 2 &&
      wallMs > 0 &&
      item.durationMs >= wallMs * 0.35

    return {
      key,
      analyzer: item.analyzer,
      module: mod,
      durationMs: item.durationMs,
      issues: item.issues,
      status: item.status,
      barPercent,
      delta,
      isSlowest,
    }
  })
})

const activeRows = computed(() => timingRows.value.filter((row) => row.status !== 'skipped'))
const skippedRows = computed(() => timingRows.value.filter((row) => row.status === 'skipped'))

const cumulativeMs = computed(() =>
  activeRows.value.reduce((sum, row) => sum + Math.max(0, row.durationMs), 0),
)

const speedupRatio = computed(() => {
  const wall = props.analysis?.durationMs ?? 0
  if (wall <= 0 || cumulativeMs.value <= wall * 1.15) return ''
  return (cumulativeMs.value / wall).toFixed(1)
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
          </span>
        </div>

        <div class="summary-metrics">
          <div class="summary-metric">
            <span class="summary-metric-label">{{ t('project.scanDurationTotal') }}</span>
            <strong class="summary-metric-val mono">{{ formatDuration(analysis.durationMs) }}</strong>
            <span
              v-if="totalDelta"
              class="delta-pill"
              :class="`delta-${totalDelta.tone}`"
              :title="
                prevAnalysis
                  ? t('project.scanDurationDeltaHint', { prev: formatDuration(prevAnalysis.durationMs) })
                  : undefined
              "
            >
              {{ totalDelta.text }}
            </span>
          </div>

          <div v-if="cumulativeMs > 0" class="summary-metric">
            <span class="summary-metric-label">{{ t('project.scanDurationSum') }}</span>
            <span class="mono summary-metric-sub">{{ formatDuration(cumulativeMs) }}</span>
            <span v-if="speedupRatio" class="speedup-pill mono">
              {{ t('project.scanDurationSpeedup', { ratio: speedupRatio }) }}
            </span>
          </div>
        </div>
      </div>

      <section v-if="timingRows.length" class="fz-group timings-list-box">
        <ul v-if="activeRows.length" class="timing-list">
          <li v-for="row in activeRows" :key="row.key" class="timing-row">
            <div class="timing-name">
              <span class="mono timing-analyzer">{{ row.analyzer }}</span>
              <span v-if="row.module" class="timing-module mono">{{ row.module }}</span>
              <span v-if="row.isSlowest" class="timing-badge timing-badge-slow">
                {{ t('project.scanDurationSlowest') }}
              </span>
              <span v-if="row.status === 'failed'" class="timing-badge timing-badge-failed">
                {{ t('project.scanDurationStatusFailed') }}
              </span>
            </div>

            <div class="timing-bar-track" aria-hidden="true">
              <div
                class="timing-bar-fill"
                :class="[`timing-bar-${row.status}`, { 'is-slowest': row.isSlowest }]"
                :style="{ width: `${row.barPercent}%` }"
              />
            </div>

            <div class="timing-meta">
              <span class="timing-duration mono">
                {{ formatTimingMs(row.durationMs, row.status) }}
              </span>
              <span
                v-if="row.delta"
                class="delta-pill delta-compact mono"
                :class="`delta-${row.delta.tone}`"
              >
                {{ row.delta.text }}
              </span>
              <span v-if="row.issues > 0" class="timing-issues muted">
                {{ t('project.scanDurationIssues', { count: row.issues }) }}
              </span>
            </div>
          </li>
        </ul>

        <div v-if="skippedRows.length" class="timing-skipped-wrap">
          <button
            type="button"
            class="timing-skipped-toggle"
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
              class="timing-skipped-chevron"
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

          <div class="timing-skipped-collapse" :class="{ open: showSkipped }">
            <div class="timing-skipped-inner">
              <ul class="timing-list timing-list-skipped">
                <li v-for="row in skippedRows" :key="row.key" class="timing-row">
                  <div class="timing-name">
                    <span class="mono timing-analyzer">{{ row.analyzer }}</span>
                    <span v-if="row.module" class="timing-module mono">{{ row.module }}</span>
                    <span class="timing-badge timing-badge-skipped">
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
                      {{ formatTimingMs(row.durationMs, row.status) }}
                    </span>
                  </div>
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
  gap: 10px;
  padding: 12px 14px;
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

.summary-metrics {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 8px 16px;
}

.summary-metric {
  display: inline-flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px;
}

.summary-metric-label {
  font-size: 12px;
  color: var(--text-muted);
}

.summary-metric-val {
  font-size: 17px;
  font-weight: 700;
  color: var(--text);
}

.summary-metric-sub {
  font-size: 13px;
  font-weight: 600;
  color: var(--text);
}

.speedup-pill {
  padding: 1px 8px;
  border-radius: var(--r-pill);
  font-size: 11px;
  font-weight: 600;
  background: var(--sev-ok-bg);
  color: var(--sev-ok);
}

.timings-list-box {
  max-height: 54vh;
  overflow-y: auto;
  display: flex;
  flex-direction: column;
  gap: var(--s-sm);
}

.timing-list {
  list-style: none;
  margin: 0;
  padding: 0;
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.timing-row {
  display: grid;
  grid-template-columns: minmax(140px, 190px) minmax(80px, 1fr) auto;
  align-items: center;
  gap: 12px;
}

.timing-name {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
  flex-wrap: wrap;
}

.timing-analyzer {
  font-size: 12.5px;
  font-weight: 600;
  color: var(--text);
}

.timing-module {
  font-size: 11px;
  padding: 0 6px;
  border-radius: var(--r-pill);
  background: var(--surface-card);
  color: var(--text-muted);
}

.timing-badge {
  font-size: 10.5px;
  font-weight: 600;
  padding: 1px 6px;
  border-radius: var(--r-pill);
}

.timing-badge-slow {
  background: var(--sev-warning-bg);
  color: var(--sev-warning);
}

.timing-badge-failed {
  background: var(--sev-critical-bg);
  color: var(--sev-critical);
}

.timing-badge-skipped {
  background: var(--surface-strong);
  color: var(--text-muted);
}

.timing-bar-track {
  height: 7px;
  border-radius: var(--r-pill);
  background: var(--surface-card);
  overflow: hidden;
}

.timing-bar-fill {
  height: 100%;
  border-radius: var(--r-pill);
  background: var(--text);
  transition: width 0.25s var(--ease-out);
}

.timing-bar-fill.is-slowest {
  background: var(--sev-warning);
}

.timing-bar-failed {
  background: var(--sev-critical);
}

.timing-bar-skipped {
  background: var(--text-soft);
  opacity: 0.55;
}

.timing-meta {
  display: inline-flex;
  align-items: center;
  justify-content: flex-end;
  gap: 8px;
  white-space: nowrap;
}

.timing-duration {
  font-size: 12.5px;
  font-weight: 600;
  color: var(--text);
  min-width: 56px;
  text-align: right;
}

.timing-issues {
  font-size: 11.5px;
}

.delta-pill {
  display: inline-flex;
  align-items: center;
  padding: 1px 7px;
  border-radius: var(--r-pill);
  font-size: 11px;
  font-weight: 600;
}

.delta-compact {
  font-size: 10.5px;
  padding: 1px 6px;
}

.delta-faster {
  background: var(--sev-ok-bg);
  color: var(--sev-ok);
}

.delta-slower {
  background: var(--sev-critical-bg);
  color: var(--sev-critical);
}

.delta-flat,
.delta-new {
  background: var(--surface-strong);
  color: var(--text-muted);
}

.timing-skipped-wrap {
  padding-top: 8px;
  border-top: 1px solid var(--border);
}

.timing-skipped-toggle {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  border: 0;
  background: transparent;
  color: var(--text-muted);
  font: inherit;
  font-size: 12px;
  padding: 2px 4px;
  border-radius: var(--r-sm);
  cursor: pointer;
  transition: color 0.16s var(--ease-out);
}

.timing-skipped-toggle:hover {
  color: var(--text);
}

.timing-skipped-chevron {
  width: 14px;
  height: 14px;
  transition: transform 0.2s var(--ease-out);
}

.timing-skipped-chevron.open {
  transform: rotate(180deg);
}

.timing-skipped-collapse {
  display: grid;
  grid-template-rows: 0fr;
  transition: grid-template-rows 0.22s var(--ease-out);
}

.timing-skipped-collapse.open {
  grid-template-rows: 1fr;
}

.timing-skipped-inner {
  overflow: hidden;
}

.timing-list-skipped {
  padding-top: 10px;
  opacity: 0.78;
}

@media (max-width: 600px) {
  .timing-row {
    grid-template-columns: 1fr auto;
    gap: 6px 10px;
  }

  .timing-bar-track {
    grid-column: 1 / -1;
    order: 3;
  }
}
</style>
