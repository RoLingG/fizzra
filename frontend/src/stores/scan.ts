import { computed, ref } from 'vue'
import { defineStore } from 'pinia'

import { reportError } from '@/api/client'
import type { Analysis, AnalysisStatus, ProjectSummary } from '@/api/types'
import { i18n } from '@/locales'

/** 后端通过 SSE 推送的扫描状态事件 */
export interface ScanEvent {
  type: 'created' | 'progress' | 'finished'
  analysisId: string
  projectId: string
  status: AnalysisStatus
  progress: number
  stage: string
}

/** 单个项目当前进行中的扫描快照，供顶栏、项目列表与项目详情共享 */
export interface ActiveScan {
  analysisId: string
  projectId: string
  status: AnalysisStatus
  progress: number
  stage: string
}

type EventListener = (ev: ScanEvent) => void
type ReadyListener = () => void

/** 断线多久后放弃浏览器自动重连，改为手动重建连接 */
const RECONNECT_AFTER = 30_000

function isActiveStatus(status: string | undefined): boolean {
  return status === 'pending' || status === 'running' || status === 'canceling'
}

/**
 * 全局扫描事件与进行中任务共享仓库
 *
 * 全应用只维护一条 EventSource('/api/v1/events') 连接，避免在列表页和详情页间
 * 切换时反复断连重连，并把实时进度与运行中任务数同步给顶栏及所有视图
 */
export const useScanStore = defineStore('scan', () => {
  const connected = ref(false)
  const activeByProject = ref<Record<string, ActiveScan>>({})

  const runningCount = computed(() => Object.keys(activeByProject.value).length)

  const eventListeners = new Set<EventListener>()
  const readyListeners = new Set<ReadyListener>()

  let source: EventSource | null = null
  let reconnectTimer: ReturnType<typeof setTimeout> | null = null
  let forced = false
  // 事件流是持续的，格式异常只在第一条时提示，避免刷屏
  let reportedMalformed = false

  function clearReconnect() {
    if (reconnectTimer) {
      clearTimeout(reconnectTimer)
      reconnectTimer = null
    }
  }

  function applyEvent(ev: ScanEvent) {
    if (ev.type === 'finished' || !isActiveStatus(ev.status)) {
      if (ev.projectId in activeByProject.value) {
        const next = { ...activeByProject.value }
        delete next[ev.projectId]
        activeByProject.value = next
      }
      return
    }

    const prev = activeByProject.value[ev.projectId]
    // canceling 已落库后，后端后续未退出的 progress 事件不能把状态覆盖回 running
    const status = prev?.status === 'canceling' ? 'canceling' : ev.status
    activeByProject.value = {
      ...activeByProject.value,
      [ev.projectId]: {
        analysisId: ev.analysisId || prev?.analysisId || '',
        projectId: ev.projectId,
        status,
        progress: ev.progress,
        stage: ev.stage,
      },
    }
  }

  function rebuild() {
    clearReconnect()
    source?.close()
    source = null
    forced = true
    connect()
  }

  function connect() {
    if (source || typeof EventSource === 'undefined') return

    const es = new EventSource('/api/v1/events')
    source = es

    es.addEventListener('ready', () => {
      connected.value = true
      clearReconnect()
      reportedMalformed = false
      for (const fn of readyListeners) fn()
    })

    es.addEventListener('scan', (e) => {
      let event: ScanEvent
      try {
        event = JSON.parse((e as MessageEvent).data) as ScanEvent
      } catch (error) {
        if (!reportedMalformed) {
          reportedMalformed = true
          reportError(error, i18n.global.t('errors.scanEventMalformed'))
        }
        return
      }
      applyEvent(event)
      for (const fn of eventListeners) fn(event)
    })

    es.onerror = () => {
      if (es !== source) return
      connected.value = false
      if (forced) {
        forced = false
        reportError(null, i18n.global.t('errors.scanEventsLost'))
        return
      }
      if (reconnectTimer) return
      reconnectTimer = setTimeout(rebuild, RECONNECT_AFTER)
    }
  }

  function disconnect() {
    clearReconnect()
    source?.close()
    source = null
    connected.value = false
  }

  function subscribe(onEvent: EventListener, onReady?: ReadyListener): () => void {
    eventListeners.add(onEvent)
    if (onReady) readyListeners.add(onReady)
    connect()

    return () => {
      eventListeners.delete(onEvent)
      if (onReady) readyListeners.delete(onReady)
    }
  }

  /** 用接口拉回来的项目列表对齐活跃扫描映射 */
  function syncFromProjects(projects: ProjectSummary[]) {
    const next: Record<string, ActiveScan> = {}
    for (const p of projects) {
      if (p.inFlight && isActiveStatus(p.inFlight.status)) {
        next[p.id] = {
          analysisId: p.inFlight.id,
          projectId: p.id,
          status: p.inFlight.status,
          progress: p.inFlight.progress ?? 0,
          stage: p.inFlight.stage ?? '',
        }
      }
    }
    activeByProject.value = next
  }

  /** 用单个项目的详情结果对齐该项目的活跃扫描状态 */
  function syncProject(projectId: string, inFlight: Analysis | null) {
    if (inFlight && isActiveStatus(inFlight.status)) {
      activeByProject.value = {
        ...activeByProject.value,
        [projectId]: {
          analysisId: inFlight.id,
          projectId,
          status: inFlight.status,
          progress: inFlight.progress ?? 0,
          stage: inFlight.stage ?? '',
        },
      }
      return
    }
    if (projectId in activeByProject.value) {
      const next = { ...activeByProject.value }
      delete next[projectId]
      activeByProject.value = next
    }
  }

  return {
    connected,
    activeByProject,
    runningCount,
    connect,
    disconnect,
    subscribe,
    syncFromProjects,
    syncProject,
  }
})
