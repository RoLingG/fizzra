<script setup lang="ts">
// 项目扫描历史标签页
// 提供历史记录列表、单次耗时明细、任意两次扫描对比以及按行导出报告
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'

import type { ReportFormat } from '@/api/client'
import type { Analysis } from '@/api/types'
import { formatDuration, scoreClass, statusTagType } from '@/api/format'
import { useFormat } from '@/composables/useFormat'
import AnalysisDiffDialog from '@/components/project/AnalysisDiffDialog.vue'
import AnalysisTimingsDialog from '@/components/project/AnalysisTimingsDialog.vue'

const props = defineProps<{
  history: Analysis[]
  exportingId: string
}>()

const emit = defineEmits<{
  export: [row: Analysis, format: ReportFormat]
  'triage-changed': []
}>()

const { t } = useI18n()
const { formatDate, triggerLabel } = useFormat()

/** 扫描是否仍在进行（pending 或 running） */
function isRunning(status: string): boolean {
  return status === 'pending' || status === 'running' || status === 'canceling'
}

/** 历史行「不完整」标记的 tooltip 文案 */
function incompleteTooltip(row: Analysis): string {
  const names = row.failedAnalyzers ?? []
  if (!names.length) return t('project.incompleteTag')
  return t('project.incompleteTooltip', { analyzers: names.join(', ') })
}

/** 历史中所有已完成扫描（与 history 一致按最新在前排序） */
const completedList = computed(() => props.history.filter((item) => item.status === 'success'))

/** 计算每条已完成扫描对应的「上一次已完成扫描 ID」 */
const prevSuccessMap = computed(() => {
  const map = new Map<string, string>()
  const list = completedList.value
  for (let i = 0; i < list.length - 1; i++) {
    map.set(list[i].id, list[i + 1].id)
  }
  return map
})

/** 用户在历史列表中勾选用于对比的扫描 ID（最多保留 2 条，点第 3 条自动顶掉最早勾选的那条） */
const selectedIds = ref<string[]>([])

watch(
  () => props.history,
  (rows) => {
    const valid = new Set(rows.filter((r) => r.status === 'success').map((r) => r.id))
    selectedIds.value = selectedIds.value.filter((id) => valid.has(id))
  },
)

function isSelected(id: string): boolean {
  return selectedIds.value.includes(id)
}

function toggleSelect(row: Analysis) {
  if (row.status !== 'success') return
  const idx = selectedIds.value.indexOf(row.id)
  if (idx >= 0) {
    selectedIds.value = selectedIds.value.filter((id) => id !== row.id)
    return
  }
  if (selectedIds.value.length >= 2) {
    selectedIds.value = [selectedIds.value[1], row.id]
    return
  }
  selectedIds.value = [...selectedIds.value, row.id]
}

const diffOpen = ref(false)
const diffBaseId = ref('')
const diffTargetId = ref('')

const timingsOpen = ref(false)
const timingsAnalysis = ref<Analysis | null>(null)
const timingsPrevAnalysis = ref<Analysis | null>(null)

function openTimings(row: Analysis) {
  if (!row.analyzerTimings?.length) return
  timingsAnalysis.value = row
  const prevId = prevSuccessMap.value.get(row.id)
  timingsPrevAnalysis.value = prevId
    ? completedList.value.find((item) => item.id === prevId) ?? null
    : null
  timingsOpen.value = true
}

function openDiffWithPrev(row: Analysis) {
  const prevId = prevSuccessMap.value.get(row.id)
  if (!prevId) return
  diffBaseId.value = prevId
  diffTargetId.value = row.id
  diffOpen.value = true
}

function openSelectedDiff() {
  if (selectedIds.value.length !== 2) return
  const byId = new Map(completedList.value.map((item) => [item.id, item]))
  const a = byId.get(selectedIds.value[0])
  const b = byId.get(selectedIds.value[1])
  if (!a || !b) return

  // 始终按时间从旧到新排列，保证增量正负号符合直觉
  const ta = Date.parse(a.createdAt)
  const tb = Date.parse(b.createdAt)
  if (Number.isFinite(ta) && Number.isFinite(tb) && ta > tb) {
    diffBaseId.value = b.id
    diffTargetId.value = a.id
  } else {
    diffBaseId.value = a.id
    diffTargetId.value = b.id
  }
  diffOpen.value = true
}
</script>

<template>
  <div data-tab="history" v-reveal>
    <section class="card panel no-card-wave stagger-item" :style="{ '--i': 0 }">
      <div v-if="completedList.length >= 2" class="history-bar">
        <span class="history-bar-hint muted">
          {{
            selectedIds.length === 0
              ? t('diff.selectHint')
              : t('diff.selectedCount', { count: selectedIds.length })
          }}
        </span>
        <div class="history-bar-actions">
          <el-button v-if="selectedIds.length > 0" size="small" text @click="selectedIds = []">
            {{ t('diff.clearSelection') }}
          </el-button>
          <el-button
            size="small"
            type="primary"
            :disabled="selectedIds.length !== 2"
            @click="openSelectedDiff"
          >
            {{ t('diff.compareSelected') }}
          </el-button>
        </div>
      </div>

      <el-table
        :data="history"
        row-key="id"
        size="small"
        :empty-text="t('project.historyEmpty')"
      >
        <el-table-column v-if="completedList.length >= 2" width="44" align="center">
          <template #default="{ row }">
            <el-checkbox
              :model-value="isSelected(row.id)"
              :disabled="row.status !== 'success'"
              :aria-label="t('diff.selectRow')"
              @change="toggleSelect(row)"
            />
          </template>
        </el-table-column>

        <el-table-column :label="t('project.colStarted')" width="176">
          <template #default="{ row }">{{ formatDate(row.createdAt) }}</template>
        </el-table-column>
        <el-table-column :label="t('project.colStatus')" width="144">
          <template #default="{ row }">
            <el-tag :type="statusTagType(row.status)" size="small" effect="plain">
              {{ t(`status.${row.status}`) }}
            </el-tag>
            <!-- 丢了分析器的运行仍报 success，需要额外标记区分 -->
            <el-tooltip
              v-if="row.incomplete"
              placement="top"
              :content="incompleteTooltip(row)"
            >
              <el-tag type="warning" size="small" effect="plain" class="incomplete-tag">
                {{ t('project.incompleteTag') }}
              </el-tag>
            </el-tooltip>
          </template>
        </el-table-column>
        <el-table-column :label="t('project.colTrigger')" width="126">
          <template #default="{ row }">
            <el-tooltip
              v-if="row.scope === 'changed'"
              placement="top"
              :content="t('project.scopeChangedTooltip', { count: row.changedFiles?.length ?? 0 })"
            >
              <span class="trigger-changed">
                {{ triggerLabel(row.trigger) }}/{{ t('project.scopeChangedBadge') }}
              </span>
            </el-tooltip>
            <span v-else>{{ triggerLabel(row.trigger) }}</span>
          </template>
        </el-table-column>
        <el-table-column :label="t('project.colScore')" width="80">
          <template #default="{ row }">
            <span :class="scoreClass(row.score)">{{ row.score.toFixed(1) }}</span>
          </template>
        </el-table-column>
        <el-table-column :label="t('project.colIssues')" width="144">
          <template #default="{ row }">
            <span class="counts">
              <span class="sev sev-critical">{{ row.criticalIssues }}</span>
              <span class="sev sev-error">{{ row.errorIssues }}</span>
              <span class="sev sev-warning">{{ row.warningIssues }}</span>
              <span class="sev sev-info">{{ row.infoIssues }}</span>
            </span>
          </template>
        </el-table-column>
        <!-- 没有 gateStatus 时显示扫描状态 -->
        <el-table-column :label="t('project.colGate')" width="90">
          <template #default="{ row }">
            <el-tag
              v-if="row.gateStatus"
              :type="statusTagType(row.gateStatus)"
              size="small"
              effect="plain"
            >
              {{ t(`gate.${row.gateStatus}`) }}
            </el-tag>
            <el-tag v-else :type="statusTagType(row.status)" size="small" effect="plain">
              {{ t(`status.${row.status}`) }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column :label="t('project.colDuration')" width="102">
          <template #default="{ row }">
            <el-tooltip
              v-if="row.analyzerTimings?.length"
              placement="top"
              :content="t('project.scanDurationClickHint')"
            >
              <button type="button" class="duration-trigger mono" @click="openTimings(row)">
                {{ formatDuration(row.durationMs) }}
              </button>
            </el-tooltip>
            <span v-else class="mono">{{ formatDuration(row.durationMs) }}</span>
          </template>
        </el-table-column>
        <el-table-column :label="t('project.colAnalyzers')" min-width="150">
          <template #default="{ row }">
            <!-- 没有分析器时用 info 标签，单显示「—」易被误解为渲染失败 -->
            <span v-if="row.analyzers?.length" class="analyzer-tags">
              <el-tag
                v-for="analyzer in row.analyzers"
                :key="analyzer"
                size="small"
                effect="plain"
                class="analyzer-tag"
              >
                {{ analyzer }}
              </el-tag>
            </span>
            <el-tag v-else size="small" effect="plain" type="info" class="analyzer-tag">
              {{ t('project.analyzersNone') }}
            </el-tag>
          </template>
        </el-table-column>
        <!-- 报告是单次扫描的快照，故按行提供对比与导出 -->
        <el-table-column :label="t('project.colActions')" width="218" align="right">
          <template #default="{ row }">
            <div class="row-actions">
              <el-button
                v-if="prevSuccessMap.has(row.id)"
                size="small"
                text
                @click="openDiffWithPrev(row)"
              >
                {{ t('diff.comparePrev') }}
              </el-button>
              <!-- 运行中的扫描无法导出（结果为半成品），禁用并提示原因 -->
              <el-tooltip
                :disabled="!isRunning(row.status)"
                placement="top"
                :content="t('project.exportRunning')"
              >
                <span>
                  <!-- split-button：左键直接导出 HTML，右侧为格式菜单 -->
                  <el-dropdown
                    split-button
                    size="small"
                    :disabled="isRunning(row.status)"
                    :loading="exportingId === row.id"
                    @click="emit('export', row, 'html')"
                    @command="(fmt: ReportFormat) => emit('export', row, fmt)"
                  >
                    {{ t('project.exportReport') }}
                    <template #dropdown>
                      <el-dropdown-menu>
                        <el-dropdown-item command="html">{{ t('project.exportHtml') }}</el-dropdown-item>
                        <el-dropdown-item command="json">{{ t('project.exportJson') }}</el-dropdown-item>
                        <el-dropdown-item command="sarif">{{ t('project.exportSarif') }}</el-dropdown-item>
                      </el-dropdown-menu>
                    </template>
                  </el-dropdown>
                </span>
              </el-tooltip>
            </div>
          </template>
        </el-table-column>
      </el-table>
    </section>

    <AnalysisDiffDialog
      v-model:open="diffOpen"
      :target-id="diffTargetId"
      :base-id="diffBaseId"
      @triage-changed="emit('triage-changed')"
    />

    <AnalysisTimingsDialog
      v-model:open="timingsOpen"
      :analysis="timingsAnalysis"
      :prev-analysis="timingsPrevAnalysis"
    />
  </div>
</template>

<style scoped>
.panel {
  padding: var(--s-lg);
}

.history-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: var(--s-xs);
  padding-bottom: var(--s-sm);
  margin-bottom: var(--s-sm);
  border-bottom: 1px solid var(--border);
}

.history-bar-hint {
  font-size: 12.5px;
}

.history-bar-actions {
  display: flex;
  align-items: center;
  gap: var(--s-xs);
}

.incomplete-tag {
  margin-left: 6px;
  font-size: 10px;
}

.trigger-changed {
  text-decoration: underline dotted var(--text-soft);
  text-underline-offset: 3px;
  cursor: help;
}

.duration-trigger {
  border: 0;
  padding: 2px 6px;
  margin-left: -6px;
  border-radius: var(--r-sm);
  background: transparent;
  color: var(--text);
  font-size: 12.5px;
  text-decoration: underline dotted var(--text-soft);
  text-underline-offset: 3px;
  cursor: pointer;
  transition:
    background-color 0.16s var(--ease-out),
    color 0.16s var(--ease-out);
}

.duration-trigger:hover {
  background: var(--surface-card);
  color: var(--accent);
}

.counts {
  display: flex;
  gap: var(--s-xxs);
}

.analyzer-tags {
  display: inline-flex;
  flex-wrap: wrap;
  gap: var(--s-xxs);
}

.analyzer-tag {
  font-size: 10px;
}

.row-actions {
  display: inline-flex;
  align-items: center;
  justify-content: flex-end;
  gap: 6px;
}
</style>
