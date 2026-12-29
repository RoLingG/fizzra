<script setup lang="ts">
// 过滤与排序在服务端完成：单次扫描可达数千条，全量下发再本地过滤会拖垮大项目
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'

import { analysisApi, issueApi, reportError } from '@/api/client'
import type { Issue, IssueStats, Severity } from '@/api/types'
import { SEVERITY_ORDER, severityClass, truncate } from '@/api/format'
import { useFormat } from '@/composables/useFormat'
import { localizeIssueText } from '@/locales/ruleText'
import { buildFixPrompt } from '@/utils/fixPrompt'
import IssueDetailDrawer from '@/components/issue/IssueDetailDrawer.vue'
import IssueTriageDialog from '@/components/issue/IssueTriageDialog.vue'
import SegmentedSwitch from '@/components/SegmentedSwitch.vue'

const router = useRouter()
const { t, locale } = useI18n()

const { severityLabel, statusLabel, originHint } = useFormat()

const props = defineProps<{
  analysisId: string
  analyzers?: string[]
  suppressedCount?: number
}>()

const emit = defineEmits<{
  'triage-changed': []
}>()

const pageSizes = [25, 50, 100, 200]

const loading = ref(false)
const issues = ref<Issue[]>([])
const total = ref(0)

const filters = reactive({
  severities: [] as Severity[],
  analyzers: [] as string[],
  rules: [] as string[],
  statuses: ['open'] as string[],
  newOnly: false,
  search: '',
  file: '',
  orderBy: 'severity' as 'severity' | 'file' | 'analyzer' | 'recent',
  page: 1,
  pageSize: pageSizes[0],
})

const selected = ref<Issue | null>(null)
const drawerOpen = ref(false)
const triageOpen = ref(false)
const triageMode = ref<'ignored' | 'false_positive'>('ignored')
const triageTarget = ref<Issue | null>(null)
const triageSubmitting = ref(false)

type StatusView = 'open' | 'hidden' | 'all'

/** 顶部醒目的状态分段切换，与服务端 status 筛选保持双向同步 */
const statusView = computed<StatusView>({
  get() {
    const s = filters.statuses
    if (s.length === 1 && s[0] === 'open') return 'open'
    if (!s.includes('open') && (s.includes('ignored') || s.includes('false_positive'))) return 'hidden'
    return 'all'
  },
  set(mode: StatusView) {
    if (mode === 'open') filters.statuses = ['open']
    else if (mode === 'hidden') filters.statuses = ['ignored', 'false_positive']
    else filters.statuses = ['open', 'ignored', 'false_positive']
    filters.page = 1
  },
})

const statusViewOptions = computed(() => {
  const hiddenCount = props.suppressedCount ?? 0
  return [
    { value: 'open', label: t('issue.viewOpen') },
    {
      value: 'hidden',
      label:
        hiddenCount > 0
          ? t('issue.viewHiddenCount', { count: hiddenCount })
          : t('issue.viewHidden'),
    },
    { value: 'all', label: t('issue.viewAll') },
  ]
})

/** 任意过滤条件收窄了结果集 */
const filtered = computed(
  () =>
    filters.severities.length > 0 ||
    filters.analyzers.length > 0 ||
    filters.rules.length > 0 ||
    filters.newOnly ||
    filters.search.length > 0 ||
    filters.file.length > 0 ||
    !(filters.statuses.length === 1 && filters.statuses[0] === 'open'),
)

let loadSeq = 0
let resetting = false

async function load() {
  if (!props.analysisId) return
  const seq = ++loadSeq
  loading.value = true
  try {
    const result = await analysisApi.issues(props.analysisId, {
      severity: filters.severities,
      analyzer: filters.analyzers,
      rule: filters.rules,
      status: filters.statuses,
      newOnly: filters.newOnly || undefined,
      search: filters.search || undefined,
      file: filters.file || undefined,
      orderBy: filters.orderBy,
      limit: filters.pageSize,
      offset: (filters.page - 1) * filters.pageSize,
    })
    if (seq !== loadSeq) return
    issues.value = result.issues
    total.value = result.total
  } catch (error) {
    if (seq === loadSeq) reportError(error, t('errors.loadIssues'))
  } finally {
    if (seq === loadSeq) loading.value = false
  }
}

// 搜索防抖
let searchTimer: ReturnType<typeof setTimeout> | undefined

function resetFilters() {
  clearTimeout(searchTimer)
  resetting = true
  filters.severities = []
  filters.analyzers = []
  filters.rules = []
  filters.statuses = ['open']
  filters.newOnly = false
  filters.search = ''
  filters.file = ''
  filters.page = 1
  resetting = false
  void load()
}

watch(
  () => filters.search,
  () => {
    if (resetting) return
    clearTimeout(searchTimer)
    searchTimer = setTimeout(() => {
      if (filters.page !== 1) {
        filters.page = 1
      } else {
        void load()
      }
    }, 300)
  },
)

watch(
  () => [
    filters.severities,
    filters.analyzers,
    filters.rules,
    filters.file,
    filters.statuses,
    filters.newOnly,
    filters.orderBy,
    filters.page,
    filters.pageSize,
  ],
  () => {
    if (resetting) return
    // 每页条数变小后，当前页可能已越界，回到第一页
    if ((filters.page - 1) * filters.pageSize >= total.value && filters.page > 1) {
      filters.page = 1
      return
    }
    void load()
  },
  { deep: true },
)

watch(
  () => props.analysisId,
  () => {
    detailStats.value = null
    detailStatsAnalysisId = ''
    filters.page = 1
    void load()
  },
)

function openDetail(issue: Issue) {
  selected.value = issue
  drawerOpen.value = true
  void loadDetailStats()
}

/** 抽屉里「同一规则 / 同一文件还有几条」的依据，同一次分析只拉取一次 */
const detailStats = ref<IssueStats | null>(null)
let detailStatsAnalysisId = ''

async function loadDetailStats() {
  const analysisId = props.analysisId
  if (!analysisId || detailStatsAnalysisId === analysisId) return
  detailStatsAnalysisId = analysisId
  try {
    const result = await analysisApi.stats(analysisId)
    if (props.analysisId === analysisId) {
      detailStats.value = result
    }
  } catch {
    if (detailStatsAnalysisId === analysisId) {
      detailStatsAnalysisId = ''
      detailStats.value = null
    }
  }
}

/** 当前这条所属规则的命中总数，规则不在 TopRules 里时为 0 */
const sameRuleCount = computed(() => {
  const rule = selected.value?.rule
  if (!rule || !detailStats.value) return 0
  const hit = detailStats.value.topRules?.find((r) => r.rule === rule)
  return hit ? hit.count - 1 : 0
})

/** 把列表筛到当前问题所属规则，抽屉随即关闭 */
function filterByRule() {
  const rule = selected.value?.rule
  if (!rule) return
  filters.rules = [rule]
  filters.page = 1
  drawerOpen.value = false
}

/** 把列表筛到当前问题所在文件，抽屉随即关闭 */
function filterByFile() {
  const file = selected.value?.file
  if (!file) return
  filters.file = file
  filters.page = 1
  drawerOpen.value = false
}

/** 问题是否带有修改前后对照 */
function hasFix(issue: Issue): boolean {
  return Boolean(issue.fix?.before || issue.fix?.after)
}

// 用 computed 而非在 load() 中改写，切换语言时表格才能随之重绘
const displayIssues = computed(() =>
  issues.value.map((issue) => localizeIssueText(issue, issue.analyzer)),
)

// 两个计数只统计当前页，需与页面说明文案的口径一致
const dependencyCount = computed(() => issues.value.filter((issue) => issue.origin).length)
const unscoredCount = computed(
  () => issues.value.filter((issue) => issue.origin === 'transitive').length,
)

/** 抽屉中展示的问题（已本地化） */
const displaySelected = computed(() =>
  selected.value ? localizeIssueText(selected.value, selected.value.analyzer) : null,
)

/** 打开该问题独立的、可链接的页面 */
function openPage(issue: Issue) {
  router.push({ name: 'issue-detail', params: { id: issue.id } })
}

/** 更新分诊状态。修改后同步重载列表并通知父级刷新评分、门禁与计数 */
async function setStatus(issue: Issue, status: 'ignored' | 'false_positive' | 'open', note?: string) {
  try {
    const updated = await issueApi.setStatus(issue.id, status, note)
    ElMessage.success(
      status === 'open' ? t('issue.reopened') : t('issue.markedAs', { status: statusLabel(status) }),
    )
    if (selected.value?.id === updated.id) {
      selected.value = updated
      if (!filters.statuses.includes(updated.status)) {
        drawerOpen.value = false
      }
    }
    detailStatsAnalysisId = ''
    await load()
    emit('triage-changed')
  } catch (error) {
    reportError(error, t('errors.updateIssue'))
  }
}

function openTriageDialog(issue: Issue, mode: 'ignored' | 'false_positive') {
  triageTarget.value = issue
  triageMode.value = mode
  triageOpen.value = true
}

async function confirmTriage(note: string) {
  if (!triageTarget.value || triageSubmitting.value) return
  triageSubmitting.value = true
  try {
    await setStatus(triageTarget.value, triageMode.value, note)
    triageOpen.value = false
  } finally {
    triageSubmitting.value = false
  }
}

/** 复制 file:line 引用，供粘贴到编辑器或工单 */
async function copyLocation(issue: Issue) {
  const text = `${issue.file}:${issue.line}`
  try {
    await navigator.clipboard.writeText(text)
    ElMessage.success(t('issue.copiedLabel', { label: text }))
  } catch {
    // 剪贴板 API 需要安全上下文，失败时改为展示文本
    ElMessage.info(text)
  }
}

/** 复制高密度结构化修复指令，直接粘贴给外部 IDE 或 Coding Agent 使用 */
async function copyFixPrompt(issue: Issue) {
  const text = buildFixPrompt(issue, locale.value)
  try {
    await navigator.clipboard.writeText(text)
    ElMessage.success(t('issue.copiedFixPrompt'))
  } catch {
    ElMessage.info(text)
  }
}

onMounted(load)
onBeforeUnmount(() => clearTimeout(searchTimer))

defineExpose({ reload: load })
</script>

<template>
  <div class="issue-table">
    <div class="status-bar">
      <SegmentedSwitch v-model="statusView" :options="statusViewOptions" size="sm" />
      <span v-loading="loading" class="count muted">
        {{ t('issue.summary', total) }}
      </span>
    </div>

    <div class="toolbar">
      <el-input
        v-model="filters.search"
        :placeholder="t('issue.searchPlaceholder')"
        clearable
        class="search"
        :prefix-icon="'Search'"
      />

      <el-select
        v-model="filters.severities"
        multiple
        collapse-tags
        collapse-tags-tooltip
        :placeholder="t('issue.severityPlaceholder')"
        class="filter"
        clearable
      >
        <el-option v-for="sev in SEVERITY_ORDER" :key="sev" :label="severityLabel(sev)" :value="sev" />
      </el-select>

      <el-select
        v-if="analyzers?.length"
        v-model="filters.analyzers"
        multiple
        collapse-tags
        collapse-tags-tooltip
        :placeholder="t('issue.analyzerPlaceholder')"
        class="filter"
        clearable
      >
        <el-option v-for="a in analyzers" :key="a" :label="a" :value="a" />
      </el-select>

      <el-select v-model="filters.orderBy" class="filter" :aria-label="t('issue.sortBySeverity')">
        <el-option :label="t('issue.sortBySeverity')" value="severity" />
        <el-option :label="t('issue.sortByFile')" value="file" />
        <el-option :label="t('issue.sortByAnalyzer')" value="analyzer" />
        <el-option :label="t('issue.sortNewest')" value="recent" />
      </el-select>

      <!-- 筛选上一次成功扫描中不存在的发现 -->
      <el-checkbox v-model="filters.newOnly" class="new-only">{{ t('issue.newOnly') }}</el-checkbox>

      <el-button v-if="filtered" text @click="resetFilters">{{ t('common.reset') }}</el-button>

      <div v-if="filters.rules.length || filters.file" class="active-filters">
        <span class="active-filters-label">{{ t('issue.activeFilters') }}</span>
        <el-tag
          v-for="rule in filters.rules"
          :key="`rule-${rule}`"
          closable
          size="small"
          @close="filters.rules = filters.rules.filter((r) => r !== rule)"
        >
          {{ rule }}
        </el-tag>
        <el-tag v-if="filters.file" closable size="small" @close="filters.file = ''">
          {{ filters.file }}
        </el-tag>
      </div>
    </div>

    <aside v-if="dependencyCount > 0" class="notice notice-info dependency-note">
      <span class="notice-mark" aria-hidden="true">
        <svg viewBox="0 0 16 16" width="16" height="16">
          <circle cx="8" cy="8" r="7" fill="none" stroke="currentColor" stroke-width="1.6" />
          <path d="M8 4.4v4.4" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" />
          <circle cx="8" cy="11.6" r="0.95" fill="currentColor" />
        </svg>
      </span>
      <div class="notice-body">
        <p class="notice-title">
          {{ t('issue.dependencyNoteTitle', { count: dependencyCount }) }}
        </p>
        <p class="notice-text">{{ t('issue.dependencyNoteBody') }}</p>
        <p v-if="unscoredCount > 0" class="notice-text">
          {{ t('issue.dependencyNoteUnscored', { count: unscoredCount }) }}
        </p>
      </div>
    </aside>

    <el-table
      v-loading="loading"
      :data="displayIssues"
      row-key="id"
      size="small"
      class="table"
      @row-click="openDetail"
      :row-style="{ cursor: 'pointer' }"
      :empty-text="t('issue.empty')"
    >
      <el-table-column :label="t('issue.colSeverity')" width="104">
        <template #default="{ row }">
          <span :class="severityClass(row.severity)">{{ severityLabel(row.severity) }}</span>
        </template>
      </el-table-column>

      <el-table-column :label="t('issue.colAnalyzer')" prop="analyzer" width="112" />

      <el-table-column :label="t('issue.colRule')" width="184">
        <template #default="{ row }">
          <span>{{ row.rule }}</span>
        </template>
      </el-table-column>

      <el-table-column :label="t('issue.colMessage')" min-width="280">
        <template #default="{ row }">
          <div class="message">
            <span v-if="row.isNew" class="new-badge" :title="t('issue.badgeNewHint')">
              {{ t('issue.badgeNew') }}
            </span>
            <!-- 完整链路只能放进 tooltip，光看消息读者容易误判为自己的代码问题 -->
            <span
              v-if="row.origin"
              class="origin-badge"
              :class="`origin-${row.origin}`"
              :title="originHint(row)"
            >
              {{ t(`issue.origin_${row.origin}`) }}
            </span>
            <span
              v-if="row.status !== 'open'"
              class="status-pill"
            >
              {{ statusLabel(row.status) }}
            </span>
            {{ truncate(row.message, 150) }}
            <span v-if="hasFix(row)" class="fix-badge" :title="t('issue.badgeFixHint')">
              {{ t('issue.badgeFix') }}
            </span>
          </div>
          <div v-if="row.triageNote" class="triage-note-line">
            {{ t('issue.triageNoteInline', { note: truncate(row.triageNote, 110) }) }}
          </div>
          <div v-else-if="row.advice" class="advice muted">{{ truncate(row.advice, 110) }}</div>
        </template>
      </el-table-column>

      <el-table-column :label="t('issue.colLocation')" width="230">
        <template #default="{ row }">
          <span v-if="row.file" class="mono location" @click.stop="copyLocation(row)" :title="row.file">
            {{ truncate(row.file, 34) }}<template v-if="row.line">:{{ row.line }}</template>
          </span>
          <span v-else class="muted">{{ t('common.projectWide') }}</span>
        </template>
      </el-table-column>

      <el-table-column :label="t('issue.colActions')" width="96" align="right">
        <template #default="{ row }">
          <el-button
            text
            size="small"
            :icon="'Link'"
            :aria-label="t('issue.openIssuePage')"
            @click.stop="openPage(row)"
          />
          <el-button
            text
            size="small"
            :icon="'MoreFilled'"
            :aria-label="t('issue.issueActions')"
            @click.stop="openDetail(row)"
          />
        </template>
      </el-table-column>
    </el-table>

    <!-- 切换为更大分页量后，即使当前总数已落在一页内，也要保留分页器以便切回小分页量 -->
    <el-pagination
      v-if="total > pageSizes[0] || filters.pageSize !== pageSizes[0]"
      v-model:current-page="filters.page"
      v-model:page-size="filters.pageSize"
      :page-sizes="pageSizes"
      :total="total"
      layout="total, sizes, prev, pager, next"
      class="pager"
      background
    />

    <IssueDetailDrawer
      v-model:open="drawerOpen"
      :issue="displaySelected"
      :same-rule-count="sameRuleCount"
      @filter-rule="filterByRule"
      @filter-file="filterByFile"
      @copy-location="copyLocation"
      @copy-fix-prompt="copyFixPrompt"
      @triage="openTriageDialog"
      @set-status="setStatus"
    />

    <IssueTriageDialog
      v-model:open="triageOpen"
      :mode="triageMode"
      :issue="triageTarget"
      :submitting="triageSubmitting"
      @confirm="confirmTriage"
    />
  </div>
</template>

<style scoped>
.issue-table {
  display: flex;
  flex-direction: column;
  gap: var(--s-xs);
}

.toolbar {
  display: flex;
  flex-wrap: wrap;
  gap: var(--s-xs);
  align-items: center;
}

.search {
  flex: 1 1 260px;
  min-width: 200px;
}

.filter {
  width: 132px;
}

.active-filters {
  flex: 1 1 100%;
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--s-xxs);
  padding-top: var(--s-xxs);
}

.active-filters-label {
  font: var(--t-caption);
  color: var(--text-muted);
  margin-right: var(--s-xxs);
}

.status-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: var(--s-sm);
  padding-bottom: var(--s-sm);
  margin-bottom: 2px;
  border-bottom: 1px solid var(--border);
}

.status-bar .count {
  font: var(--t-body-sm);
}

.status-pill {
  display: inline-block;
  margin-right: 6px;
  padding: 1px 7px;
  border-radius: var(--r-pill);
  background: var(--surface-strong);
  color: var(--text-muted);
  font: var(--t-caption);
  font-size: 10px;
  font-weight: 600;
  vertical-align: 1px;
  white-space: nowrap;
}

.triage-note-line {
  font-size: 12px;
  margin-top: 2px;
  color: var(--text-muted);
}

.count {
  display: inline-block;
  min-height: 18px;
}

.table {
  width: 100%;
}

.message {
  line-height: 1.4;
}

.advice {
  font-size: 12px;
  margin-top: 2px;
}

.fix-badge {
  display: inline-block;
  margin-left: 6px;
  padding: 1px 7px;
  border-radius: var(--r-pill);
  background: var(--sev-ok-bg);
  color: var(--sev-ok);
  font: var(--t-caption);
  font-size: 10px;
  font-weight: 600;
  letter-spacing: 0.03em;
  text-transform: uppercase;
  vertical-align: 1px;
  white-space: nowrap;
}

.new-badge {
  display: inline-block;
  margin-right: 6px;
  padding: 1px 7px;
  border-radius: var(--r-pill);
  background: var(--sev-info-bg);
  color: var(--sev-info);
  font: var(--t-caption);
  font-size: 10px;
  font-weight: 700;
  letter-spacing: 0.04em;
  text-transform: uppercase;
  vertical-align: 1px;
  white-space: nowrap;
}

.dependency-note {
  margin-bottom: var(--s-sm);
}

.origin-badge {
  display: inline-block;
  margin-right: 6px;
  padding: 1px 7px;
  border-radius: var(--r-pill);
  font: var(--t-caption);
  font-size: 10px;
  font-weight: 600;
  letter-spacing: 0.03em;
  vertical-align: 1px;
  white-space: nowrap;
  background: var(--surface-strong);
  color: var(--text-muted);
}

.origin-direct {
  background: var(--sev-warning-bg);
  color: var(--sev-warning);
}

.new-only {
  margin-left: 2px;
}

.location {
  cursor: copy;
  word-break: break-all;
}

.pager {
  align-self: flex-end;
  margin-top: 4px;
}
</style>
