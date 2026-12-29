<script setup lang="ts">
// 项目详情：运行中的扫描优先经共享 SSE 实时刷新，仅在 SSE 未连通时回退低频轮询
import { computed, defineAsyncComponent, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'

import { analysisApi, projectApi, reportError, type ReportFormat } from '@/api/client'
import type {
  Analysis,
  BlockedAnalyzer,
  IssueStats,
  ProjectKind,
  ProjectModule,
  ProjectOverview,
  QualityGate,
  TrendPoint,
} from '@/api/types'
import { formatPercent, projectFramework, scoreClass } from '@/api/format'
import { useFormat } from '@/composables/useFormat'
import { useScanEvents } from '@/composables/useScanEvents'
import { useScanStore } from '@/stores/scan'
import { attachReveal, restartReveal } from '@/directives/reveal'
import IssueTable from '@/components/IssueTable.vue'
import StatTile from '@/components/StatTile.vue'
const ProjectAiSummaryCard = defineAsyncComponent(
  () => import('@/components/project/ProjectAiSummaryCard.vue'),
)
const ProjectGateSettingsTab = defineAsyncComponent(
  () => import('@/components/project/ProjectGateSettingsTab.vue'),
)
const ProjectHistoryTab = defineAsyncComponent(
  () => import('@/components/project/ProjectHistoryTab.vue'),
)
const ProjectMetricsTab = defineAsyncComponent(
  () => import('@/components/project/ProjectMetricsTab.vue'),
)
const ProjectOverviewTab = defineAsyncComponent(
  () => import('@/components/project/ProjectOverviewTab.vue'),
)
import ProjectPreflightDialog from '@/components/project/ProjectPreflightDialog.vue'

const props = defineProps<{ id: string }>()

const router = useRouter()

const { t } = useI18n()

const { formatRelative, projectLanguageLabel, projectModulesTooltip } = useFormat()
const scanStore = useScanStore()

const loading = ref(true)
const scanning = ref(false)
const scanDropdownRef = ref<{ $el?: HTMLElement } | null>(null)

/**
 * Element Plus 的 split-button 默认以右侧箭头按钮为 popper 锚点
 * 这里按按钮组与箭头按钮的实时中心差值做水平补偿，让下拉框与整个「立即扫描」按钮共用同一条垂直中线
 */
const scanModePopperOptions = {
  modifiers: [
    {
      name: 'offset',
      options: {
        offset: () => {
          const root = scanDropdownRef.value?.$el
          const groupEl = root?.querySelector<HTMLElement>('.el-button-group')
          const caretEl = root?.querySelector<HTMLElement>('.el-dropdown__caret-button')
          if (!groupEl || !caretEl) return [0, 8]
          const groupRect = groupEl.getBoundingClientRect()
          const caretRect = caretEl.getBoundingClientRect()
          const skidding =
            groupRect.left + groupRect.width / 2 - (caretRect.left + caretRect.width / 2)
          return [Math.round(skidding), 8]
        },
      },
    },
    {
      name: 'preventOverflow',
      options: {
        padding: 12,
      },
    },
  ],
}

/** 预检弹窗状态及被阻塞的分析器 */
const preflightOpen = ref(false)
const preflightItems = ref<BlockedAnalyzer[]>([])
const pendingScanScope = ref<'full' | 'changed'>('full')
const overview = ref<ProjectOverview | null>(null)
const stats = ref<IssueStats | null>(null)
let statsAnalysisId = ''
const activeTab = ref('issues')

/** 按需拉取当前分析的统计聚合，仅在概览标签页可见时触发 */
async function ensureStatsLoaded(analysisId: string | undefined) {
  if (!analysisId || statsAnalysisId === analysisId) return
  statsAnalysisId = analysisId
  try {
    const result = await analysisApi.stats(analysisId)
    if (latest.value?.id === analysisId) {
      stats.value = result
    }
  } catch {
    if (statsAnalysisId === analysisId) statsAnalysisId = ''
  }
}

/* 每个标签页的入场容器带 data-tab，切换时按名字取出来重播。
 *
 * el-tab-pane 默认非惰性渲染，所以四个面板从首次挂载起就都在 DOM 里，
 * 只是被 v-show 藏起来。IntersectionObserver 在页面加载时就判定它们进入了视口，
 * 切回某个标签时不会再触发一次入场。这里在切换时手动重播当前可见的那个。 */
watch(activeTab, async (name) => {
  if (name === 'overview' && latest.value?.id) {
    void ensureStatsLoaded(latest.value.id)
  }
  /* 等 Vue 把新面板的 v-show 应用完，再触发动画。
   *
   * 必须等到面板真的可见。元素处在 display: none 时浏览器不建立过渡，
   * 这时移除 revealed 不会产生任何动画；等它变为可见，已有的 revealed 直接
   * 把 opacity 定在 1，切回来就看不到入场。
   *
   * 按 data-tab 从 DOM 里取，不能靠模板 ref 收集：多个同名 ref 只有在元素同时
   * 存在时才会被收集成数组，而 v-show 藏起来的面板不会留下 ref。 */
  await nextTick()
  const el = document.querySelector<HTMLElement>(`[data-tab="${name}"]`)
  if (!el) return

  // display 还没落定时（懒加载面板要把内容渲染出来才会可见）再等一帧
  if (!el.offsetParent) {
    await new Promise<void>((resolve) => requestAnimationFrame(() => resolve()))
  }
  restartReveal(el)
})

// 跳过列表默认收起
const skipsOpen = ref(false)
const savingGate = ref(false)
const savingIgnoreTests = ref(false)
const savingKind = ref(false)
const savingModules = ref(false)
const savingIgnorePaths = ref(false)
const savingAnalyzers = ref(false)

const project = computed(() => overview.value?.project ?? null)
const latest = computed(() => overview.value?.latest ?? null)
// 只在上一次扫描失败、且没有更晚的成功记录时展示，否则用户看的是已经有结论的那次
const lastFailed = computed(() => {
  const failed = overview.value?.lastFailed
  if (!failed) return null
  const ok = overview.value?.latest
  if (ok && new Date(ok.createdAt) > new Date(failed.createdAt)) return null
  return failed
})
const history = computed(() => overview.value?.history ?? [])
const trend = computed<TrendPoint[]>(() => overview.value?.trend ?? [])
const metrics = computed(() => latest.value?.metrics ?? null)

/** 检出的重复块总数，优先用后端给的完整计数 */
const duplicateTotal = computed(() => {
  const m = metrics.value
  if (!m) return 0
  return m.duplicateBlockTotal ?? m.duplicateBlocks?.length ?? 0
})

/** 最新一次分析处于 pending 或 running 时，扫描尚未结束 */
const inFlightAnalysis = computed(() => {
  const newest = history.value[0]
  if (newest == null) return null
  return newest.status === 'pending' || newest.status === 'running' || newest.status === 'canceling'
    ? newest
    : null
})

const inFlight = computed(() => inFlightAnalysis.value != null)

/** 取消信号已发出、后端还在等分析器退出。状态来自后端，切走再回来也能读到 */
const canceling = computed(() => inFlightAnalysis.value?.status === 'canceling')

/** 正在导出报告的扫描 id，用于只在该行显示加载状态 */
const exportingId = ref('')

// 支持按任意一次历史扫描导出，而不仅是最新一次
async function exportReport(row: Analysis, format: ReportFormat = 'html') {
  if (!project.value || exportingId.value) return
  exportingId.value = row.id
  try {
    await analysisApi.downloadReport(project.value.id, row.id, format)
  } catch (error) {
    reportError(error, t('errors.exportReport'))
  } finally {
    exportingId.value = ''
  }
}

let pollTimer: ReturnType<typeof setTimeout> | undefined
let pollAttempts = 0

/** 这次取消请求还在路上。后端状态落库前用它挡住重复点击，落库后由 canceling 接管 */
const cancelPending = ref(false)

async function load(showSpinner = true) {
  if (showSpinner) loading.value = true
  try {
    const data = await projectApi.overview(props.id)
    overview.value = data
    scanStore.syncProject(props.id, inFlightAnalysis.value)

    if (data.latest?.id !== statsAnalysisId) {
      stats.value = null
      statsAnalysisId = ''
    }
    if (activeTab.value === 'overview' && data.latest) {
      void ensureStatsLoaded(data.latest.id)
    }
  } catch (error) {
    reportError(error, t('errors.loadProject'))
  } finally {
    loading.value = false
  }
}

// SSE 未连通时的兜底轮询，约 3 分钟后放弃
function schedulePoll() {
  clearTimeout(pollTimer)
  if (scanConnected.value || !inFlight.value || pollAttempts > 90) return

  pollAttempts++
  pollTimer = setTimeout(async () => {
    await load(false)
    if (!scanConnected.value && inFlight.value) schedulePoll()
    else pollAttempts = 0
  }, 2000)
}

// 优先通过共享 SSE 实时推进当前项目的扫描进度，结束或重连时再拉全量数据
const { connected: scanConnected } = useScanEvents(
  (ev) => {
    if (ev.projectId !== props.id) return
    if (ev.type === 'finished') {
      cancelPending.value = false
      void load(false)
      return
    }
    const active = inFlightAnalysis.value
    if (active && (!ev.analysisId || active.id === ev.analysisId)) {
      if (active.status !== 'canceling') active.status = ev.status
      active.progress = ev.progress
      active.stage = ev.stage
      return
    }
    // 详情页尚未看到本次扫描记录（例如从另一处刚触发），补拉一次概览
    if (!loading.value) void load(false)
  },
  () => {
    if (!loading.value) void load(false)
  },
)

watch([inFlight, scanConnected], ([running, connected]) => {
  if (running && !connected) {
    pollAttempts = 0
    schedulePoll()
    return
  }
  clearTimeout(pollTimer)
  pollAttempts = 0
})

watch(
  () => props.id,
  () => {
    pollAttempts = 0
    cancelPending.value = false
    load()
  },
)

// 缺工具时先预检，由用户决定安装还是仍然扫描。预检失败不阻断扫描
async function startScan(scope: 'full' | 'changed' = 'full') {
  if (scanning.value || inFlight.value) return
  pendingScanScope.value = scope
  scanning.value = true
  try {
    let blocked: BlockedAnalyzer[] = []
    try {
      blocked = (await projectApi.preflight(props.id)).blocked ?? []
    } catch {
      // 预检仅为提示，不是前置条件，失败时直接扫描
    }

    if (blocked.length) {
      preflightItems.value = blocked
      preflightOpen.value = true
      return // 由弹窗中的按钮继续
    }

    await runScan(scope)
  } catch (error) {
    reportError(error, t('errors.startScan'))
  } finally {
    scanning.value = false
  }
}

/** 真正提交一次扫描，在预检通过或用户选择「仍然扫描」后调用 */
async function runScan(scope: 'full' | 'changed' = 'full') {
  scanning.value = true
  try {
    await analysisApi.start(props.id, undefined, scope === 'changed' ? { scope: 'changed' } : undefined)
    ElMessage.success(scope === 'changed' ? t('project.scanChangedQueued') : t('project.scanQueued'))
    await load(false)
  } catch (error) {
    reportError(error, t('errors.startScan'))
  } finally {
    scanning.value = false
  }
}

/** 中止正在进行的扫描，与项目列表页同一个接口 */
async function cancelRunning() {
  const id = inFlightAnalysis.value?.id
  if (!id || cancelPending.value) return

  // 挡住「请求返回前」这段重复点击。落库后 canceling 由后端状态接管
  cancelPending.value = true
  try {
    await analysisApi.cancel(id)
    ElMessage.success(t('project.scanCanceled'))
    await load(false)
  } catch (error) {
    reportError(error, t('errors.cancelScan'))
  } finally {
    cancelPending.value = false
  }
}

/** 用户在预检弹窗中选择了「仍然扫描」 */
function scanAnyway() {
  preflightOpen.value = false
  void runScan(pendingScanScope.value)
}

/** 跳转到系统页的多渠道安装说明区 */
function openSystemChannels() {
  preflightOpen.value = false
  void router.push({ name: 'system', hash: '#tool-channels' })
}

async function saveGate(payload: Partial<QualityGate>) {
  savingGate.value = true
  try {
    await projectApi.saveGate(props.id, payload)
    ElMessage.success(t('project.gateSaved'))
    await load(false)
  } catch (error) {
    reportError(error, t('errors.saveGate'))
  } finally {
    savingGate.value = false
  }
}

async function toggleIgnoreTests(enabled: boolean) {
  if (!overview.value || savingIgnoreTests.value) return
  savingIgnoreTests.value = true
  try {
    const updated = await projectApi.update(props.id, { ignoreTests: enabled })
    overview.value = { ...overview.value, project: updated }
    ElMessage.success(enabled ? t('project.ignoreTestsEnabled') : t('project.ignoreTestsDisabled'))
  } catch (error) {
    reportError(error, t('errors.saveScanSettings'))
  } finally {
    savingIgnoreTests.value = false
  }
}

async function changeKind(kind: ProjectKind) {
  if (!overview.value || savingKind.value) return
  savingKind.value = true
  try {
    const updated = await projectApi.update(props.id, { kind })
    overview.value = { ...overview.value, project: updated }
    ElMessage.success(
      kind === 'wails' ? t('project.frameworkSavedWails') : t('project.frameworkSavedPlainGo'),
    )
  } catch (error) {
    reportError(error, t('errors.saveFramework'))
  } finally {
    savingKind.value = false
  }
}

async function saveAnalyzers(analyzers: string[]) {
  if (!overview.value || savingAnalyzers.value) return
  savingAnalyzers.value = true
  try {
    const updated = await projectApi.update(props.id, { analyzers })
    overview.value = { ...overview.value, project: updated }
    ElMessage.success(
      analyzers.length === 0
        ? t('project.analyzersSavedDefault')
        : t('project.analyzersSavedCustom', { count: analyzers.length }),
    )
  } catch (error) {
    reportError(error, t('errors.saveAnalyzers'))
  } finally {
    savingAnalyzers.value = false
  }
}

async function saveIgnorePaths(paths: string[]) {
  if (!overview.value || savingIgnorePaths.value) return
  savingIgnorePaths.value = true
  try {
    const updated = await projectApi.update(props.id, { ignorePaths: paths })
    overview.value = { ...overview.value, project: updated }
    ElMessage.success(
      paths.length === 0
        ? t('project.ignorePathsCleared')
        : t('project.ignorePathsSaved', { count: paths.length }),
    )
  } catch (error) {
    reportError(error, t('errors.saveIgnorePaths'))
  } finally {
    savingIgnorePaths.value = false
  }
}

async function saveModules(payload: { modules: ProjectModule[]; language?: string; kind?: ProjectKind }) {
  if (!overview.value || savingModules.value) return
  savingModules.value = true
  try {
    const updated = await projectApi.update(props.id, payload)
    overview.value = { ...overview.value, project: updated }
    ElMessage.success(
      payload.modules.length === 0
        ? t('project.modulesSavedSingle')
        : t('project.modulesSaved', { count: payload.modules.length }),
    )
  } catch (error) {
    reportError(error, t('errors.saveModules'))
  } finally {
    savingModules.value = false
  }
}

/** 问题状态改变后立即刷新项目概览、评分、门禁与统计聚合 */
async function handleTriageChanged() {
  statsAnalysisId = ''
  await load(false)
}

onMounted(async () => {
  await load()
  if (inFlight.value && !scanConnected.value) schedulePoll()
})

const tabsRef = ref<{ $el?: HTMLElement } | null>(null)
let detachTabsHeaderReveal: (() => void) | null = null

// 仅把 el-tabs 内部的选项栏（.el-tabs__header）接入 v-reveal，
// 既让标签选项栏与上下区块同步渐入渐出，又避免包裹整个 el-tabs 干扰面板测量
watch(
  tabsRef,
  (inst) => {
    detachTabsHeaderReveal?.()
    detachTabsHeaderReveal = null
    const header = inst?.$el?.querySelector<HTMLElement>('.el-tabs__header')
    if (header) {
      detachTabsHeaderReveal = attachReveal(header)
    }
  },
  { flush: 'post' },
)

onBeforeUnmount(() => {
  clearTimeout(pollTimer)
  detachTabsHeaderReveal?.()
  detachTabsHeaderReveal = null
})
</script>

<template>
  <div v-loading="loading" class="detail">
    <template v-if="project">
      <!-- 与 IssueDetailView 的面包屑保持一致 -->
      <nav class="crumbs" v-reveal>
        <el-button text :icon="'ArrowLeft'" @click="router.push({ name: 'projects' })">
          {{ t('project.backToProjects') }}
        </el-button>
      </nav>

      <header class="hero" v-reveal>
        <div class="hero-main">
          <div class="title-row">
            <span class="title-dot" :style="{ background: project.color }" />
            <h1 class="display-sm title-name">{{ project.name }}</h1>
            <!-- 多模块项目拼接去重后的语言列表，悬浮展示各模块明细 -->
            <span class="lang-name" :title="projectModulesTooltip(project.modules) || undefined">
              {{ projectLanguageLabel(project) }}
            </span>
            <el-tag v-if="project.ignoreTests" type="info" size="small" effect="plain" class="title-tag">
              {{ t('project.ignoreTestsBadge') }}
            </el-tag>
            <el-tag v-if="inFlight" type="warning" size="small" effect="dark" class="title-tag">
              {{ t('project.scanning') }}
            </el-tag>
          </div>
          <div class="meta muted">
            <span v-if="project.repoUrl" class="projectURL">{{ project.repoUrl }}</span>
            <span v-if="project.localPath" class="projectURL">{{ project.localPath }}</span>
            <!-- 本地项目可以没有分支，仓库项目一定有 -->
            <span v-if="project.branch">
              {{ t('project.branch') }} <code class="mono">{{ project.branch }}</code>
            </span>
            <span v-if="latest">{{ t('project.scannedAt', { when: formatRelative(latest.createdAt) }) }}</span>
          </div>
        </div>
        <div class="hero-actions">
          <!-- 扫描中给的是取消而不是禁用：与项目列表页一致，用户想停下时不必换页面 -->
          <el-button
            v-if="inFlight"
            :icon="'Close'"
            :loading="canceling || cancelPending"
            :disabled="canceling || cancelPending"
            @click="cancelRunning"
          >
            {{ canceling || cancelPending ? t('project.canceling') : t('project.cancelScan') }}
          </el-button>
          <el-dropdown
            v-else-if="project.localPath"
            ref="scanDropdownRef"
            split-button
            :disabled="scanning"
            :show-arrow="false"
            popper-class="scan-mode-popper"
            placement="bottom"
            :popper-options="scanModePopperOptions"
            @click="startScan('full')"
            @command="(cmd: 'full' | 'changed') => startScan(cmd)"
          >
            {{ scanning ? t('project.queuing') : t('project.scanNow') }}
            <template #dropdown>
              <el-dropdown-menu class="scan-mode-menu">
                <el-dropdown-item command="full">
                  <div class="scan-opt">
                    <div class="scan-opt-head">
                      <span class="scan-opt-title">{{ t('project.scanFullTitle') }}</span>
                      <span class="scan-opt-badge">{{ t('project.scanDefaultTag') }}</span>
                    </div>
                    <span class="scan-opt-desc">{{ t('project.scanFullDesc') }}</span>
                  </div>
                </el-dropdown-item>
                <el-dropdown-item command="changed">
                  <div class="scan-opt">
                    <div class="scan-opt-head">
                      <span class="scan-opt-title">{{ t('project.scanChangedTitle') }}</span>
                    </div>
                    <span class="scan-opt-desc">{{ t('project.scanChangedDesc') }}</span>
                  </div>
                </el-dropdown-item>
              </el-dropdown-menu>
            </template>
          </el-dropdown>
          <el-button v-else :icon="'Refresh'" :loading="scanning" @click="startScan('full')">
            {{ scanning ? t('project.queuing') : t('project.scanNow') }}
          </el-button>
        </div>
      </header>

      <!-- 扫描失败排在一切之前：下面所有面板显示的都是「没有数据」，不先说明原因的话读者会以为项目从来没扫过 -->
      <aside v-if="lastFailed" class="notice notice-danger" v-reveal>
        <span class="notice-mark" aria-hidden="true">
          <svg viewBox="0 0 16 16" width="16" height="16">
            <circle cx="8" cy="8" r="7" fill="none" stroke="currentColor" stroke-width="1.6" />
            <path d="M5.6 5.6l4.8 4.8M10.4 5.6l-4.8 4.8" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" />
          </svg>
        </span>
        <div class="notice-body">
          <p class="notice-title">{{ t('project.scanFailedTitle') }}</p>
          <pre class="notice-error">{{ lastFailed.error }}</pre>
          <p class="notice-sub">{{ t('project.scanFailedHint') }}</p>
        </div>
      </aside>

      <aside v-if="latest?.error" class="notice notice-info" v-reveal>
        <span class="notice-mark" aria-hidden="true">
          <svg viewBox="0 0 16 16" width="16" height="16">
            <circle cx="8" cy="8" r="7" fill="none" stroke="currentColor" stroke-width="1.6" />
            <path d="M8 4.4v4.4" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" />
            <circle cx="8" cy="11.6" r="0.95" fill="currentColor" />
          </svg>
        </span>
        <div class="notice-body">
          <p class="notice-title">{{ latest.error }}</p>
        </div>
      </aside>

      <!-- 不完整的扫描提示排在门禁结果之前：评分不可信时不应引导读者按门禁结论行动 -->
      <aside v-if="latest?.noAnalyzerRan" class="notice notice-warn" v-reveal>
        <span class="notice-mark" aria-hidden="true">
          <svg viewBox="0 0 16 16" width="16" height="16">
            <path d="M8 1.8 15 14H1z" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linejoin="round" />
            <path d="M8 6.2v3.4" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" />
            <circle cx="8" cy="11.7" r="0.95" fill="currentColor" />
          </svg>
        </span>
        <div class="notice-body">
          <p class="notice-title">{{ t('project.noAnalyzerRan') }}</p>
          <p class="notice-text">{{ t('project.noAnalyzerRanSub') }}</p>
          <!-- 这些是跳过的分析器，不是失败的 -->
          <ul v-if="latest.skipReasons?.length" class="incomplete-list">
            <li v-for="(reason, index) in latest.skipReasons" :key="index" class="mono">
              {{ reason }}
            </li>
          </ul>
        </div>
      </aside>

      <aside v-else-if="latest?.incomplete" class="notice notice-warn" v-reveal>
        <span class="notice-mark" aria-hidden="true">
          <svg viewBox="0 0 16 16" width="16" height="16">
            <path d="M8 1.8 15 14H1z" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linejoin="round" />
            <path d="M8 6.2v3.4" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" />
            <circle cx="8" cy="11.7" r="0.95" fill="currentColor" />
          </svg>
        </span>
        <div class="notice-body">
          <p class="notice-title">
            {{ t('project.incomplete', { count: (latest.failedAnalyzers ?? []).length }) }}
          </p>
          <p class="notice-text">{{ t('project.incompleteSub') }}</p>
          <ul class="incomplete-list">
            <li
              v-for="(analyzer, index) in latest.failedAnalyzers ?? []"
              :key="analyzer"
              class="incomplete-item"
            >
              <span class="mono incomplete-name">{{ analyzer }}</span>
              <!-- 原因数组与失败分析器数组按下标一一对应，需做越界保护 -->
              <span v-if="latest.failureReasons?.[index]" class="muted incomplete-reason">
                {{ latest.failureReasons[index] }}
              </span>
            </li>
          </ul>
        </div>
      </aside>

      <!-- 跳过列表默认收起，只显示标题内的数量 -->
      <aside
        v-if="!latest?.noAnalyzerRan && latest?.skippedAnalyzers?.length"
        class="notice notice-info"
        v-reveal
      >
        <span class="notice-mark" aria-hidden="true">
          <svg viewBox="0 0 16 16" width="16" height="16">
            <circle cx="8" cy="8" r="7" fill="none" stroke="currentColor" stroke-width="1.6" />
            <path d="M8 4.4v4.4" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" />
            <circle cx="8" cy="11.6" r="0.95" fill="currentColor" />
          </svg>
        </span>
        <div class="notice-body">
          <p class="notice-title">
            {{ t('project.skipped', { count: (latest.skippedAnalyzers ?? []).length }) }}
          </p>
          <div class="skips-head">
            <p class="notice-text">{{ t('project.skippedSub') }}</p>
            <button
              type="button"
              class="skips-toggle"
              :aria-expanded="skipsOpen"
              @click="skipsOpen = !skipsOpen"
            >
              <span>{{ skipsOpen ? t('project.skipsHide') : t('project.skipsShow') }}</span>
              <svg class="skips-chevron" :class="{ open: skipsOpen }" viewBox="0 0 16 16" aria-hidden="true">
                <path d="M4 6l4 4 4-4" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" />
              </svg>
            </button>
          </div>

          <!-- grid-template-rows 0fr -> 1fr 可过渡到实际内容高度，无需预设 max-height -->
          <div class="skips-collapse" :class="{ open: skipsOpen }">
            <div class="skips-collapse-inner">
              <div class="skips-body">
                <ul class="incomplete-list">
                  <li
                    v-for="(analyzer, index) in latest.skippedAnalyzers ?? []"
                    :key="analyzer"
                    class="incomplete-item"
                  >
                    <span class="mono incomplete-name">{{ analyzer }}</span>
                    <!-- 与失败原因相同：按下标对应，需越界保护 -->
                    <span v-if="latest.skipReasons?.[index]" class="muted incomplete-reason">
                      {{ latest.skipReasons[index] }}
                    </span>
                  </li>
                </ul>
                <!-- 安装命令已去重：多个分析器可能共用同一个二进制 -->
                <p v-if="latest.skippedTools?.length" class="notice-text mono">
                  {{ t('project.skippedTools', { tools: (latest.skippedTools ?? []).join(', ') }) }}
                </p>
              </div>
            </div>
          </div>
        </div>
      </aside>

      <aside v-if="latest && latest.gateStatus === 'failed'" class="notice notice-danger" v-reveal>
        <span class="notice-mark" aria-hidden="true">
          <svg viewBox="0 0 16 16" width="16" height="16">
            <circle cx="8" cy="8" r="7" fill="none" stroke="currentColor" stroke-width="1.6" />
            <path d="M5.6 5.6l4.8 4.8M10.4 5.6l-4.8 4.8" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" />
          </svg>
        </span>
        <div class="notice-body">
          <p class="notice-title">{{ t('project.gateFailed') }}</p>
          <p class="notice-text">{{ latest.gateReason }}</p>
        </div>
      </aside>

      <section class="tiles" v-reveal>
        <StatTile
          :label="t('project.statScore')"
          :value="latest ? latest.score.toFixed(1) : t('common.none')"
          :unit="latest ? t('project.unitOutOfHundred') : ''"
          :tone="latest ? scoreClass(latest.score) : ''"
          :hint="
            latest && latest.gateStatus
              ? t('project.hintGate', { status: t(`gate.${latest.gateStatus}`) })
              : t('project.notScanned')
          "
        />
        <StatTile
          :label="t('project.statIssues')"
          :value="latest?.totalIssues ?? t('common.none')"
          :hint="
            latest
              ? (latest.suppressedIssues ?? 0) > 0
                ? t('project.hintCriticalErrorSuppressed', {
                    critical: latest.criticalIssues,
                    errors: latest.errorIssues,
                    suppressed: latest.suppressedIssues,
                  })
                : t('project.hintCriticalError', {
                    critical: latest.criticalIssues,
                    errors: latest.errorIssues,
                  })
              : ''
          "
        />
        <StatTile
          :label="t('project.statCode')"
          :value="metrics?.codeLines ? metrics.codeLines.toLocaleString() : t('common.none')"
          :hint="
            metrics
              ? t('project.hintFilesFunctions', {
                  files: metrics.files,
                  functions: metrics.functions,
                })
              : ''
          "
        />
        <StatTile
          :label="t('project.statComplexity')"
          :value="metrics ? metrics.avgComplexity.toFixed(1) : t('common.none')"
          :hint="metrics ? t('project.hintWorst', { value: metrics.maxComplexity }) : ''"
        />
        <StatTile
          :label="t('project.statDuplication')"
          :value="metrics ? formatPercent(metrics.duplication) : t('common.none')"
          :hint="
            duplicateTotal
              ? t('project.hintCloneGroups', { count: duplicateTotal })
              : t('project.hintNoClones')
          "
        />
        <StatTile
          :label="t('project.statCoverage')"
          :value="metrics?.coverage ? formatPercent(metrics.coverage) : t('common.notAvailable')"
          :hint="metrics ? t('project.hintTestFiles', { count: metrics.testFiles }) : ''"
        />
      </section>

      <!-- el-tabs 仅头部选项栏由 attachReveal 接入整页渐入渐出，下方各标签页各自负责面板入场，
           切换标签时由 watch(activeTab) 调用 restartReveal 重播。 -->
      <el-tabs ref="tabsRef" v-model="activeTab" class="tabs">
        <el-tab-pane name="issues">
          <template #label>
            {{ t('project.tabIssues') }}
            <el-badge v-if="latest?.totalIssues" :value="latest.totalIssues" type="info" class="tab-badge" />
          </template>
          <div data-tab="issues" v-reveal>
            <section v-if="latest" class="card panel no-card-wave">
              <IssueTable
                :analysis-id="latest.id"
                :analyzers="latest.analyzers ?? undefined"
                :suppressed-count="latest.suppressedIssues ?? 0"
                @triage-changed="handleTriageChanged"
              />
            </section>
            <el-empty v-else :description="t('project.runScanToSeeIssues')" />
          </div>
        </el-tab-pane>

        <el-tab-pane :label="t('project.tabOverview')" name="overview" lazy>
          <ProjectOverviewTab
            :latest="latest"
            :stats="stats"
            :trend="trend"
            :history="history"
            :min-score="overview?.gate?.minScore"
          />
        </el-tab-pane>

        <el-tab-pane :label="t('project.tabMetrics')" name="metrics" lazy>
          <ProjectMetricsTab :metrics="metrics" />
        </el-tab-pane>

        <el-tab-pane :label="t('project.tabHistory')" name="history" lazy>
          <ProjectHistoryTab
            :history="history"
            :exporting-id="exportingId"
            @export="exportReport"
            @triage-changed="handleTriageChanged"
          />
        </el-tab-pane>

        <el-tab-pane :label="t('project.tabAi')" name="ai" lazy>
          <div data-tab="ai" v-reveal>
            <ProjectAiSummaryCard
              v-if="latest && project"
              :project-id="project.id"
              :analysis-id="latest.id"
            />
            <el-empty v-else :description="t('project.runScanToSeeIssues')" />
          </div>
        </el-tab-pane>

        <el-tab-pane :label="t('project.tabSettings')" name="settings" lazy>
          <ProjectGateSettingsTab
            :scanning="Boolean(inFlight)"
            :gate="overview?.gate ?? null"
            :saving="savingGate"
            :language="project.language"
            :kind="projectFramework(project.kind)"
            :modules="project.modules ?? null"
            :local-path="project.localPath"
            :default-analyzers="project.defaultAnalyzers ?? null"
            :ignore-tests="Boolean(project.ignoreTests)"
            :ignore-paths="project.ignorePaths ?? null"
            :saving-ignore-tests="savingIgnoreTests"
            :saving-kind="savingKind"
            :saving-modules="savingModules"
            :saving-ignore-paths="savingIgnorePaths"
            :saving-analyzers="savingAnalyzers"
            @save="saveGate"
            @toggle-ignore-tests="toggleIgnoreTests"
            @change-kind="changeKind"
            @save-modules="saveModules"
            @save-ignore-paths="saveIgnorePaths"
            @save-analyzers="saveAnalyzers"
          />
        </el-tab-pane>
      </el-tabs>
    </template>

    <el-empty v-else-if="!loading" :description="t('project.notFound')" />

    <ProjectPreflightDialog
      v-model:open="preflightOpen"
      :items="preflightItems"
      @scan-anyway="scanAnyway"
      @open-channels="openSystemChannels"
    />
  </div>
</template>

<style scoped>
.detail {
  display: flex;
  flex-direction: column;
  gap: var(--s-md);
}

.crumbs {
  display: flex;
  gap: var(--s-xxs);
  margin-bottom: -6px;
}

.hero {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: var(--s-md);
}

.hero-main {
  min-width: 0;
}

.hero-actions {
  margin-top: 10px;
  flex: 0 0 auto;
}

.title-row {
  display: flex;
  align-items: center;
  gap: var(--s-xs);
  flex-wrap: wrap;
}

.title-dot {
  margin-top: 10px;
  width: 10px;
  height: 10px;
  border-radius: 50%;
  flex: 0 0 auto;
}

.title-name {
  margin: 0;
}

.meta {
  display: flex;
  flex-wrap: wrap;
  gap: var(--s-md);
  margin-top: 15px;
  font-size: 12px;
}

/* .note 和 .incomplete-body 随 el-alert 一起移除
 * 提示条现在用全局的 .notice，正文类名是 .notice-text */
.skips-head {
  display: flex;
  align-items: baseline;
  gap: var(--s-sm);
}

.skips-head .notice-text {
  flex: 1 1 auto;
}

/* 原生 button 而非 el-button：后者 hover 时会填一块实色背景，
   在浅灰的提示条上很突兀。这里用 currentColor 的低比例混合，只轻微加深 */
.skips-toggle {
  display: inline-flex;
  align-items: center;
  gap: 2px;
  flex: none;
  padding: 2px 6px;
  border: 0;
  border-radius: var(--r-sm);
  background: transparent;
  color: inherit;
  font: inherit;
  font-size: 12px;
  cursor: pointer;
  transition: background-color 0.15s ease;
}

.skips-toggle:hover {
  background-color: color-mix(in srgb, currentColor 8%, transparent);
}

.skips-toggle:focus-visible {
  outline: 2px solid currentColor;
  outline-offset: 1px;
}

.skips-chevron {
  width: 14px;
  height: 14px;
  transition: transform 0.2s ease;
}

.skips-chevron.open {
  transform: rotate(180deg);
}

/* 收起/展开区域，grid 行高 0fr -> 1fr 过渡到内容高度
 * 内层须 overflow: hidden，否则收起时内容溢出 */
.skips-collapse {
  display: grid;
  grid-template-rows: 0fr;
  transition: grid-template-rows 0.22s ease;
}

.skips-collapse.open {
  grid-template-rows: 1fr;
}

.skips-collapse-inner {
  overflow: hidden;
}

/* 上内边距不能放在外层，会被 0fr 一起收掉 */
.skips-body {
  max-height: 20rem;
  overflow-y: auto;
  overscroll-behavior: contain;
  padding-right: 6px;
  padding-top: 2px;
}

/* 用户偏好减少动效时禁用折叠动画 */
@media (prefers-reduced-motion: reduce) {
  .skips-collapse,
  .skips-chevron,
  .skips-toggle {
    transition: none;
  }
}

.incomplete-list {
  margin: 6px 0 0;
  padding-left: 18px;
  display: flex;
  flex-direction: column;
  gap: 3px;
}

.incomplete-list li {
  font-size: 12px;
  line-height: 1.5;
}

.incomplete-item {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  align-items: baseline;
}

.incomplete-name {
  font-weight: 600;
}

.incomplete-reason {
  font-size: 11.5px;
  /* 失败原因可能多行，pre-line 保留其中的换行 */
  white-space: pre-line;
  overflow-wrap: anywhere;
}

:global(.scan-mode-popper.el-popper) {
  border-radius: var(--r-md) !important;
  border: 1px solid var(--border) !important;
  box-shadow: var(--shadow-md, 0 10px 28px rgba(0, 0, 0, 0.12)) !important;
  overflow: hidden;
}

:global(.scan-mode-popper .el-dropdown-menu) {
  padding: 6px !important;
  min-width: 224px;
}

:global(.scan-mode-popper .el-dropdown-menu__item) {
  padding: 8px 10px !important;
  border-radius: var(--r-sm);
  line-height: 1.35 !important;
  height: auto !important;
  align-items: flex-start !important;
}

:global(.scan-mode-popper .scan-opt) {
  display: flex;
  flex-direction: column;
  gap: 2px;
}

:global(.scan-mode-popper .scan-opt-head) {
  display: flex;
  align-items: center;
  gap: 6px;
}

:global(.scan-mode-popper .scan-opt-title) {
  font-size: 13px;
  font-weight: 600;
  color: var(--text);
}

:global(.scan-mode-popper .scan-opt-badge) {
  font-size: 10.5px;
  font-weight: 600;
  padding: 1px 6px;
  border-radius: var(--r-pill);
  background: var(--surface-strong);
  color: var(--text-muted);
}

:global(.scan-mode-popper .scan-opt-desc) {
  font-size: 11.5px;
  color: var(--text-muted);
}

.tiles {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(160px, 1fr));
  gap: var(--s-sm);
}

.tabs {
  margin-top: 2px;
}

.tab-badge {
  margin-left: 6px;
}

.panel {
  padding: var(--s-lg);
}

/* 列表视图中的同名样式，此处重新定义 */
.lang-name {
  margin-top: 10px;
  margin-left: 10px;
  font-size: 13px;
}

/* 与语言标签和标题圆点保持同一基线下沉，左边距由 title-row 的 gap 提供 */
.title-tag {
  margin-top: 10px;
}
</style>
