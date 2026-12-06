<script setup lang="ts">
// 项目列表：拖拽排序、互斥批量管理栏、实时扫描状态与操作入口，表单向导委托给 ProjectFormDialog
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage, type TableInstance } from 'element-plus'
import { useI18n } from 'vue-i18n'

import { projectApi, reportError } from '@/api/client'
import type { Analysis, ProjectSummary } from '@/api/types'
import { scoreClass, statusTagType } from '@/api/format'
import { useFormat } from '@/composables/useFormat'
import { useScanEvents } from '@/composables/useScanEvents'
import { useConfirmDialog } from '@/composables/useConfirmDialog'
import ConfirmDialog from '@/components/ConfirmDialog.vue'
import ProjectFormDialog from '@/components/project/ProjectFormDialog.vue'
import { useSystemStore } from '@/stores/system'
import { useScanStore } from '@/stores/scan'

const router = useRouter()
const { t } = useI18n()

const { formatRelative, projectLanguageLabel, projectModulesTooltip } = useFormat()
const systemStore = useSystemStore()
const scanStore = useScanStore()
const { state: confirmState, ask: askConfirm, settle: settleConfirm } = useConfirmDialog()

const loading = ref(true)
const projects = ref<ProjectSummary[]>([])

const dialogOpen = ref(false)
const editingProject = ref<ProjectSummary | null>(null)

// load 拉取项目列表与系统分析器状态，并同步清理已失效的勾选 ID
async function load() {
  loading.value = true
  try {
    const [list] = await Promise.all([projectApi.list(), systemStore.fetch()])
    projects.value = list
    scanStore.syncFromProjects(list)
    pruneSelection(list)
  } catch (error) {
    reportError(error, t('errors.loadProjects'))
  } finally {
    loading.value = false
  }
}

function openCreate() {
  editingProject.value = null
  dialogOpen.value = true
}

function openEdit(project: ProjectSummary) {
  editingProject.value = project
  dialogOpen.value = true
}

async function remove(project: ProjectSummary) {
  const ok = await askConfirm({
    title: t('projectsView.deleteTitle'),
    body: t('projectsView.deleteBody', { name: project.name }),
    warning: t('projectsView.deleteWarning'),
  })
  if (!ok) return

  try {
    await projectApi.remove(project.id)
    ElMessage.success(t('projectsView.deleted'))
    await load()
  } catch (error) {
    reportError(error, t('errors.deleteProject'))
  }
}

// 正在进行中的分析，列表在这一列显示扫描中而不是时间
// canceling 也算：取消信号发出后分析器还没退出，项目仍占着队列
function isScanning(p: ProjectSummary): boolean {
  const st = p.inFlight?.status
  return st === 'pending' || st === 'running' || st === 'canceling'
}

// 引擎推的 stage 是带空格的英文短语，分析器阶段则是工具名。前者走翻译表，
// 后者原样显示：工具名就是用户要去搜的东西，翻译了反而找不到
const scanStageKeys: Record<string, string> = {
  starting: 'scanStageStarting',
  'preparing sources': 'scanStagePreparing',
  'indexing files': 'scanStageIndexing',
  'saving results': 'scanStageSaving',
  scoring: 'scanStageScoring',
}

function scanStageText(p: ProjectSummary): string {
  const stage = p.inFlight?.stage ?? ''
  const percent = p.inFlight?.progress ?? 0
  const key = scanStageKeys[stage]
  const label = key ? t(`projectsView.${key}`) : stage || t('projectsView.scanning')
  return t('projectsView.scanProgressTip', { percent, stage: label })
}

// 缺失值不计入排序方向，用 sortable="custom" 自行排序
type SortField = 'name' | 'language' | 'source' | 'score' | 'issues' | 'lastScan' | 'gate'

const sortFieldLabelKeys: Record<SortField, string> = {
  name: 'projectsView.colName',
  language: 'projectsView.colLanguage',
  source: 'projectsView.colSource',
  score: 'projectsView.colScore',
  issues: 'projectsView.colIssues',
  lastScan: 'projectsView.colLastScan',
  gate: 'projectsView.colGate',
}

function sourceOf(p: ProjectSummary): string {
  return p.localPath || p.repoUrl || ''
}

function scanTime(p: ProjectSummary): number | null {
  if (!p.latest?.createdAt) return null
  const t = new Date(p.latest.createdAt).getTime()
  return Number.isNaN(t) ? null : t
}

// 失败在前、通过在后，未扫描与未跑门禁同权
function gateRank(latest: Analysis | undefined): number {
  switch (latest?.gateStatus) {
    case 'failed':
      return 0
    case 'passed':
      return 2
    default:
      return 1
  }
}

const sortKeys: Record<SortField, (p: ProjectSummary) => string | number | null> = {
  name: (p) => p.name,
  language: (p) => projectLanguageLabel(p),
  source: sourceOf,
  score: (p) => p.latest?.score ?? null,
  issues: (p) => p.latest?.totalIssues ?? null,
  lastScan: scanTime,
  gate: (p) => gateRank(p.latest),
}

const nullableFields: SortField[] = ['score', 'issues', 'lastScan']

function compareValues(a: string | number | null, b: string | number | null, field: SortField): number {
  if (nullableFields.includes(field)) {
    return (a as number) - (b as number)
  }
  return String(a).localeCompare(String(b))
}

function isMissing(value: string | number | null, field: SortField): boolean {
  return value === null && nullableFields.includes(field)
}

const sortField = ref<SortField | null>(null)
const sortOrder = ref<'ascending' | 'descending' | null>(null)

const isColumnSorted = computed(() => Boolean(sortField.value && sortOrder.value))
const sortedColumnLabel = computed(() =>
  sortField.value ? t(sortFieldLabelKeys[sortField.value]) : '',
)

// 相等时用 name 兜底，否则重排时行会跳位
const sortedProjects = computed(() => {
  const field = sortField.value
  const order = sortOrder.value
  if (!field || !order) return projects.value

  const dir = order === 'ascending' ? 1 : -1
  const key = sortKeys[field]

  return [...projects.value].sort((a, b) => {
    const ka = key(a)
    const kb = key(b)

    // 缺失值固定沉底，不随 dir 翻转
    const aMissing = isMissing(ka, field)
    const bMissing = isMissing(kb, field)
    if (aMissing || bMissing) {
      if (aMissing && bMissing) return a.name.localeCompare(b.name)
      return aMissing ? 1 : -1
    }

    const result = compareValues(ka, kb, field)
    return result !== 0 ? result * dir : a.name.localeCompare(b.name)
  })
})

function onSortChange({ prop, order }: { prop: string | null; order: string | null }) {
  sortField.value = (prop as SortField) ?? null
  sortOrder.value = (order as 'ascending' | 'descending' | null) ?? null
}

// clearColumnSort 清除表头列排序状态并恢复自定义拖拽顺序
function clearColumnSort() {
  sortField.value = null
  sortOrder.value = null
  tableRef.value?.clearSort()
}

// ---------------------------------------------------------------------------
// 方案 6A：左侧单槽位互斥切换（默认拖拽手柄 + 长按拖动，点「批量管理」切为复选框）
// ---------------------------------------------------------------------------

// 正则和提示文案必须引用同一个常量
const DELETE_CONFIRM_WORD = 'DELETE'

const tableRef = ref<TableInstance>()
const tableWrapRef = ref<HTMLElement>()
const bulkMode = ref(false)
const selectedIds = ref<Set<string>>(new Set())
const deleting = ref(false)

const selected = computed(() => projects.value.filter((p) => selectedIds.value.has(p.id)))
const isAllSelected = computed(
  () => projects.value.length > 0 && selected.value.length === projects.value.length,
)
const isIndeterminate = computed(
  () => selected.value.length > 0 && selected.value.length < projects.value.length,
)

// pruneSelection 在项目列表刷新后移除已不存在的勾选 ID，列表清空时自动退出批量管理
function pruneSelection(list: ProjectSummary[]) {
  const valid = new Set(list.map((p) => p.id))
  const next = new Set<string>()
  for (const id of selectedIds.value) {
    if (valid.has(id)) next.add(id)
  }
  selectedIds.value = next
  if (list.length === 0 && bulkMode.value) {
    bulkMode.value = false
  }
}

// toggleBulkMode 切换批量管理模式，退出时清空勾选状态
function toggleBulkMode() {
  cleanupDragSession()
  bulkMode.value = !bulkMode.value
  if (!bulkMode.value) {
    clearSelection()
  }
}

// clearSelection 清空当前批量勾选的项目集合
function clearSelection() {
  selectedIds.value = new Set()
}

// toggleSelectAll 在批量管理模式下全选或清空当前可见项目
function toggleSelectAll(checked: string | number | boolean) {
  if (checked) {
    selectedIds.value = new Set(sortedProjects.value.map((p) => p.id))
  } else {
    selectedIds.value = new Set()
  }
}

// toggleSelectRow 切换单个项目的批量勾选状态
function toggleSelectRow(id: string, checked: string | number | boolean) {
  const next = new Set(selectedIds.value)
  if (checked) next.add(id)
  else next.delete(id)
  selectedIds.value = next
}

/* 批量栏的展开与收起
 *
 * height 从 auto 不能过渡到 0，浏览器只能直接跳到 0，看起来就是瞬间消失。
 * 所以每次先把当前高度量成像素值，再过渡到 0（或反过来），并在过渡结束后
 * 恢复 auto，内容变化时仍能自适应。
 */
const bulkSlot = ref<HTMLElement>()
const bulkVisible = ref(false)
const BULK_MS = 280
const BULK_EASE = 'cubic-bezier(.16, 1, .3, 1)'
let bulkToken = 0

async function expandBulk() {
  const token = ++bulkToken
  bulkVisible.value = true
  await nextTick()
  const el = bulkSlot.value
  if (!el || token !== bulkToken) return
  const h = el.getBoundingClientRect().height
  el.style.overflow = 'hidden'
  el.style.opacity = '0'
  el.style.marginTop = '0px'
  el.style.height = '0px'
  void el.offsetHeight

  el.style.transition = `height ${BULK_MS}ms ${BULK_EASE}, margin-top ${BULK_MS}ms ${BULK_EASE}, opacity 200ms ${BULK_EASE}`
  requestAnimationFrame(() => {
    el.style.height = h + 'px'
    el.style.marginTop = ''
    el.style.opacity = '1'
  })

  const done = (e: TransitionEvent) => {
    if (e.propertyName !== 'height') return
    el.removeEventListener('transitionend', done)
    if (token !== bulkToken) return
    el.style.height = ''
    el.style.overflow = ''
    el.style.marginTop = ''
  }
  el.addEventListener('transitionend', done)
}

function collapseBulk() {
  const token = ++bulkToken
  const el = bulkSlot.value
  if (!el) return
  const h = el.getBoundingClientRect().height
  const mt = parseFloat(getComputedStyle(el).marginTop) || 0

  el.style.height = h + 'px'
  el.style.marginTop = mt + 'px'
  el.style.overflow = 'hidden'
  void el.offsetHeight

  el.style.transition = `height ${BULK_MS}ms ${BULK_EASE}, margin-top ${BULK_MS}ms ${BULK_EASE}, opacity 200ms ${BULK_EASE}`
  requestAnimationFrame(() => {
    el.style.height = '0px'
    el.style.marginTop = '0px'
    el.style.opacity = '0'
  })
  const done = (e: TransitionEvent) => {
    if (e.propertyName !== 'height') return
    el.removeEventListener('transitionend', done)
    if (token !== bulkToken) return
    bulkVisible.value = false
    el.style.height = ''
    el.style.marginTop = ''
    el.style.overflow = ''
    el.style.opacity = ''
  }
  el.addEventListener('transitionend', done)
}

watch(
  () => bulkMode.value,
  (active) => {
    if (active) expandBulk()
    else collapseBulk()
  },
)

// 批量删除不可撤销，会连同分析历史和问题记录一起删掉
// 接口返回的 deleted 可能少于请求的 ID 数，需按实际数量报数
async function removeSelected() {
  const rows = selected.value
  if (!rows.length) return

  const names = rows.map((p) => p.name)
  const preview = names.slice(0, 5).join('、')
  const body = names.length > 5
    ? t('projectsView.deleteManyBodyMore', { names: preview, count: names.length })
    : t('projectsView.deleteManyBody', { names: preview })

  const ok = await askConfirm({
    title: t('projectsView.deleteManyTitle', { count: names.length }),
    body,
    warning: t('projectsView.deleteWarning'),
    confirmWord: DELETE_CONFIRM_WORD,
    confirmWordHint: t('projectsView.deleteManyConfirmError', { word: DELETE_CONFIRM_WORD }),
  })
  if (!ok) return

  deleting.value = true
  try {
    const deleted = await projectApi.removeMany(rows.map((p) => p.id))
    if (deleted.length === rows.length) {
      ElMessage.success(t('projectsView.deletedMany', { count: deleted.length }))
    } else {
      ElMessage.warning(
        t('projectsView.deletedManyPartial', { done: deleted.length, total: rows.length }),
      )
    }
    clearSelection()
    bulkMode.value = false
    await load()
  } catch (error) {
    reportError(error, t('errors.deleteProject'))
    // 请求可能已部分生效，失败后也要刷新
    await load()
  } finally {
    deleting.value = false
  }
}

// ---------------------------------------------------------------------------
// 拖拽排序（手柄即拖 + 整行 250ms 长按拖动 + 乐观更新持久化）
// ---------------------------------------------------------------------------

const LONG_PRESS_MS = 250
const LONG_PRESS_CANCEL_DIST = 6
const HANDLE_DRAG_DIST = 3

const savingOrder = ref(false)
const draggingId = ref<string | null>(null)
const pressingId = ref<string | null>(null)
const dragGhost = ref<{ name: string; color: string; x: number; y: number; width: number } | null>(
  null,
)
const dropIndicator = ref<{ top: number; left: number; width: number } | null>(null)

const canDrag = computed(
  () => !bulkMode.value && !isColumnSorted.value && projects.value.length > 1 && !savingOrder.value,
)

interface DragSession {
  fromIndex: number
  project: ProjectSummary
  isHandle: boolean
  active: boolean
  startX: number
  startY: number
  lastY: number
  toIndex: number
  tableLeft: number
  tableWidth: number
  timer: number | null
}

let dragSession: DragSession | null = null
let savedBodyUserSelect = ''
let savedBodyCursor = ''

// tableRowClass 为表格行附加拖拽源、长按反馈与可拖拽样式类
function tableRowClass({ row }: { row: ProjectSummary }): string {
  const classes: string[] = []
  if (canDrag.value) classes.push('is-draggable-row')
  if (draggingId.value === row.id) classes.push('is-drag-source')
  else if (pressingId.value === row.id) classes.push('is-long-pressing')
  return classes.join(' ')
}

// queryTableRows 返回当前表格 tbody 中与列表顺序一一对应的行节点
function queryTableRows(): HTMLElement[] {
  const wrap = tableWrapRef.value
  if (!wrap) return []
  return Array.from(wrap.querySelectorAll<HTMLElement>('tbody tr.el-table__row'))
}

// onTablePointerDown 响应拖动手柄按下或整行长按手势，避开链接与操作按钮防止误触
function onTablePointerDown(e: PointerEvent) {
  if (e.button !== 0 || !canDrag.value) return
  const target = e.target as HTMLElement | null
  if (!target) return
  const tr = target.closest<HTMLElement>('tbody tr.el-table__row')
  if (!tr) return

  const isHandle = Boolean(target.closest('.drag-handle'))
  if (!isHandle && target.closest('a, button, input, label, .el-checkbox, .actions')) {
    return
  }

  const rows = queryTableRows()
  const fromIndex = rows.indexOf(tr)
  const project = sortedProjects.value[fromIndex]
  if (fromIndex < 0 || !project) return

  cleanupDragSession()

  const tableRect = tableWrapRef.value?.getBoundingClientRect()
  const session: DragSession = {
    fromIndex,
    project,
    isHandle,
    active: false,
    startX: e.clientX,
    startY: e.clientY,
    lastY: e.clientY,
    toIndex: fromIndex,
    tableLeft: tableRect?.left ?? e.clientX,
    tableWidth: tableRect?.width ?? 480,
    timer: null,
  }
  dragSession = session

  if (isHandle) {
    e.preventDefault()
  } else {
    pressingId.value = project.id
    session.timer = window.setTimeout(() => {
      if (dragSession === session && !session.active) {
        activateDrag(session, session.lastY)
      }
    }, LONG_PRESS_MS)
  }

  window.addEventListener('pointermove', onWindowPointerMove)
  window.addEventListener('pointerup', onWindowPointerUp)
  window.addEventListener('pointercancel', onWindowPointerCancel)
}

// activateDrag 正式进入拖拽态，显示悬浮预览条与插入位置指示线并锁定页面选中
function activateDrag(session: DragSession, clientY: number) {
  session.active = true
  if (session.timer !== null) {
    window.clearTimeout(session.timer)
    session.timer = null
  }
  pressingId.value = null
  draggingId.value = session.project.id

  savedBodyUserSelect = document.body.style.userSelect
  savedBodyCursor = document.body.style.cursor
  document.body.style.userSelect = 'none'
  document.body.style.cursor = 'grabbing'
  window.getSelection()?.removeAllRanges()

  updateDragPosition(session, clientY)
}

// updateDragPosition 按当前指针纵坐标更新悬浮预览条和落点插入线，并推算目标索引
function updateDragPosition(session: DragSession, clientY: number) {
  const rows = queryTableRows()
  if (!rows.length) return

  let insertAt = rows.length
  for (let i = 0; i < rows.length; i++) {
    const rect = rows[i].getBoundingClientRect()
    if (clientY < rect.top + rect.height / 2) {
      insertAt = i
      break
    }
  }

  const lineTop =
    insertAt < rows.length
      ? rows[insertAt].getBoundingClientRect().top
      : rows[rows.length - 1].getBoundingClientRect().bottom

  session.toIndex = insertAt > session.fromIndex ? insertAt - 1 : insertAt

  dragGhost.value = {
    name: session.project.name,
    color: session.project.color || '#3b82f6',
    x: session.tableLeft + 16,
    y: clientY - 20,
    width: Math.min(session.tableWidth - 32, 340),
  }
  dropIndicator.value = {
    top: lineTop,
    left: session.tableLeft,
    width: session.tableWidth,
  }
}

// onWindowPointerMove 处理拖拽前的手势判定以及拖拽中的实时定位更新
function onWindowPointerMove(e: PointerEvent) {
  const session = dragSession
  if (!session) return
  session.lastY = e.clientY

  if (!session.active) {
    const dist = Math.hypot(e.clientX - session.startX, e.clientY - session.startY)
    if (session.isHandle) {
      if (dist >= HANDLE_DRAG_DIST) {
        activateDrag(session, e.clientY)
      }
    } else if (dist > LONG_PRESS_CANCEL_DIST) {
      // 长按计时完成前大幅移动，说明用户在划选文字或滚动，取消拖拽手势
      cleanupDragSession()
    }
    return
  }

  e.preventDefault()
  updateDragPosition(session, e.clientY)
}

// onWindowPointerUp 结束拖拽并在位置发生变化时提交新顺序
function onWindowPointerUp() {
  const session = dragSession
  const shouldCommit = Boolean(session && session.active && session.toIndex !== session.fromIndex)
  const fromIndex = session?.fromIndex ?? -1
  const toIndex = session?.toIndex ?? -1

  cleanupDragSession()
  if (shouldCommit) {
    void commitReorder(fromIndex, toIndex)
  }
}

// onWindowPointerCancel 在指针中断时回滚拖拽视觉状态而不提交变更
function onWindowPointerCancel() {
  cleanupDragSession()
}

// cleanupDragSession 清理拖拽定时器、全局事件监听和临时视觉状态
function cleanupDragSession() {
  if (dragSession?.timer !== null && dragSession?.timer !== undefined) {
    window.clearTimeout(dragSession.timer)
  }
  if (dragSession?.active) {
    document.body.style.userSelect = savedBodyUserSelect
    document.body.style.cursor = savedBodyCursor
  }
  dragSession = null
  draggingId.value = null
  pressingId.value = null
  dragGhost.value = null
  dropIndicator.value = null

  window.removeEventListener('pointermove', onWindowPointerMove)
  window.removeEventListener('pointerup', onWindowPointerUp)
  window.removeEventListener('pointercancel', onWindowPointerCancel)
}

// commitReorder 乐观更新项目列表顺序并调用后端接口持久化，失败时自动回滚
async function commitReorder(fromIndex: number, toIndex: number) {
  if (fromIndex === toIndex || fromIndex < 0 || toIndex < 0) return
  const prev = [...projects.value]
  const next = [...projects.value]
  const [moved] = next.splice(fromIndex, 1)
  if (!moved) return
  next.splice(toIndex, 0, moved)
  projects.value = next

  savingOrder.value = true
  try {
    await projectApi.reorder(next.map((p) => p.id))
    ElMessage({
      type: 'success',
      message: t('projectsView.orderSaved'),
      duration: 1500,
      grouping: true,
    })
  } catch (error) {
    projects.value = prev
    reportError(error, t('errors.reorderProjects'))
  } finally {
    savingOrder.value = false
  }
}

async function scan(project: ProjectSummary) {
  try {
    const { analysisApi } = await import('@/api/client')
    await analysisApi.start(project.id)
    ElMessage.success(t('projectsView.scanQueued', { name: project.name }))
    router.push({ name: 'project-detail', params: { id: project.id } })
  } catch (error) {
    reportError(error, t('errors.startScan'))
  }
}

const cancelPending = ref<Set<string>>(new Set())

function isCanceling(p: ProjectSummary): boolean {
  return p.inFlight?.status === 'canceling'
}

function cancelLocked(p: ProjectSummary): boolean {
  return isCanceling(p) || cancelPending.value.has(p.id)
}

function setCancelPending(projectId: string, value: boolean) {
  const next = new Set(cancelPending.value)
  if (value) next.add(projectId)
  else next.delete(projectId)
  cancelPending.value = next
}

async function cancelScan(project: ProjectSummary) {
  const analysisId = project.inFlight?.id
  if (!analysisId || isCanceling(project) || cancelPending.value.has(project.id)) return

  setCancelPending(project.id, true)
  try {
    const { analysisApi } = await import('@/api/client')
    await analysisApi.cancel(analysisId)
    ElMessage.success(t('projectsView.scanCanceled', { name: project.name }))
    void load()
  } catch (error) {
    reportError(error, t('errors.cancelScan'))
  } finally {
    setCancelPending(project.id, false)
  }
}

// 扫描状态变化时只刷新受影响的项目，避免整表重载闪烁
useScanEvents(
  (ev) => {
    if (ev.type === 'finished') {
      void load()
      return
    }
    const target = projects.value.find((p) => p.id === ev.projectId)
    if (!target) return
    if (!target.inFlight) {
      target.inFlight = {
        ...target.latest,
        status: ev.status,
        progress: ev.progress,
        stage: ev.stage,
      } as Analysis
    } else {
      if (target.inFlight.status !== 'canceling') target.inFlight.status = ev.status
      target.inFlight.progress = ev.progress
      target.inFlight.stage = ev.stage
    }
  },
  () => {
    if (!loading.value) void load()
  },
)

onMounted(load)
onBeforeUnmount(cleanupDragSession)
</script>

<template>
  <div class="projects">
    <div class="head" v-reveal>
      <div class="page-head">
        <h1 class="page-title">{{ t('nav.projects') }}</h1>
        <p class="page-sub intro">{{ t('projectsView.intro') }}</p>
      </div>
      <div class="head-actions">
        <el-button
          v-if="projects.length > 0"
          class="bulk-toggle-btn"
          :class="{ active: bulkMode }"
          @click="toggleBulkMode"
        >
          {{ bulkMode ? t('projectsView.bulkDone') : t('projectsView.bulkManage') }}
        </el-button>
        <el-button type="primary" class="soda" :icon="'Plus'" @click="openCreate">
          {{ t('projectsView.addProject') }}
        </el-button>
      </div>
    </div>

    <div v-show="bulkVisible" ref="bulkSlot" class="bulk-slot">
      <div class="bulk-bar">
        <span class="muted">{{ t('projectsView.selectedCount', { count: selected.length }) }}</span>
        <div class="bulk-actions">
          <el-button size="small" :disabled="selected.length === 0" @click="clearSelection">
            {{ t('projectsView.clearSelection') }}
          </el-button>
          <el-button
            type="danger"
            size="small"
            :icon="'Delete'"
            :disabled="selected.length === 0"
            :loading="deleting"
            @click="removeSelected"
          >
            {{ t('projectsView.deleteSelected') }}
          </el-button>
        </div>
      </div>
    </div>

    <Transition name="banner-fade">
      <div v-if="isColumnSorted && !bulkMode" class="sort-banner">
        <span class="muted">{{ t('projectsView.sortedByNotice', { column: sortedColumnLabel }) }}</span>
        <el-button size="small" @click="clearColumnSort">
          {{ t('projectsView.restoreCustomOrder') }}
        </el-button>
      </div>
    </Transition>

    <div ref="tableWrapRef" v-reveal class="table-wrap" @pointerdown="onTablePointerDown">
      <el-table
        ref="tableRef"
        v-loading="loading"
        :data="sortedProjects"
        row-key="id"
        class="table-card"
        :row-class-name="tableRowClass"
        :empty-text="t('projectsView.empty')"
        @sort-change="onSortChange"
      >
        <el-table-column width="42" align="center" class-name="left-slot-col">
          <template #header>
            <el-checkbox
              v-if="bulkMode"
              :model-value="isAllSelected"
              :indeterminate="isIndeterminate"
              :aria-label="t('projectsView.selectAll')"
              @change="toggleSelectAll"
            />
          </template>
          <template #default="{ row }">
            <div class="left-slot">
              <el-checkbox
                v-if="bulkMode"
                :model-value="selectedIds.has(row.id)"
                :aria-label="t('projectsView.selectProject', { name: row.name })"
                @change="toggleSelectRow(row.id, $event)"
                @click.stop
              />
              <button
                v-else
                type="button"
                class="drag-handle"
                :class="{ disabled: !canDrag }"
                :title="canDrag ? t('projectsView.dragHandleTip') : t('projectsView.dragDisabledSorted')"
                :aria-label="t('projectsView.dragHandleTip')"
                @click.stop
              >
                <svg viewBox="0 0 16 16" fill="currentColor" aria-hidden="true">
                  <circle cx="5.5" cy="3.5" r="1.2" />
                  <circle cx="10.5" cy="3.5" r="1.2" />
                  <circle cx="5.5" cy="8" r="1.2" />
                  <circle cx="10.5" cy="8" r="1.2" />
                  <circle cx="5.5" cy="12.5" r="1.2" />
                  <circle cx="10.5" cy="12.5" r="1.2" />
                </svg>
              </button>
            </div>
          </template>
        </el-table-column>

        <el-table-column
          :label="t('projectsView.colName')"
          prop="name"
          min-width="180"
          sortable="custom"
        >
          <template #default="{ row }">
            <div class="name-cell">
              <span class="dot" :style="{ background: row.color || '#3b82f6' }" />
              <div class="name-text">
                <router-link :to="{ name: 'project-detail', params: { id: row.id } }" class="name">
                  {{ row.name }}
                </router-link>
                <div v-if="row.description" class="muted desc">{{ row.description }}</div>
              </div>
            </div>
          </template>
        </el-table-column>

        <el-table-column
          :label="t('projectsView.colLanguage')"
          prop="language"
          min-width="108"
          align="center"
          sortable="custom"
        >
          <template #default="{ row }">
            <span class="lang-name" :title="projectModulesTooltip(row.modules) || undefined">
              {{ projectLanguageLabel(row) }}
            </span>
          </template>
        </el-table-column>

        <el-table-column
          :label="t('projectsView.colSource')"
          prop="source"
          min-width="160"
          sortable="custom"
        >
          <template #default="{ row }">
            <span class="mono source" :title="row.localPath || row.repoUrl">
              {{ row.localPath || row.repoUrl || t('common.none') }}
            </span>
          </template>
        </el-table-column>

        <el-table-column
          :label="t('projectsView.colScore')"
          prop="score"
          min-width="96"
          align="center"
          sortable="custom"
        >
          <template #default="{ row }">
            <span v-if="row.latest" :class="scoreClass(row.latest.score)" class="score">
              {{ row.latest.score.toFixed(1) }}
            </span>
            <span v-else class="muted">{{ t('common.none') }}</span>
          </template>
        </el-table-column>

        <el-table-column
          :label="t('projectsView.colGate')"
          prop="gate"
          min-width="100"
          align="center"
          sortable="custom"
        >
          <template #default="{ row }">
            <el-tag
              v-if="row.latest?.gateStatus"
              :type="statusTagType(row.latest.gateStatus)"
              size="small"
              effect="plain"
            >
              {{ t(`gate.${row.latest.gateStatus}`) }}
            </el-tag>
            <el-tag
              v-else-if="row.latest"
              :type="statusTagType(row.latest.status)"
              size="small"
              effect="plain"
            >
              {{ t(`status.${row.latest.status}`) }}
            </el-tag>
            <span v-else class="muted">{{ t('common.none') }}</span>
          </template>
        </el-table-column>

        <el-table-column
          :label="t('projectsView.colIssues')"
          prop="issues"
          min-width="100"
          align="center"
          sortable="custom"
        >
          <template #default="{ row }">
            <span v-if="row.latest">{{ row.latest.totalIssues }}</span>
            <span v-else class="muted">{{ t('common.none') }}</span>
          </template>
        </el-table-column>

        <el-table-column
          :label="t('projectsView.colLastScan')"
          prop="lastScan"
          min-width="110"
          align="center"
          sortable="custom"
        >
          <template #default="{ row }">
            <el-tooltip v-if="isScanning(row)" placement="top" :show-after="200">
              <template #content>
                {{ scanStageText(row) }}
              </template>
              <span class="scan-dots" role="status" :aria-label="scanStageText(row)">
                <span /><span /><span />
              </span>
            </el-tooltip>
            <span v-else-if="row.lastFailed && !row.latest" class="scan-failed">
              {{ t('projectsView.scanFailed') }}
            </span>
            <span v-else class="muted">
              {{ row.latest ? formatRelative(row.latest.createdAt) : t('common.never') }}
            </span>
          </template>
        </el-table-column>

        <el-table-column :label="t('issue.colActions')" width="104" header-align="center">
          <template #default="{ row }">
            <div class="actions">
              <el-button
                v-if="isScanning(row)"
                size="small"
                text
                :icon="'Close'"
                :loading="cancelLocked(row)"
                :disabled="cancelLocked(row)"
                @click.stop="cancelScan(row)"
              >
                {{ cancelLocked(row) ? t('project.canceling') : t('common.cancel') }}
              </el-button>
              <el-button
                v-else
                size="small"
                text
                :icon="'Refresh'"
                class="scan-btn"
                @click.stop="scan(row)"
              >
                {{ t('common.scan') }}
              </el-button>
              <div class="actions-secondary">
                <el-button
                  size="small"
                  text
                  :icon="'Edit'"
                  @click.stop="openEdit(row)"
                  :aria-label="t('common.edit')"
                />
                <el-button
                  size="small"
                  text
                  type="danger"
                  :icon="'Delete'"
                  @click.stop="remove(row)"
                  :aria-label="t('common.delete')"
                />
              </div>
            </div>
          </template>
        </el-table-column>
      </el-table>
    </div>

    <Teleport to="body">
      <div
        v-if="dropIndicator"
        class="drop-indicator"
        :style="{
          top: `${dropIndicator.top}px`,
          left: `${dropIndicator.left}px`,
          width: `${dropIndicator.width}px`,
        }"
      />
      <div
        v-if="dragGhost"
        class="drag-ghost"
        :style="{
          top: `${dragGhost.y}px`,
          left: `${dragGhost.x}px`,
          width: `${dragGhost.width}px`,
        }"
      >
        <span class="dot" :style="{ background: dragGhost.color }" />
        <span class="drag-ghost-name">{{ dragGhost.name }}</span>
      </div>
    </Teleport>

    <ProjectFormDialog
      v-model:open="dialogOpen"
      :project="editingProject"
      @saved="load"
    />

    <ConfirmDialog :state="confirmState" @settle="settleConfirm" />
  </div>
</template>

<style scoped>
.projects {
  display: flex;
  flex-direction: column;
}

/* 间距用 margin 而不是 gap：gap 不参与动画，批量栏高度归零后那段空隙
   要等元素移除才消失，看起来就是收完之后又顿一下 */
.projects > * + * {
  margin-top: var(--s-md);
}

/* 批量栏的前后间距由它自己持有，随高度一起收缩 */
.bulk-slot {
  margin-top: var(--s-md);
}

.head {
  display: flex;
  align-items: flex-end;
  justify-content: space-between;
  gap: var(--s-md);
  flex-wrap: wrap;
}

.head .page-head {
  margin-bottom: 0;
}

.head-actions {
  display: flex;
  align-items: center;
  gap: var(--s-xs);
  flex: none;
}

.head-actions :deep(.el-button + .el-button) {
  margin-left: 0;
}

.bulk-toggle-btn.active {
  border-color: var(--text);
  color: var(--text);
  background: var(--bg-sunken);
  font-weight: 600;
}

.bulk-bar,
.sort-banner {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--s-sm);
  padding: var(--s-xs) var(--s-sm);
  border: 1px solid var(--border);
  border-radius: var(--r-md);
  background: var(--bg);
  font-size: 13px;
}

.sort-banner {
  background: var(--bg-sunken);
}

.banner-fade-enter-active,
.banner-fade-leave-active {
  transition:
    opacity 0.18s var(--ease-out),
    transform 0.18s var(--ease-out);
}

.banner-fade-enter-from,
.banner-fade-leave-to {
  opacity: 0;
  transform: translateY(-4px);
}

.bulk-actions {
  margin-left: auto;
  display: flex;
  align-items: center;
  gap: var(--s-xs);
}

/* Element Plus 给相邻按钮默认 12px 左边距，这里用 gap 控制，去掉它 */
.bulk-actions :deep(.el-button + .el-button) {
  margin-left: 0;
}

.intro {
  margin: 0;
  max-width: 72ch;
  font: var(--t-body-sm);
  color: var(--text-muted);
}

.table-wrap {
  position: relative;
}

.left-slot {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 24px;
  height: 24px;
}

.drag-handle {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 24px;
  height: 24px;
  padding: 0;
  border: 0;
  border-radius: var(--r-xs);
  background: transparent;
  color: var(--text-soft);
  opacity: 0.35;
  cursor: grab;
  transition:
    opacity 0.15s var(--ease-out),
    color 0.15s var(--ease-out),
    background 0.15s var(--ease-out);
}

.drag-handle svg {
  width: 14px;
  height: 14px;
}

:deep(.el-table__row:hover) .drag-handle:not(.disabled) {
  opacity: 0.9;
  color: var(--text-muted);
}

.drag-handle:not(.disabled):hover {
  background: var(--bg-sunken);
  color: var(--text);
}

.drag-handle:not(.disabled):active {
  cursor: grabbing;
}

.drag-handle.disabled {
  opacity: 0.16;
  cursor: not-allowed;
}

:deep(.el-table__row.is-long-pressing) {
  background: var(--bg-sunken);
  transform: scale(0.996);
  transition: transform 0.16s var(--ease-out);
}

:deep(.el-table__row.is-drag-source) {
  opacity: 0.38;
}

.drop-indicator {
  position: fixed;
  height: 2px;
  background: var(--accent);
  border-radius: var(--r-pill);
  pointer-events: none;
  z-index: 2400;
  transform: translateY(-1px);
}

.drop-indicator::before {
  content: '';
  position: absolute;
  left: -3px;
  top: -3px;
  width: 8px;
  height: 8px;
  border-radius: 50%;
  background: var(--accent);
}

.drag-ghost {
  position: fixed;
  display: flex;
  align-items: center;
  gap: var(--s-xs);
  padding: 9px 14px;
  border-radius: var(--r-md);
  border: 1px solid var(--line-strong);
  background: var(--surface-raised);
  box-shadow: var(--shadow-pop);
  color: var(--text);
  font-size: 13px;
  font-weight: 600;
  pointer-events: none;
  z-index: 2500;
}

.drag-ghost-name {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.name-cell {
  display: flex;
  align-items: center;
  gap: var(--s-xs);
  min-width: 0;
}

.dot {
  width: 9px;
  height: 9px;
  border-radius: 50%;
  flex: 0 0 auto;
}

.name {
  font-weight: 600;
}

.name-text {
  min-width: 0;
}

.desc {
  font-size: 12px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.source {
  font-size: 12px;
  word-break: break-all;
}

.score {
  font-variant-numeric: tabular-nums;
  font-weight: 600;
}

.actions {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 2px;
}

.scan-btn {
  width: 100%;
}

.actions-secondary {
  display: flex;
  align-items: center;
  gap: 10px;
}

/* Element Plus 给相邻按钮的 margin-left 会破坏 gap 布局 */
.actions .el-button + .el-button {
  margin-left: 0;
}

/* padding 不清零会压过 width 把图标挤没 */
.actions-secondary .el-button {
  width: 10px;
  padding: 0;
  min-height: 0;
}

.lang-name {
  font-size: 13px;
}

/* 扫描中：三点跳动，进度和当前分析器都放在 tooltip 里
   不加进度条是因为 0% 到 10% 之间条长时间是空的，看起来像卡住 */
.scan-dots {
  display: inline-flex;
  align-items: center;
  gap: 3px;
  padding: 4px 0;
  cursor: default;
}

.scan-dots span {
  width: 4px;
  height: 4px;
  border-radius: 50%;
  background: var(--text-soft);
  animation: scan-bounce 1.2s ease-in-out infinite;
}

.scan-dots span:nth-child(2) {
  animation-delay: 0.15s;
}

.scan-dots span:nth-child(3) {
  animation-delay: 0.3s;
}

@keyframes scan-bounce {
  0%,
  60%,
  100% {
    opacity: 0.25;
    transform: translateY(0);
  }
  30% {
    opacity: 1;
    transform: translateY(-3px);
  }
}

@media (prefers-reduced-motion: reduce) {
  .scan-dots span {
    animation: none;
    opacity: 0.6;
  }
}

.scan-failed {
  font-size: 12px;
  color: var(--sev-critical);
  cursor: help;
}

:deep(.el-table th .cell) {
  /* 英文表头比中文宽得多，留白不够时宁可横向撑开也不要断字或省略 */
  white-space: nowrap;
  text-overflow: clip;
}

:deep(.el-table th.is-center .cell) {
  padding-left: 20px;
}

:deep(.el-table th.left-slot-col .cell),
:deep(.el-table td.left-slot-col .cell) {
  padding: 0 6px;
}

:deep(.el-table th.is-center .caret-wrapper) {
  width: 14px;
}

:deep(.el-table th.is-center .sort-caret) {
  left: 4px;
}
</style>
