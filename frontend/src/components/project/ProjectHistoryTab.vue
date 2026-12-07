<script setup lang="ts">
// 项目扫描历史标签页：历史记录列表及按行导出 HTML / JSON / SARIF 报告
import { useI18n } from 'vue-i18n'

import type { ReportFormat } from '@/api/client'
import type { Analysis } from '@/api/types'
import { formatDuration, scoreClass, statusTagType } from '@/api/format'
import { useFormat } from '@/composables/useFormat'

defineProps<{
  history: Analysis[]
  exportingId: string
}>()

const emit = defineEmits<{
  export: [row: Analysis, format: ReportFormat]
}>()

const { t } = useI18n()
const { formatDate, triggerLabel } = useFormat()

/** 扫描是否仍在进行（pending 或 running） */
function isRunning(status: string): boolean {
  return status === 'pending' || status === 'running'
}

/** 历史行「不完整」标记的 tooltip 文案 */
function incompleteTooltip(row: Analysis): string {
  const names = row.failedAnalyzers ?? []
  if (!names.length) return t('project.incompleteTag')
  return t('project.incompleteTooltip', { analyzers: names.join(', ') })
}
</script>

<template>
  <div data-tab="history" v-reveal>
    <section class="card panel no-card-wave stagger-item" :style="{ '--i': 0 }">
      <el-table
        :data="history"
        row-key="id"
        size="small"
        :empty-text="t('project.historyEmpty')"
      >
        <el-table-column :label="t('project.colStarted')" width="180">
          <template #default="{ row }">{{ formatDate(row.createdAt) }}</template>
        </el-table-column>
        <el-table-column :label="t('project.colStatus')" width="150">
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
        <el-table-column :label="t('project.colTrigger')" width="92">
          <template #default="{ row }">{{ triggerLabel(row.trigger) }}</template>
        </el-table-column>
        <el-table-column :label="t('project.colScore')" width="88">
          <template #default="{ row }">
            <span :class="scoreClass(row.score)">{{ row.score.toFixed(1) }}</span>
          </template>
        </el-table-column>
        <el-table-column :label="t('project.colIssues')" width="148">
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
        <el-table-column :label="t('project.colGate')" width="94">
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
        <el-table-column :label="t('project.colDuration')" width="96">
          <template #default="{ row }">{{ formatDuration(row.durationMs) }}</template>
        </el-table-column>
        <el-table-column :label="t('project.colAnalyzers')" min-width="160">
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
        <!-- 报告是单次扫描的快照，故按行导出 -->
        <el-table-column :label="t('project.colExport')" width="136" align="right">
          <template #default="{ row }">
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
          </template>
        </el-table-column>
      </el-table>
    </section>
  </div>
</template>

<style scoped>
.panel {
  padding: var(--s-lg);
}

.incomplete-tag {
  margin-left: 6px;
  font-size: 10px;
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
</style>
