<script setup lang="ts">
// 规则列表：筛选、启停切换、删除确认，新建与编辑表单委托给 RuleFormDialog
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import { useI18n } from 'vue-i18n'

import { reportError, ruleApi } from '@/api/client'
import type { Rule, Severity } from '@/api/types'
import { SEVERITY_ORDER, severityClass } from '@/api/format'
import { useFormat } from '@/composables/useFormat'
import { localizeRuleText } from '@/locales/ruleText'
import { useConfirmDialog } from '@/composables/useConfirmDialog'
import ConfirmDialog from '@/components/ConfirmDialog.vue'
import RuleFormDialog from '@/components/rules/RuleFormDialog.vue'

type SourceFilter = 'all' | 'builtin' | 'custom'

const SOURCE_OPTIONS: Array<{ value: SourceFilter; labelKey: string }> = [
  { value: 'all', labelKey: 'rulesView.filterAll' },
  { value: 'builtin', labelKey: 'rulesView.filterBuiltin' },
  { value: 'custom', labelKey: 'rulesView.filterCustom' },
]

const { t, locale } = useI18n()

const { severityLabel } = useFormat()
const { state: confirmState, ask: askConfirm, settle: settleConfirm } = useConfirmDialog()

const loading = ref(true)
const rules = ref<Rule[]>([])
const search = ref('')
const debouncedSearch = ref('')
let searchTimer: ReturnType<typeof setTimeout> | undefined
watch(search, (value) => {
  clearTimeout(searchTimer)
  searchTimer = setTimeout(() => {
    debouncedSearch.value = value
  }, 150)
})
const severityFilter = ref<Severity[]>([])
const sourceFilter = ref<SourceFilter>('all')

const sourceGroupRef = ref<HTMLElement | null>(null)
const sourceBtnRefs = new Map<SourceFilter, HTMLButtonElement>()
const sourceThumb = ref({ x: 0, w: 0 })
const sourceThumbReady = ref(false)
let thumbReadyRaf = 0
let sourceResizeObserver: ResizeObserver | null = null

const tableAnimClass = ref('')
let tableAnimParity = 0
let tableAnimTimer: ReturnType<typeof setTimeout> | undefined

function setSourceBtnRef(value: SourceFilter, el: unknown) {
  if (el instanceof HTMLButtonElement) {
    sourceBtnRefs.set(value, el)
  } else {
    sourceBtnRefs.delete(value)
  }
}

function syncSourceThumb() {
  const activeEl = sourceBtnRefs.get(sourceFilter.value)
  if (!activeEl) return
  sourceThumb.value = {
    x: activeEl.offsetLeft,
    w: activeEl.offsetWidth,
  }
  if (!sourceThumbReady.value && activeEl.offsetWidth > 0) {
    cancelAnimationFrame(thumbReadyRaf)
    thumbReadyRaf = requestAnimationFrame(() => {
      sourceThumbReady.value = true
    })
  }
}

const sourceThumbStyle = computed(() => ({
  width: `${sourceThumb.value.w}px`,
  transform: `translate3d(${sourceThumb.value.x}px, 0, 0)`,
  opacity: sourceThumb.value.w > 0 ? 1 : 0,
}))

function selectSource(next: SourceFilter) {
  if (next === sourceFilter.value) return
  const prevIdx = SOURCE_OPTIONS.findIndex((o) => o.value === sourceFilter.value)
  const nextIdx = SOURCE_OPTIONS.findIndex((o) => o.value === next)
  const dir = nextIdx >= prevIdx ? 'right' : 'left'
  sourceFilter.value = next
  tableAnimParity = 1 - tableAnimParity
  const slot = tableAnimParity ? 'a' : 'b'
  tableAnimClass.value = `is-slide-${dir}-${slot}`
  clearTimeout(tableAnimTimer)
  tableAnimTimer = setTimeout(() => {
    tableAnimClass.value = ''
  }, 320)
  syncSourceThumb()
}

function onSourceKeydown(event: KeyboardEvent) {
  if (event.key !== 'ArrowRight' && event.key !== 'ArrowLeft') return
  event.preventDefault()
  const idx = SOURCE_OPTIONS.findIndex((o) => o.value === sourceFilter.value)
  const step = event.key === 'ArrowRight' ? 1 : -1
  const next = SOURCE_OPTIONS[(idx + step + SOURCE_OPTIONS.length) % SOURCE_OPTIONS.length]
  if (next) {
    selectSource(next.value)
    sourceBtnRefs.get(next.value)?.focus()
  }
}

function onTableAnimationEnd(event: AnimationEvent) {
  if (event.animationName.startsWith('rules-slide-')) {
    clearTimeout(tableAnimTimer)
    tableAnimClass.value = ''
  }
}

watch(locale, () => {
  void nextTick(syncSourceThumb)
})

const dialogOpen = ref(false)
const editingRule = ref<Rule | null>(null)

// 自定义规则保留用户输入的原文，只有内置规则套用目录文案
const displayRules = computed(() =>
  rules.value.map((rule) => (rule.builtin ? localizeRuleText(rule) : rule)),
)

const filtered = computed(() => {
  const q = debouncedSearch.value.trim().toLowerCase()
  return displayRules.value.filter((rule) => {
    if (sourceFilter.value === 'builtin' && !rule.builtin) return false
    if (sourceFilter.value === 'custom' && rule.builtin) return false
    if (severityFilter.value.length && !severityFilter.value.includes(rule.severity)) return false
    if (!q) return true
    return (
      rule.name.toLowerCase().includes(q) ||
      rule.message.toLowerCase().includes(q) ||
      (rule.patterns ?? []).some((p) => p.toLowerCase().includes(q))
    )
  })
})

const counts = computed(() => ({
  total: rules.value.length,
  builtin: rules.value.filter((r) => r.builtin).length,
  custom: rules.value.filter((r) => !r.builtin).length,
  disabled: rules.value.filter((r) => !r.enabled).length,
}))

async function load() {
  loading.value = true
  try {
    rules.value = await ruleApi.list()
  } catch (error) {
    reportError(error, t('errors.loadRules'))
  } finally {
    loading.value = false
  }
}

function openCreate() {
  editingRule.value = null
  dialogOpen.value = true
}

function openEdit(rule: Rule) {
  editingRule.value = rule
  dialogOpen.value = true
}

async function toggle(rule: Rule) {
  try {
    await ruleApi.toggle(rule.id, !rule.enabled)
    rule.enabled = !rule.enabled
    ElMessage.success(
      t('rulesView.toggled', {
        name: rule.name,
        state: rule.enabled ? t('rulesView.enabled') : t('rulesView.disabled'),
      }),
    )
  } catch (error) {
    reportError(error, t('errors.toggleRule'))
  }
}

async function remove(rule: Rule) {
  const ok = await askConfirm({
    title: t('rulesView.deleteTitle'),
    body: t('rulesView.deleteBody', { name: rule.name }),
    warning: t('rulesView.deleteWarning'),
  })
  if (!ok) return

  try {
    await ruleApi.remove(rule.id)
    ElMessage.success(t('rulesView.deleted'))
    await load()
  } catch (error) {
    reportError(error, t('errors.deleteRule'))
  }
}

onMounted(() => {
  void load()
  void nextTick(syncSourceThumb)
  if (typeof ResizeObserver !== 'undefined' && sourceGroupRef.value) {
    sourceResizeObserver = new ResizeObserver(syncSourceThumb)
    sourceResizeObserver.observe(sourceGroupRef.value)
  }
})

onBeforeUnmount(() => {
  clearTimeout(searchTimer)
  clearTimeout(tableAnimTimer)
  cancelAnimationFrame(thumbReadyRaf)
  sourceResizeObserver?.disconnect()
  sourceResizeObserver = null
})
</script>

<template>
  <div class="rules">
    <div class="head" v-reveal>
      <div class="page-head">
        <h1 class="page-title">{{ t('nav.rules') }}</h1>
        <p class="page-sub">{{ t('rulesView.intro') }}</p>
        <p class="page-sub stat-line">
          {{
            t('rulesView.counts', {
              total: counts.total,
              builtin: counts.builtin,
              custom: counts.custom,
              disabled: counts.disabled,
            })
          }}
        </p>
      </div>
      <el-button type="primary" class="soda" :icon="'Plus'" @click="openCreate">
        {{ t('rulesView.newRule') }}
      </el-button>
    </div>

    <div class="toolbar" v-reveal>
      <el-input
        v-model="search"
        :placeholder="t('rulesView.searchPlaceholder')"
        clearable
        class="search"
        :prefix-icon="'Search'"
      />
      <el-select
        v-model="severityFilter"
        multiple
        collapse-tags
        :placeholder="t('rulesView.severityPlaceholder')"
        class="filter"
        clearable
      >
        <el-option v-for="sev in SEVERITY_ORDER" :key="sev" :label="severityLabel(sev)" :value="sev" />
      </el-select>
      <div
        ref="sourceGroupRef"
        class="source-filter"
        role="radiogroup"
        :aria-label="t('nav.rules')"
        @keydown="onSourceKeydown"
      >
        <span
          class="source-thumb"
          :class="{ 'is-ready': sourceThumbReady }"
          :style="sourceThumbStyle"
          aria-hidden="true"
        />
        <button
          v-for="option in SOURCE_OPTIONS"
          :key="option.value"
          :ref="(el) => setSourceBtnRef(option.value, el)"
          type="button"
          role="radio"
          class="source-btn"
          :class="{ 'is-active': sourceFilter === option.value }"
          :aria-checked="sourceFilter === option.value"
          :tabindex="sourceFilter === option.value ? 0 : -1"
          @click="selectSource(option.value)"
        >
          {{ t(option.labelKey) }}
        </button>
      </div>
    </div>

    <!-- v-reveal 套在外层，不能挂在 <el-table> 上，原因见 ProjectsView 同处 -->
    <div v-reveal @animationend="onTableAnimationEnd">
      <el-table
        v-loading="loading"
        :data="filtered"
        row-key="id"
        size="small"
        class="table-card rules-table"
        :class="tableAnimClass"
        :empty-text="t('rulesView.empty')"
      >
        <el-table-column :label="t('rulesView.colOn')" width="62">
          <template #default="{ row }">
            <el-switch :model-value="row.enabled" size="small" @change="toggle(row)" />
          </template>
        </el-table-column>

        <el-table-column :label="t('rulesView.colRule')" min-width="200">
          <template #default="{ row }">
            <div class="rule-name">
              <span>{{ row.name }}</span>
              <el-tag v-if="row.builtin" size="small" effect="plain" type="info">
                {{ t('rulesView.tagBuiltin') }}
              </el-tag>
              <el-tag v-if="row.requireLoop" size="small" effect="plain" class="scope-tag">
                {{ t('rulesView.tagLoopsOnly') }}
              </el-tag>
            </div>
            <div v-if="row.message" class="muted message">{{ row.message }}</div>
          </template>
        </el-table-column>

        <el-table-column :label="t('rulesView.colSeverity')" width="104">
          <template #default="{ row }">
            <span :class="severityClass(row.severity)">{{ severityLabel(row.severity) }}</span>
          </template>
        </el-table-column>

        <el-table-column :label="t('rulesView.colPatterns')" min-width="200">
          <template #default="{ row }">
            <div v-for="(pattern, index) in (row.patterns ?? []).slice(0, 2)" :key="index" class="mono pattern">
              {{ pattern }}
            </div>
            <div v-if="(row.patterns ?? []).length > 2" class="muted more">
              {{ t('rulesView.morePatterns', { count: (row.patterns ?? []).length - 2 }) }}
            </div>
          </template>
        </el-table-column>

        <el-table-column :label="t('rulesView.colScope')" min-width="130">
          <template #default="{ row }">
            <span class="muted mono scope">{{ (row.paths ?? ['**/*.go']).join(', ') }}</span>
          </template>
        </el-table-column>

        <el-table-column :label="t('issue.colActions')" width="64">
          <template #default="{ row }">
            <!-- 竖排而不是并排：两个图标按钮横放要占掉一整个列宽，
                 竖排只占一个按钮的宽度，操作列因此从 104px 收到 64px。
                 内置规则只有编辑一个按钮，加 `is-single` 让它垂直居中，
                 不会因为放不下第二行而被顶到上面。 -->
            <div class="row-actions" :class="{ 'is-single': row.builtin }">
              <el-button
                size="small"
                text
                :icon="'Edit'"
                @click="openEdit(row)"
                :aria-label="t('rulesView.editRule')"
              />
              <el-button
                v-if="!row.builtin"
                size="small"
                text
                type="danger"
                :icon="'Delete'"
                @click="remove(row)"
                :aria-label="t('rulesView.deleteRule')"
              />
            </div>
          </template>
        </el-table-column>
      </el-table>
    </div>

    <RuleFormDialog
      v-model:open="dialogOpen"
      :rule="editingRule"
      @saved="load"
    />

    <ConfirmDialog :state="confirmState" @settle="settleConfirm" />
  </div>
</template>

<style scoped>
.rules {
  display: flex;
  flex-direction: column;
  gap: var(--s-md);
}

.head {
  display: flex;
  align-items: flex-end;
  justify-content: space-between;
  gap: var(--s-md);
}

/* 页头自带下边距，这里不要再叠一层，外层 .rules 的 gap 负责间距 */
.head .page-head {
  margin-bottom: 0;
}

/* 说明和统计分两行：合并成一行时，说明本身要换行，
   统计就被挤到第二行的行尾，读起来像句子的一部分。
   分开之后统计单独成行，字号再小一档，形成「标题 → 说明 → 计数」的层次。 */
.stat-line {
  margin-top: 2px;
  font-size: 12px;
  color: var(--text-soft);
}

.toolbar {
  display: flex;
  flex-wrap: wrap;
  gap: var(--s-xs);
  align-items: center;
}

.search {
  flex: 1 1 280px;
  min-width: 200px;
}

.filter {
  width: 150px;
}

.source-filter {
  position: relative;
  display: inline-flex;
  align-items: center;
  height: 32px;
  padding: 2px;
  border-radius: var(--r-pill);
  background: var(--bg-sunken);
  border: 1px solid var(--card-line);
  flex: 0 0 auto;
  user-select: none;
  isolation: isolate;
}

.source-thumb {
  position: absolute;
  top: 2px;
  left: 0;
  height: 26px;
  border-radius: var(--r-pill);
  background: var(--accent);
  box-shadow: 0 1px 3px rgba(0, 0, 0, 0.14);
  pointer-events: none;
  z-index: 0;
}

.source-thumb.is-ready {
  transition:
    transform 0.28s cubic-bezier(0.34, 1.24, 0.64, 1),
    width 0.28s cubic-bezier(0.34, 1.24, 0.64, 1);
}

.source-btn {
  position: relative;
  z-index: 1;
  height: 26px;
  padding: 0 14px;
  border: 0;
  border-radius: var(--r-pill);
  background: transparent;
  color: var(--text-muted);
  font: inherit;
  font-size: 13px;
  font-weight: 500;
  line-height: 1;
  white-space: nowrap;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  cursor: pointer;
  transition:
    color 0.2s var(--ease-out),
    transform 0.14s var(--ease-out);
}

.source-btn:hover:not(.is-active) {
  color: var(--text);
}

.source-btn:active {
  transform: scale(0.95);
}

.source-btn:focus-visible {
  outline: 2px solid var(--accent);
  outline-offset: 1px;
}

.source-btn.is-active {
  color: var(--on-accent);
}

.rules-table.is-slide-right-a :deep(.el-table__body-wrapper) {
  animation: rules-slide-from-right-a 0.26s var(--ease-out);
}

.rules-table.is-slide-right-b :deep(.el-table__body-wrapper) {
  animation: rules-slide-from-right-b 0.26s var(--ease-out);
}

.rules-table.is-slide-left-a :deep(.el-table__body-wrapper) {
  animation: rules-slide-from-left-a 0.26s var(--ease-out);
}

.rules-table.is-slide-left-b :deep(.el-table__body-wrapper) {
  animation: rules-slide-from-left-b 0.26s var(--ease-out);
}

@keyframes rules-slide-from-right-a {
  0% {
    opacity: 0;
    transform: translate3d(18px, 0, 0);
  }
  100% {
    opacity: 1;
    transform: translate3d(0, 0, 0);
  }
}

@keyframes rules-slide-from-right-b {
  0% {
    opacity: 0;
    transform: translate3d(18px, 0, 0);
  }
  100% {
    opacity: 1;
    transform: translate3d(0, 0, 0);
  }
}

@keyframes rules-slide-from-left-a {
  0% {
    opacity: 0;
    transform: translate3d(-18px, 0, 0);
  }
  100% {
    opacity: 1;
    transform: translate3d(0, 0, 0);
  }
}

@keyframes rules-slide-from-left-b {
  0% {
    opacity: 0;
    transform: translate3d(-18px, 0, 0);
  }
  100% {
    opacity: 1;
    transform: translate3d(0, 0, 0);
  }
}

@media (prefers-reduced-motion: reduce) {
  .source-thumb,
  .source-btn {
    transition: none;
  }
  .rules-table.is-slide-right-a :deep(.el-table__body-wrapper),
  .rules-table.is-slide-right-b :deep(.el-table__body-wrapper),
  .rules-table.is-slide-left-a :deep(.el-table__body-wrapper),
  .rules-table.is-slide-left-b :deep(.el-table__body-wrapper) {
    animation: none;
  }
}

.rule-name {
  display: flex;
  align-items: center;
  gap: var(--s-xxs);
  flex-wrap: wrap;
}

/* 操作列竖排。两个按钮之间没有竖直方向的间距，
 * 只靠按钮自身的 24px 高度把上下界线分开，行高因此不会被撑大。
 *
 * Element Plus 给相邻按钮加了 `.el-button + .el-button { margin-left: 12px }`，
 * 那是横向排列用的。竖排时它会把第二个按钮往右推 12px，看起来和第一个错开，
 * 所以这里清零。 */
.row-actions {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 0;
  line-height: 1;
}

.row-actions .el-button + .el-button {
  margin-left: 0;
}

/* 内置规则只有一个按钮，独占一列会贴在最上面，居中后才和多按钮状态对齐 */
.row-actions.is-single {
  justify-content: center;
}

.row-actions .el-button {
  margin: 0;
  height: 24px;
  padding: 0 4px;
}

.scope-tag {
  font-size: 10px;
}

.message {
  font-size: 12px;
  margin-top: 2px;
}

.pattern {
  font-size: 11.5px;
  word-break: break-all;
  color: var(--text);
}

.more,
.scope {
  font-size: 11px;
}

/* 路径可能拼成一长串，窄列里必须允许断开，否则会撑宽单元格、把表格推出容器 */
.scope {
  display: block;
  word-break: break-all;
}

@media (max-width: 760px) {
  .head {
    flex-direction: column;
  }
}
</style>
