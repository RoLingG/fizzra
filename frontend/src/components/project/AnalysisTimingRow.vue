<script setup lang="ts">
// 单个分析器耗时双轨行（含悬停完整详情浮层）
import { useI18n } from 'vue-i18n'

import { formatDuration } from '@/api/format'
import type { AnalyzerTiming } from '@/api/types'

export interface TimingDeltaInfo {
  shortText: string
  fullText: string
  signedDiff: string
  pctText: string
  tone: 'faster' | 'slower' | 'flat' | 'new'
  cleanTone: 'faster' | 'slower' | 'flat' | 'new'
  major: boolean
}

export interface TimingRowItem {
  key: string
  analyzer: string
  module: string
  durationMs: number
  prevDurationMs: number | null
  issues: number
  status: AnalyzerTiming['status']
  barPercent: number
  prevBarPercent: number
  overrunPercent: number
  sharePercent: string
  delta: TimingDeltaInfo | null
  isSlowest: boolean
}

defineProps<{
  row: TimingRowItem
  index: number
  hasPrev: boolean
  showDelta: boolean
  ready: boolean
  linked?: boolean
}>()

const { t } = useI18n()

function formatTimingMs(ms: number, status: AnalyzerTiming['status']): string {
  if (status === 'skipped' && ms <= 0) return t('common.none')
  if (ms < 1) return '<1ms'
  return formatDuration(ms)
}
</script>

<template>
  <li>
    <el-tooltip placement="top" :show-after="120" :hide-after="0">
      <template #content>
        <div class="fz-timing-tip">
          <div class="fz-timing-tip-head">
            <span class="mono">{{ row.analyzer }}</span>
            <span v-if="row.module" class="fz-timing-tip-mod mono">{{ row.module }}</span>
          </div>
          <div class="fz-timing-tip-grid">
            <span>{{ t('project.scanDurationTipCurrent') }}</span>
            <strong class="mono">{{ formatTimingMs(row.durationMs, row.status) }}</strong>
            <template v-if="row.prevDurationMs !== null">
              <span>{{ t('project.scanDurationTipPrev') }}</span>
              <strong class="mono">{{ formatDuration(row.prevDurationMs) }}</strong>
            </template>
            <template v-if="row.delta">
              <span>{{ t('project.scanDurationTipDelta') }}</span>
              <strong class="mono">{{ row.delta.fullText }}</strong>
            </template>
            <span>{{ t('project.scanDurationTipShare') }}</span>
            <strong class="mono">{{ row.sharePercent }}%</strong>
            <span>{{ t('project.scanDurationTipIssues') }}</span>
            <strong class="mono">{{ row.issues }}</strong>
          </div>
        </div>
      </template>

      <div
        class="timing-row"
        :class="{
          'no-delta': !showDelta,
          'is-linked': linked,
          'is-ready': ready,
        }"
        :style="{ '--row-i': index }"
      >
        <div class="timing-name">
          <span class="mono timing-analyzer">{{ row.analyzer }}</span>
          <span v-if="row.module" class="timing-module mono">{{ row.module }}</span>
          <span v-if="row.isSlowest" class="timing-badge timing-badge-slow">
            {{ t('project.scanDurationSlowest') }}
          </span>
          <span v-if="row.status === 'failed'" class="timing-badge timing-badge-failed">
            {{ t('project.scanDurationStatusFailed') }}
          </span>
          <span
            v-if="row.issues > 0"
            class="timing-issue-dot mono"
            :title="t('project.scanDurationIssues', { count: row.issues })"
          >
            {{ row.issues }}
          </span>
        </div>

        <div class="timing-tracks" aria-hidden="true">
          <span
            v-if="hasPrev && row.prevBarPercent > 0"
            class="timing-prev-marker"
            :style="{ left: `${row.prevBarPercent}%` }"
          />
          <div class="timing-cur-track">
            <div
              class="timing-cur-fill"
              :class="[`timing-bar-${row.status}`, { 'is-slowest': row.isSlowest }]"
              :style="{ '--target-cur': `${row.barPercent}%` }"
            >
              <span
                v-if="row.overrunPercent > 0"
                class="timing-overrun"
                :style="{ width: `${row.overrunPercent}%` }"
              />
            </div>
          </div>
          <div v-if="hasPrev" class="timing-prev-track">
            <div
              class="timing-prev-fill"
              :style="{ '--target-prev': `${row.prevBarPercent}%` }"
            />
          </div>
        </div>

        <span class="timing-duration mono">
          {{ formatTimingMs(row.durationMs, row.status) }}
        </span>

        <span
          class="timing-delta mono"
          :class="[row.delta ? `tone-${row.delta.cleanTone}` : 'tone-flat', { 'is-major': row.delta?.major }]"
        >
          {{ row.delta ? row.delta.shortText : '' }}
        </span>
      </div>
    </el-tooltip>
  </li>
</template>

<style scoped>
.timing-row {
  display: grid;
  grid-template-columns: minmax(148px, 178px) minmax(80px, 1fr) 66px 64px;
  align-items: center;
  gap: 12px;
  padding: 7px 8px;
  border-radius: 9px;
  opacity: 0;
  transform: translateY(5px);
  animation: timingRowIn 0.36s var(--ease-out) forwards;
  animation-delay: calc(var(--row-i, 0) * 28ms + 60ms);
  transition:
    background 0.16s var(--ease-out),
    box-shadow 0.18s var(--ease-out);
}

.timing-row.no-delta {
  grid-template-columns: minmax(148px, 178px) minmax(80px, 1fr) 66px 0px;
}

.timing-row:hover {
  background: var(--bg-sunken);
}

.timing-row.is-linked {
  background: var(--surface-card);
}

@keyframes timingRowIn {
  from {
    opacity: 0;
    transform: translateY(5px);
  }
  to {
    opacity: 1;
    transform: translateY(0);
  }
}

.timing-name {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
}

.timing-analyzer {
  font-size: 12.5px;
  font-weight: 600;
  color: var(--text);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.timing-module {
  font-size: 10.5px;
  padding: 0 6px;
  border-radius: var(--r-pill);
  background: var(--surface-card);
  color: var(--text-muted);
  flex-shrink: 0;
}

.timing-badge {
  font-size: 10.5px;
  font-weight: 600;
  padding: 1px 6px;
  border-radius: var(--r-pill);
  flex-shrink: 0;
}

.timing-badge-slow {
  background: var(--sev-warning-bg);
  color: var(--sev-warning);
}

.timing-badge-failed {
  background: var(--sev-critical-bg);
  color: var(--sev-critical);
}

.timing-issue-dot {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-width: 17px;
  height: 17px;
  padding: 0 5px;
  border-radius: var(--r-pill);
  font-size: 10px;
  font-weight: 600;
  background: var(--surface-card);
  color: var(--text-muted);
  margin-left: auto;
  flex-shrink: 0;
}

.timing-tracks {
  display: flex;
  flex-direction: column;
  gap: 4px;
  position: relative;
  padding: 2px 0;
}

.timing-prev-marker {
  position: absolute;
  top: 0;
  bottom: 0;
  width: 1.5px;
  border-radius: 1px;
  background: var(--text-soft);
  opacity: 0;
  transform: scaleY(0.5);
  transition:
    opacity 0.18s var(--ease-out),
    transform 0.2s var(--ease-out);
  pointer-events: none;
  z-index: 2;
}

.timing-cur-track {
  height: 6px;
  border-radius: var(--r-pill);
  background: var(--surface-card);
  overflow: hidden;
  position: relative;
  transition: height 0.18s var(--ease-out);
}

.timing-cur-fill {
  height: 100%;
  width: 0;
  border-radius: var(--r-pill);
  background: var(--text);
  position: relative;
  overflow: hidden;
  transition:
    width 0.56s var(--ease-out),
    opacity 0.18s var(--ease-out);
  transition-delay: calc(var(--row-i, 0) * 28ms + 90ms), 0ms;
}

.timing-cur-fill.is-slowest {
  background: var(--sev-warning);
}

.timing-bar-failed {
  background: var(--sev-critical);
}

.timing-cur-fill::after {
  content: '';
  position: absolute;
  inset: 0;
  background: linear-gradient(90deg, transparent 0%, rgba(255, 255, 255, 0.28) 50%, transparent 100%);
  transform: translateX(-100%);
}

.timing-prev-track {
  height: 3px;
  border-radius: var(--r-pill);
  overflow: hidden;
}

.timing-prev-fill {
  height: 100%;
  width: 0;
  border-radius: var(--r-pill);
  background: var(--text-soft);
  opacity: 0.45;
  transition:
    width 0.46s var(--ease-out),
    opacity 0.18s var(--ease-out);
  transition-delay: calc(var(--row-i, 0) * 24ms + 40ms), 0ms;
}

.timing-row.is-ready .timing-cur-fill {
  width: var(--target-cur, 0%);
}

.timing-row.is-ready .timing-prev-fill {
  width: var(--target-prev, 0%);
}

.timing-row.is-ready .timing-cur-fill.is-slowest::after {
  animation: slowestShimmer 0.75s var(--ease-out) 0.45s 1;
}

@keyframes slowestShimmer {
  from {
    transform: translateX(-100%);
  }
  to {
    transform: translateX(120%);
  }
}

.timing-overrun {
  position: absolute;
  top: 0;
  bottom: 0;
  right: 0;
  background: color-mix(in srgb, var(--sev-critical) 42%, transparent);
  opacity: 0;
  transition: opacity 0.22s var(--ease-out);
  pointer-events: none;
}

.timing-duration {
  font-size: 12.5px;
  font-weight: 600;
  color: var(--text);
  text-align: right;
  white-space: nowrap;
  font-variant-numeric: tabular-nums;
}

.timing-delta {
  font-size: 12px;
  font-weight: 500;
  text-align: right;
  white-space: nowrap;
  font-variant-numeric: tabular-nums;
  transition:
    opacity 0.2s var(--ease-out),
    transform 0.2s var(--ease-out);
}

.timing-delta.is-major {
  font-weight: 600;
}

.timing-row.no-delta .timing-delta {
  opacity: 0;
  transform: translateX(6px);
  overflow: hidden;
  pointer-events: none;
}

.timing-row:hover .timing-cur-track {
  height: 7px;
}

.timing-row:hover .timing-prev-marker,
.timing-row.is-linked .timing-prev-marker {
  opacity: 0.7;
  transform: scaleY(1);
}

.timing-row:hover .timing-overrun,
.timing-row.is-linked .timing-overrun {
  opacity: 1;
}

.tone-faster {
  color: var(--sev-ok);
}

.tone-slower {
  color: var(--sev-critical);
}

.tone-flat,
.tone-new {
  color: var(--text-soft);
}

@media (max-width: 640px) {
  .timing-row,
  .timing-row.no-delta {
    grid-template-columns: 1fr auto;
    gap: 6px 10px;
  }

  .timing-tracks {
    grid-column: 1 / -1;
    order: 3;
  }

  .timing-delta {
    display: none;
  }
}

@media (prefers-reduced-motion: reduce) {
  .timing-row,
  .timing-cur-fill,
  .timing-prev-fill {
    animation: none;
    transition: none;
    opacity: 1;
    transform: none;
  }

  .timing-cur-fill {
    width: var(--target-cur, 0%);
  }

  .timing-prev-fill {
    width: var(--target-prev, 0%);
  }
}
</style>

<style>
/* el-tooltip 内容挂载于 body，需非 scoped 样式保证两列对齐 */
.fz-timing-tip {
  min-width: 196px;
  font-size: 12px;
}

.fz-timing-tip-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  font-weight: 600;
  margin-bottom: 6px;
}

.fz-timing-tip-mod {
  font-size: 10.5px;
  opacity: 0.75;
}

.fz-timing-tip-grid {
  display: grid;
  grid-template-columns: auto 1fr;
  gap: 3px 14px;
  font-size: 11.5px;
}

.fz-timing-tip-grid strong {
  text-align: right;
  font-weight: 600;
}
</style>
