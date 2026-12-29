<script setup lang="ts">
// 两次扫描基线对比弹窗
// 展示评分、门禁与关键指标变化，以及新增、已修复和持续存在的问题列表
import { computed, ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import { useI18n } from 'vue-i18n'

import { analysisApi, issueApi, reportError } from '@/api/client'
import type { AnalysisDiff, Issue } from '@/api/types'
import { scoreClass, severityClass, statusTagType, truncate } from '@/api/format'
import { useFormat } from '@/composables/useFormat'
import { localizeIssueText } from '@/locales/ruleText'
import { buildFixPrompt } from '@/utils/fixPrompt'
import SegmentedSwitch from '@/components/SegmentedSwitch.vue'
import IssueDetailDrawer from '@/components/issue/IssueDetailDrawer.vue'
import IssueTriageDialog from '@/components/issue/IssueTriageDialog.vue'

const props = defineProps<{
  open: boolean
  targetId: string
  baseId?: string
}>()

const emit = defineEmits<{
  'update:open': [value: boolean]
  'triage-changed': []
}>()

const { t, locale } = useI18n()
const { formatDate, severityLabel, statusLabel } = useFormat()

const visible = computed({
  get: () => props.open,
  set: (v: boolean) => emit('update:open', v),
})

const loading = ref(false)
const diff = ref<AnalysisDiff | null>(null)
const tab = ref<'added' | 'resolved' | 'persisted'>('added')
const listShellRef = ref<HTMLElement | null>(null)
let prevListHeight = 0

function onListBeforeLeave(el: Element) {
  const shell = listShellRef.value
  if (!shell) return
  prevListHeight = (el as HTMLElement).offsetHeight || shell.offsetHeight
  shell.style.height = `${prevListHeight}px`
}

function onListEnter(el: Element) {
  const shell = listShellRef.value
  if (!shell) return
  const targetHeight = Math.min((el as HTMLElement).scrollHeight, Math.round(window.innerHeight * 0.46))
  // 强制回流以确保浏览器从旧高度平滑过渡到新高度
  void shell.offsetHeight
  shell.style.height = `${Math.max(targetHeight, 92)}px`
}

function onListAfterEnter() {
  const shell = listShellRef.value
  if (shell) shell.style.height = ''
}

let reqSeq = 0

async function load() {
  if (!props.open || !props.targetId) return
  const seq = ++reqSeq
  loading.value = true
  try {
    const res = await analysisApi.diff(props.targetId, props.baseId || undefined)
    if (seq !== reqSeq) return
    diff.value = res
    // 默认聚焦最有信息量的标签，优先新增，其次已修复，最后持续存在
    if (res.addedCount > 0) tab.value = 'added'
    else if (res.resolvedCount > 0) tab.value = 'resolved'
    else tab.value = 'added'
  } catch (error) {
    if (seq === reqSeq) {
      diff.value = null
      reportError(error, t('errors.loadDiff'))
    }
  } finally {
    if (seq === reqSeq) loading.value = false
  }
}

watch(
  () => [props.open, props.targetId, props.baseId] as const,
  ([isOpen]) => {
    if (isOpen) {
      void load()
    } else {
      drawerOpen.value = false
      triageOpen.value = false
    }
  },
  { immediate: true },
)

const tabOptions = computed(() => [
  { value: 'added', label: t('diff.tabAdded', { count: diff.value?.addedCount ?? 0 }) },
  { value: 'resolved', label: t('diff.tabResolved', { count: diff.value?.resolvedCount ?? 0 }) },
  { value: 'persisted', label: t('diff.tabPersisted', { count: diff.value?.persistedCount ?? 0 }) },
])

const activeIssues = computed<Issue[]>(() => {
  if (!diff.value) return []
  const raw =
    tab.value === 'added'
      ? diff.value.added
      : tab.value === 'resolved'
        ? diff.value.resolved
        : diff.value.persisted
  return raw.map((iss) => localizeIssueText(iss, iss.analyzer))
})

const activeTotal = computed(() => {
  if (!diff.value) return 0
  if (tab.value === 'added') return diff.value.addedCount
  if (tab.value === 'resolved') return diff.value.resolvedCount
  return diff.value.persistedCount
})

const hasWarning = computed(
  () =>
    Boolean(diff.value) &&
    (!diff.value!.analyzersMatch ||
      (diff.value!.base.scope ?? 'full') !== (diff.value!.target.scope ?? 'full') ||
      diff.value!.base.incomplete ||
      diff.value!.target.incomplete),
)

function signedNum(n: number, decimals = 0): string {
  const fixed = decimals > 0 ? Math.abs(n).toFixed(decimals) : String(Math.abs(n))
  if (n > 0) return `+${fixed}`
  if (n < 0) return `-${fixed}`
  return '0'
}

/** 根据指标方向返回语义色调，higherBetter 为 true 表示涨为好，false 表示降为好 */
function deltaTone(n: number, higherBetter: boolean): 'good' | 'bad' | 'flat' {
  if (Math.abs(n) < 0.05) return 'flat'
  const improved = higherBetter ? n > 0 : n < 0
  return improved ? 'good' : 'bad'
}

const drawerOpen = ref(false)
const drawerIssue = ref<Issue | null>(null)
const drawerReadOnly = ref(false)
const triageOpen = ref(false)
const triageMode = ref<'ignored' | 'false_positive'>('ignored')
const triageTarget = ref<Issue | null>(null)
const triageSubmitting = ref(false)

const displayDrawerIssue = computed(() =>
  drawerIssue.value ? localizeIssueText(drawerIssue.value, drawerIssue.value.analyzer) : null,
)

function openIssueDrawer(issue: Issue) {
  drawerIssue.value = issue
  drawerReadOnly.value = tab.value === 'resolved'
  drawerOpen.value = true
}

async function copyLocation(issue: Issue) {
  const loc = issue.line ? `${issue.file}:${issue.line}` : issue.file
  try {
    await navigator.clipboard.writeText(loc)
    ElMessage.success(t('issue.copiedLocation'))
  } catch {
    ElMessage.info(loc)
  }
}

function openTriageDialog(issue: Issue, mode: 'ignored' | 'false_positive') {
  triageTarget.value = issue
  triageMode.value = mode
  triageOpen.value = true
}

async function setIssueStatus(
  issue: Issue,
  status: 'ignored' | 'false_positive' | 'open',
  note?: string,
) {
  try {
    const updated = await issueApi.setStatus(issue.id, status, note)
    ElMessage.success(
      status === 'open' ? t('issue.reopened') : t('issue.markedAs', { status: statusLabel(status) }),
    )
    if (drawerIssue.value?.id === updated.id) {
      drawerIssue.value = updated
      if (status !== 'open') drawerOpen.value = false
    }
    await load()
    emit('triage-changed')
  } catch (error) {
    reportError(error, t('errors.updateIssue'))
  }
}

async function confirmTriage(note: string) {
  if (!triageTarget.value || triageSubmitting.value) return
  triageSubmitting.value = true
  try {
    await setIssueStatus(triageTarget.value, triageMode.value, note)
    triageOpen.value = false
  } finally {
    triageSubmitting.value = false
  }
}

async function copyFixPrompt(issue: Issue) {
  const text = buildFixPrompt(issue, locale.value)
  try {
    await navigator.clipboard.writeText(text)
    ElMessage.success(t('issue.copiedFixPrompt'))
  } catch {
    ElMessage.info(text)
  }
}
</script>

<template>
  <el-dialog
    v-model="visible"
    :title="t('diff.title')"
    width="min(1020px, 94vw)"
    append-to-body
    destroy-on-close
    class="fz-dialog diff-dialog"
  >
    <div v-loading="loading" class="diff-body">
      <template v-if="diff">
        <div class="diff-range-bar">
          <div class="range-endpoint">
            <span class="range-tag">{{ t('diff.baselineLabel') }}</span>
            <span class="range-time">{{ formatDate(diff.base.createdAt) }}</span>
            <code v-if="diff.base.branch" class="mono range-branch">{{ diff.base.branch }}</code>
          </div>
          <span class="range-arrow" aria-hidden="true">→</span>
          <div class="range-endpoint">
            <span class="range-tag range-tag-target">{{ t('diff.targetLabel') }}</span>
            <span class="range-time">{{ formatDate(diff.target.createdAt) }}</span>
            <code v-if="diff.target.branch" class="mono range-branch">{{ diff.target.branch }}</code>
          </div>
        </div>

        <aside v-if="hasWarning" class="notice notice-warn diff-warn">
          <span class="notice-mark" aria-hidden="true">
            <svg viewBox="0 0 16 16" width="16" height="16">
              <path d="M8 1.8 15 14H1z" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linejoin="round" />
              <path d="M8 6.2v3.4" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" />
              <circle cx="8" cy="11.7" r="0.95" fill="currentColor" />
            </svg>
          </span>
          <div class="notice-body">
            <p class="notice-title">{{ t('diff.warningTitle') }}</p>
            <p v-if="!diff.analyzersMatch" class="notice-text">{{ t('diff.warningAnalyzers') }}</p>
            <div v-if="diff.addedAnalyzers?.length || diff.removedAnalyzers?.length" class="analyzer-diff-pills">
              <span v-for="name in diff.addedAnalyzers ?? []" :key="`add-${name}`" class="an-pill an-pill-add">
                + {{ name }}
              </span>
              <span v-for="name in diff.removedAnalyzers ?? []" :key="`rem-${name}`" class="an-pill an-pill-rem">
                - {{ name }}
              </span>
            </div>
            <p v-if="(diff.base.scope ?? 'full') !== (diff.target.scope ?? 'full')" class="notice-text">
              {{ t('diff.warningScope') }}
            </p>
            <p v-if="diff.base.incomplete || diff.target.incomplete" class="notice-text">
              {{ t('diff.warningIncomplete') }}
            </p>
          </div>
        </aside>

        <section class="fz-group delta-grid">
          <div class="delta-card">
            <span class="delta-label">{{ t('project.statScore') }}</span>
            <div class="delta-values">
              <span :class="['delta-val', scoreClass(diff.base.score)]">{{ diff.base.score.toFixed(1) }}</span>
              <span class="delta-sep">→</span>
              <span :class="['delta-val', scoreClass(diff.target.score)]">{{ diff.target.score.toFixed(1) }}</span>
              <span :class="['delta-pill', `tone-${deltaTone(diff.delta.score, true)}`]">
                {{ signedNum(diff.delta.score, 1) }}
              </span>
            </div>
          </div>

          <div class="delta-card">
            <span class="delta-label">{{ t('project.colGate') }}</span>
            <div class="delta-values">
              <el-tag :type="statusTagType(diff.base.gateStatus)" size="small" effect="plain">
                {{ t(`gate.${diff.base.gateStatus || 'skipped'}`) }}
              </el-tag>
              <span class="delta-sep">→</span>
              <el-tag :type="statusTagType(diff.target.gateStatus)" size="small" effect="plain">
                {{ t(`gate.${diff.target.gateStatus || 'skipped'}`) }}
              </el-tag>
            </div>
          </div>

          <div class="delta-card">
            <span class="delta-label">{{ t('diff.activeIssues') }}</span>
            <div class="delta-values">
              <span class="delta-val">{{ diff.base.totalIssues }}</span>
              <span class="delta-sep">→</span>
              <span class="delta-val">{{ diff.target.totalIssues }}</span>
              <span :class="['delta-pill', `tone-${deltaTone(diff.delta.totalIssues, false)}`]">
                {{ signedNum(diff.delta.totalIssues) }}
              </span>
            </div>
            <div class="delta-sub">
              <span class="sub-added">+{{ diff.addedCount }} {{ t('diff.shortAdded') }}</span>
              <span>·</span>
              <span class="sub-resolved">-{{ diff.resolvedCount }} {{ t('diff.shortResolved') }}</span>
              <template v-if="diff.delta.suppressedIssues !== 0">
                <span>·</span>
                <span class="muted">
                  {{ t('diff.suppressedDelta', { delta: signedNum(diff.delta.suppressedIssues) }) }}
                </span>
              </template>
            </div>
          </div>

          <div class="delta-card delta-metrics">
            <span class="delta-label">{{ t('diff.metricsLabel') }}</span>
            <div class="metric-chips">
              <span class="metric-chip">
                <span class="muted">{{ t('project.statComplexity') }}</span>
                <strong class="mono">{{ signedNum(diff.delta.avgComplexity, 1) }}</strong>
              </span>
              <span class="metric-chip">
                <span class="muted">{{ t('project.mWorst') }}</span>
                <strong class="mono">{{ signedNum(diff.delta.maxComplexity) }}</strong>
              </span>
              <span class="metric-chip">
                <span class="muted">{{ t('project.statDuplication') }}</span>
                <strong class="mono">{{ signedNum(diff.delta.duplication, 1) }}%</strong>
              </span>
              <span v-if="diff.delta.coverage !== 0" class="metric-chip">
                <span class="muted">{{ t('project.statCoverage') }}</span>
                <strong class="mono">{{ signedNum(diff.delta.coverage, 1) }}%</strong>
              </span>
              <span class="metric-chip">
                <span class="muted">{{ t('project.mCodeLines') }}</span>
                <strong class="mono">{{ signedNum(diff.delta.codeLines) }}</strong>
              </span>
            </div>
          </div>
        </section>

        <div class="diff-tabs-bar">
          <SegmentedSwitch v-model="tab" :options="tabOptions" size="sm" />
          <span v-if="activeIssues.length < activeTotal" class="muted truncate-note">
            {{ t('diff.truncatedNote', { shown: activeIssues.length, total: activeTotal }) }}
          </span>
        </div>

        <div ref="listShellRef" class="diff-list-shell">
          <Transition
            name="fz-swap"
            mode="out-in"
            @before-leave="onListBeforeLeave"
            @enter="onListEnter"
            @after-enter="onListAfterEnter"
          >
            <div :key="tab" class="diff-list-wrap">
              <div v-if="activeIssues.length === 0" class="diff-empty">
                <p class="diff-empty-text">
                  {{
                    tab === 'added'
                      ? t('diff.emptyAdded')
                      : tab === 'resolved'
                        ? t('diff.emptyResolved')
                        : t('diff.emptyPersisted')
                  }}
                </p>
              </div>

              <div v-else class="diff-issue-list">
                <div
                  v-for="iss in activeIssues"
                  :key="iss.id"
                  class="diff-issue-row"
                  @click="openIssueDrawer(iss)"
                >
                  <div class="diff-issue-main">
                    <div class="diff-issue-head">
                      <span :class="severityClass(iss.severity)">{{ severityLabel(iss.severity) }}</span>
                      <span class="diff-issue-rule">{{ iss.rule }}</span>
                      <el-tag size="small" effect="plain">{{ iss.analyzer }}</el-tag>
                      <code v-if="iss.file" class="mono diff-issue-loc">
                        {{ truncate(iss.file, 52) }}<template v-if="iss.line">:{{ iss.line }}</template>
                      </code>
                    </div>
                    <p class="diff-issue-msg">{{ iss.message }}</p>
                  </div>
                  <div class="diff-issue-actions" @click.stop>
                    <el-button
                      v-if="tab !== 'resolved'"
                      size="small"
                      text
                      :icon="'CopyDocument'"
                      @click="copyFixPrompt(iss)"
                    >
                      {{ t('issue.copyFixPrompt') }}
                    </el-button>
                    <el-button size="small" text @click="openIssueDrawer(iss)">
                      {{ t('diff.openDetail') }}
                    </el-button>
                  </div>
                </div>
              </div>
            </div>
          </Transition>
        </div>
      </template>

      <el-empty v-else-if="!loading" :description="t('diff.noData')" />
    </div>
  </el-dialog>

  <IssueDetailDrawer
    v-model:open="drawerOpen"
    :issue="displayDrawerIssue"
    :same-rule-count="0"
    :read-only="drawerReadOnly"
    hide-related
    @copy-location="copyLocation"
    @copy-fix-prompt="copyFixPrompt"
    @triage="openTriageDialog"
    @set-status="setIssueStatus"
  />

  <IssueTriageDialog
    v-model:open="triageOpen"
    :mode="triageMode"
    :issue="triageTarget"
    :loading="triageSubmitting"
    @confirm="confirmTriage"
  />
</template>

<style scoped>
.diff-body {
  display: flex;
  flex-direction: column;
  gap: var(--s-md);
  min-height: 220px;
}

.diff-range-bar {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--s-xs);
  padding: 10px 12px;
  border: 1px solid var(--border);
  border-radius: var(--r-md);
  background: var(--bg-sunken);
  font-size: 13px;
}

.range-endpoint {
  display: inline-flex;
  align-items: center;
  gap: 8px;
}

.range-tag {
  padding: 1px 8px;
  border-radius: var(--r-pill);
  font-size: 11px;
  font-weight: 600;
  background: var(--surface-strong);
  color: var(--text-muted);
}

.range-tag-target {
  background: var(--accent-soft, rgba(59, 130, 246, 0.14));
  color: var(--accent);
}

.range-time {
  font-weight: 600;
  color: var(--text);
}

.range-branch {
  font-size: 11.5px;
  color: var(--text-muted);
}

.range-arrow {
  color: var(--text-soft);
  font-weight: 700;
  padding: 0 4px;
}

.diff-warn {
  margin: 0;
}

.analyzer-diff-pills {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  margin-top: 6px;
}

.an-pill {
  display: inline-flex;
  align-items: center;
  padding: 1px 8px;
  border-radius: var(--r-pill);
  font-size: 11.5px;
  font-family: var(--font-mono);
}

.an-pill-add {
  background: var(--sev-ok-bg);
  color: var(--sev-ok);
}

.an-pill-rem {
  background: var(--sev-warning-bg);
  color: var(--sev-warning);
}

.delta-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(200px, 1fr));
  gap: var(--s-md);
}

.delta-card {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.delta-label {
  font-size: 11.5px;
  font-weight: 600;
  letter-spacing: 0.04em;
  text-transform: uppercase;
  color: var(--text-muted);
}

.delta-values {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px;
}

.delta-val {
  font-size: 18px;
  font-weight: 700;
  line-height: 1.2;
}

.delta-sep {
  color: var(--text-soft);
  font-size: 13px;
}

.delta-pill {
  padding: 1px 8px;
  border-radius: var(--r-pill);
  font-size: 12px;
  font-weight: 700;
  font-family: var(--font-mono);
}

.tone-good {
  background: var(--sev-ok-bg);
  color: var(--sev-ok);
}

.tone-bad {
  background: var(--sev-critical-bg);
  color: var(--sev-critical);
}

.tone-flat {
  background: var(--surface-strong);
  color: var(--text-muted);
}

.delta-sub {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px;
  font-size: 12px;
}

.sub-added {
  color: var(--sev-critical);
  font-weight: 600;
}

.sub-resolved {
  color: var(--sev-ok);
  font-weight: 600;
}

.metric-chips {
  display: flex;
  flex-wrap: wrap;
  gap: 6px 10px;
  font-size: 12px;
}

.metric-chip {
  display: inline-flex;
  align-items: center;
  gap: 4px;
}

.diff-tabs-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: var(--s-xs);
}

.truncate-note {
  font-size: 12px;
}

.diff-list-shell {
  border: 1px solid var(--border);
  border-radius: var(--r-md);
  background: var(--bg);
  overflow: hidden;
  transition: height 0.24s cubic-bezier(0.16, 1, 0.3, 1);
}

.diff-list-wrap {
  max-height: 46vh;
  overflow-y: auto;
}

.diff-empty {
  padding: 36px var(--s-lg);
  text-align: center;
}

.diff-empty-text {
  margin: 0;
  font-size: 13.5px;
  color: var(--text-muted);
}

.diff-issue-list {
  display: flex;
  flex-direction: column;
}

.diff-issue-row {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: var(--s-sm);
  padding: 10px 14px;
  border-bottom: 1px solid var(--border);
  cursor: pointer;
  transition: background-color 0.14s var(--ease-out);
}

.diff-issue-row:last-child {
  border-bottom: 0;
}

.diff-issue-row:hover {
  background: var(--surface-card);
}

.diff-issue-main {
  min-width: 0;
  flex: 1;
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.diff-issue-head {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px;
}

.diff-issue-rule {
  font-weight: 600;
  font-size: 13px;
  color: var(--text);
}

.diff-issue-loc {
  font-size: 12px;
  color: var(--text-muted);
  word-break: break-all;
}

.diff-issue-msg {
  margin: 0;
  font-size: 13px;
  line-height: 1.5;
  color: var(--text);
}

.diff-issue-actions {
  display: flex;
  align-items: center;
  gap: 2px;
  flex-shrink: 0;
}
</style>
