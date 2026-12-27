<script setup lang="ts">
// 项目度量标签页：代码规模构成、复杂度/重复度/覆盖率、大文件、高复杂/过长函数及重复代码块
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'

import type { Metrics } from '@/api/types'
import { formatPercent } from '@/api/format'
import CodeBlock from '@/components/CodeBlock.vue'

const props = defineProps<{
  metrics: Metrics | null
}>()

const { t } = useI18n()

/** 界面只列前 8 个重复块，这里算出没显示的部分，含后端在 20 条处的截断 */
const DUPLICATE_SHOWN = 8

/** 检出的重复块总数，优先用后端给的完整计数 */
const duplicateTotal = computed(() => {
  const m = props.metrics
  if (!m) return 0
  return m.duplicateBlockTotal ?? m.duplicateBlocks?.length ?? 0
})

const hiddenDuplicateCount = computed(() => Math.max(0, duplicateTotal.value - DUPLICATE_SHOWN))

/** 复杂度最高的函数 */
const complexFunctions = computed(() => props.metrics?.complexFunctions ?? [])
const longFunctions = computed(() => props.metrics?.longFunctions ?? [])

/** 最大的文件 */
const largestFiles = computed(() => props.metrics?.largestFiles ?? [])

/** 代码、注释、空行在总行数中的百分比，用于规模卡片的比例条 */
const mixPercent = computed(() => {
  const m = props.metrics
  const total = m ? m.lines : 0
  if (!m || total <= 0) {
    return { code: 0, comment: 0, blank: 0 }
  }
  const code = (m.codeLines / total) * 100
  const comment = (m.commentLines / total) * 100
  return { code, comment, blank: Math.max(0, 100 - code - comment) }
})

/** 把数值换算成进度条宽度，超出上限时截到 100 */
function meterWidth(value: number, max: number): number {
  if (!max || value <= 0) {
    return 0
  }
  return Math.min(100, (value / max) * 100)
}
</script>

<template>
  <div v-if="!metrics || !metrics.files" data-tab="metrics" v-reveal>
    <el-empty :description="t('project.noMetrics')" />
  </div>
  <div v-else data-tab="metrics" class="overview" v-reveal>
    <section class="card panel stagger-item" :style="{ '--i': 0 }">
      <h3 class="section-title">{{ t('project.size') }}</h3>
      <div class="metric-lead">
        <div class="metric-lead-main">
          <strong>{{ metrics.codeLines.toLocaleString() }}</strong>
          <span>{{ t('project.mCodeLines') }}</span>
        </div>
        <div class="metric-lead-side">
          <div>
            <strong>{{ metrics.files.toLocaleString() }}</strong>
            <span>{{ t('project.mFiles') }}</span>
          </div>
          <div>
            <strong>{{ metrics.functions.toLocaleString() }}</strong>
            <span>{{ t('project.mFunctions') }}</span>
          </div>
        </div>
      </div>

      <!-- 代码、注释、空行三段占比，用一条横向比例条呈现总量构成 -->
      <div class="line-mix">
        <div class="line-mix-bar" role="img" :aria-label="t('project.mTotalLines')">
          <span class="mix-code" :style="{ width: mixPercent.code + '%' }" />
          <span class="mix-comment" :style="{ width: mixPercent.comment + '%' }" />
          <span class="mix-blank" :style="{ width: mixPercent.blank + '%' }" />
        </div>
        <ul class="line-mix-legend">
          <li>
            <i class="dot dot-code" />
            {{ t('project.mCodeLines') }}
            <strong>{{ metrics.codeLines.toLocaleString() }}</strong>
          </li>
          <li>
            <i class="dot dot-comment" />
            {{ t('project.mCommentLines') }}
            <strong>{{ metrics.commentLines.toLocaleString() }}</strong>
          </li>
          <li>
            <i class="dot dot-blank" />
            {{ t('project.mBlankLines') }}
            <strong>{{ metrics.blankLines.toLocaleString() }}</strong>
          </li>
        </ul>
      </div>

      <div class="metric-foot">
        <dl class="kv compact">
          <dt>{{ t('project.mTotalLines') }}</dt>
          <dd>{{ metrics.lines.toLocaleString() }}</dd>
          <dt>{{ t('project.mTestFiles') }}</dt>
          <dd>{{ metrics.testFiles.toLocaleString() }}</dd>
          <dt>{{ t('project.mTestFunctions') }}</dt>
          <dd>{{ metrics.testFunctions.toLocaleString() }}</dd>
        </dl>
      </div>
    </section>

    <section class="card panel stagger-item" :style="{ '--i': 1 }">
      <h3 class="section-title">{{ t('project.mComplexity') }}</h3>
      <div class="metric-lead">
        <div class="metric-lead-main">
          <strong>{{ metrics.avgComplexity.toFixed(1) }}</strong>
          <span>{{ t('project.mAverage') }}</span>
        </div>
        <div class="metric-lead-side">
          <div>
            <strong>{{ metrics.maxComplexity }}</strong>
            <span>{{ t('project.mWorst') }}</span>
          </div>
          <div>
            <strong>{{ formatPercent(metrics.duplication) }}</strong>
            <span>{{ t('project.mDuplication') }}</span>
          </div>
        </div>
      </div>

      <!-- 重复度按 25% 的天花板画条，与评分的可维护性维度同一口径 -->
      <div class="meter-row">
        <span class="meter-label">{{ t('project.mDuplication') }}</span>
        <span class="meter-track">
          <span
            class="meter-fill"
            :class="metrics.duplication > 10 ? 'is-warn' : ''"
            :style="{ width: meterWidth(metrics.duplication, 25) + '%' }"
          />
        </span>
        <span class="meter-value">{{ formatPercent(metrics.duplication) }}</span>
      </div>

      <div class="meter-row">
        <span class="meter-label">{{ t('project.mCoverage') }}</span>
        <span class="meter-track">
          <span
            class="meter-fill"
            :class="metrics.coverage > 0 ? 'is-ok' : ''"
            :style="{ width: meterWidth(metrics.coverage, 100) + '%' }"
          />
        </span>
        <span class="meter-value">
          {{ metrics.coverage ? formatPercent(metrics.coverage) : t('quality.notMeasured') }}
        </span>
      </div>

      <p v-if="!metrics.coverage" class="muted sub">{{ t('project.coverageNote') }}</p>
    </section>

    <section v-if="largestFiles.length" class="card panel wide stagger-item" :style="{ '--i': 2 }">
      <h3 class="section-title">{{ t('project.largestFiles') }}</h3>
      <p class="muted sub">{{ t('project.largestFilesSub') }}</p>
      <table class="breakdown">
        <thead>
          <tr>
            <th>{{ t('project.colFile') }}</th>
            <th>{{ t('project.colLines') }}</th>
            <th>{{ t('project.colCode') }}</th>
            <th>{{ t('project.colKind') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="f in largestFiles" :key="f.file">
            <td class="mono">{{ f.file }}</td>
            <td>{{ f.lines.toLocaleString() }}</td>
            <td>{{ f.code.toLocaleString() }}</td>
            <td>
              <el-tag v-if="f.isTest" size="small" effect="plain">
                {{ t('project.kindTest') }}
              </el-tag>
              <span v-else class="muted">{{ t('project.kindSource') }}</span>
            </td>
          </tr>
        </tbody>
      </table>
    </section>

    <section v-if="complexFunctions.length" class="card panel wide stagger-item" :style="{ '--i': 3 }">
      <h3 class="section-title">{{ t('project.mostComplex') }}</h3>
      <table class="breakdown">
        <thead>
          <tr>
            <th>{{ t('project.colFunction') }}</th>
            <th>{{ t('project.colLocation') }}</th>
            <th>{{ t('project.colComplexity') }}</th>
            <th>{{ t('project.colLines') }}</th>
            <th>{{ t('project.colParams') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="fn in complexFunctions" :key="`${fn.file}:${fn.line}:${fn.name}`">
            <td class="mono">{{ fn.receiver ? `${fn.receiver}.` : '' }}{{ fn.name }}</td>
            <td class="mono muted">{{ fn.file }}:{{ fn.line }}</td>
            <td>{{ fn.complexity }}</td>
            <td>{{ fn.length }}</td>
            <td>{{ fn.params }}</td>
          </tr>
        </tbody>
      </table>
    </section>

    <section v-if="longFunctions.length" class="card panel wide stagger-item" :style="{ '--i': 4 }">
      <h3 class="section-title">{{ t('project.longestFunctions') }}</h3>
      <table class="breakdown">
        <thead>
          <tr>
            <th>{{ t('project.colFunction') }}</th>
            <th>{{ t('project.colLocation') }}</th>
            <th>{{ t('project.colLines') }}</th>
            <th>{{ t('project.colComplexity') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="fn in longFunctions" :key="`${fn.file}:${fn.line}:${fn.name}`">
            <td class="mono">{{ fn.receiver ? `${fn.receiver}.` : '' }}{{ fn.name }}</td>
            <td class="mono muted">{{ fn.file }}:{{ fn.line }}</td>
            <td>{{ fn.length }}</td>
            <td>{{ fn.complexity }}</td>
          </tr>
        </tbody>
      </table>
    </section>

    <section
      v-if="metrics.duplicateBlocks?.length"
      class="card panel wide stagger-item"
      :style="{ '--i': 5 }"
    >
      <h3 class="section-title">{{ t('project.duplicatedBlocks') }}</h3>
      <p class="muted sub">
        {{ t('project.duplicatedBlocksSub') }}
      </p>
      <div v-for="(block, index) in metrics.duplicateBlocks.slice(0, DUPLICATE_SHOWN)" :key="index" class="clone">
        <div class="clone-head">
          <strong>{{ t('project.linesCount', { count: block.lines }) }}</strong>
          <span class="muted">{{ (block.files ?? []).join(' · ') }}</span>
        </div>
        <CodeBlock class="clone-body" :code="block.snippet" :path="block.files?.[0]" />
      </div>
      <!-- 只列前 8 个，其余不展 -->
      <p v-if="hiddenDuplicateCount > 0" class="muted sub">
        {{ t('project.duplicatedBlocksMore', { count: hiddenDuplicateCount }) }}
      </p>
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

.overview {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: var(--s-md);
}

.sub {
  font-size: 12px;
  margin: 0 0 12px;
}

.panel > .sub:not(:last-child) {
  padding-bottom: 10px;
  border-bottom: 1px solid var(--border);
}

.breakdown,
.kv {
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

.breakdown td {
  padding: 7px var(--s-xs) 7px 0;
  border-bottom: 1px solid var(--border-soft);
  overflow-wrap: anywhere;
}

.breakdown tr:last-child td {
  border-bottom: none;
}

.kv {
  display: grid;
  grid-template-columns: 1fr auto;
  gap: 6px 16px;
  margin: 0;
}

.kv dt {
  color: var(--text-muted);
}

.kv dd {
  margin: 0;
  text-align: right;
  font-variant-numeric: tabular-nums;
  font-weight: 500;
}

/* 紧凑版 kv 用于卡片底部，字号和行距收小一档 */
.kv.compact {
  font-size: 12.5px;
  gap: 4px 16px;
}

.kv.compact dd {
  font-weight: 500;
  color: var(--text-body);
}

/* 度量卡片的主数字区：左侧最大的一个数，右侧两项次要指标 */
.metric-lead {
  display: flex;
  align-items: flex-end;
  justify-content: space-between;
  gap: var(--s-md);
  padding-bottom: var(--s-sm);
  border-bottom: 1px solid var(--border-soft);
}

.metric-lead-main {
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.metric-lead-main strong {
  font: var(--t-display-sm);
  font-variant-numeric: tabular-nums;
  letter-spacing: -0.02em;
  line-height: 1.1;
  color: var(--text);
}

.metric-lead-main span,
.metric-lead-side span {
  font-size: 12px;
  color: var(--text-muted);
}

.metric-lead-side {
  display: flex;
  gap: var(--s-lg);
  text-align: right;
}

.metric-lead-side > div {
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.metric-lead-side strong {
  font-size: 17px;
  font-weight: 600;
  font-variant-numeric: tabular-nums;
  color: var(--text);
}

/* 总行数的构成：一条比例条加图例 */
.line-mix {
  padding: var(--s-sm) 0;
  border-bottom: 1px solid var(--border-soft);
}

.line-mix-bar {
  display: flex;
  height: 6px;
  border-radius: 3px;
  overflow: hidden;
  background: var(--border);
}

.line-mix-bar > span {
  display: block;
  height: 100%;
}

.mix-code {
  background: var(--text);
}

.mix-comment {
  background: var(--text-soft);
}

/* 空行段比轨道底色再深一档，否则和背景融成一片 */
.mix-blank {
  background: var(--line-strong);
}

.line-mix-legend {
  display: flex;
  flex-wrap: wrap;
  gap: 4px var(--s-md);
  margin: var(--s-xs) 0 0;
  padding: 0;
  list-style: none;
  font-size: 12px;
  color: var(--text-muted);
}

.line-mix-legend li {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}

.line-mix-legend strong {
  color: var(--text-body);
  font-variant-numeric: tabular-nums;
  font-weight: 500;
}

.dot {
  width: 7px;
  height: 7px;
  border-radius: 50%;
  flex: none;
}

.dot-code {
  background: var(--text);
}

.dot-comment {
  background: var(--text-soft);
}

.dot-blank {
  background: var(--line-strong);
}

.metric-foot {
  padding-top: var(--s-sm);
}

/* 单值进度条，用于重复度和覆盖率 */
.meter-row {
  display: grid;
  grid-template-columns: 64px 1fr auto;
  align-items: center;
  gap: var(--s-sm);
  padding: 6px 0;
  font-size: 12.5px;
}

.meter-label {
  color: var(--text-muted);
}

.meter-track {
  height: 4px;
  border-radius: 2px;
  background: var(--border);
  box-shadow: inset 0 0 0 1px var(--line-strong);
  overflow: hidden;
}

.meter-fill {
  display: block;
  height: 100%;
  border-radius: 2px;
  background: var(--text-soft);
  transition: width 0.4s ease;
}

.meter-fill.is-warn {
  background: var(--warn);
}

.meter-fill.is-ok {
  background: var(--ok);
}

.meter-value {
  font-variant-numeric: tabular-nums;
  color: var(--text-body);
  min-width: 56px;
  text-align: right;
}

.clone {
  border: 1px solid var(--border);
  border-radius: var(--r-md);
  margin-bottom: 10px;
  overflow: hidden;
}

.clone-head {
  display: flex;
  justify-content: space-between;
  gap: var(--s-sm);
  padding: 7px 10px;
  background: var(--bg);
  font-size: 12px;
  border-bottom: 1px solid var(--border);
}

.clone-body {
  margin: 0;
  padding: 10px;
  font-size: 11.5px;
  line-height: 1.5;
  overflow-x: auto;
  white-space: pre;
  max-height: 220px;
}

@media (max-width: 900px) {
  .overview {
    grid-template-columns: 1fr;
  }
}
</style>
