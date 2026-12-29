import { computed, ref } from 'vue'
import { defineStore } from 'pinia'

import { systemApi } from '@/api/client'
import type { AnalyzerReadiness, SystemInfo } from '@/api/types'

/**
 * 系统信息与工具就绪状态共享仓库
 *
 * 顶栏、系统页、总览页与项目表单共用这一份响应式状态，在系统页修改离线开关、
 * 增删工具目录、更新分析器选项或重新探测后，其他页面立即同步，不再靠全局
 * CustomEvent 拼接或重复请求 /api/v1/system/info
 */
export const useSystemStore = defineStore('system', () => {
  const info = ref<SystemInfo | null>(null)
  const loading = ref(false)
  let inFlight: Promise<SystemInfo | null> | null = null

  const analyzers = computed<AnalyzerReadiness[]>(() => info.value?.analyzers ?? [])
  const unavailable = computed<AnalyzerReadiness[]>(() => analyzers.value.filter((a) => !a.ready))
  const minScore = computed(() => info.value?.minScore ?? 0)

  async function fetch(force = false): Promise<SystemInfo | null> {
    if (!force && info.value) return info.value
    if (inFlight) return inFlight

    loading.value = true
    inFlight = systemApi
      .info()
      .then((data) => {
        info.value = data
        return data
      })
      .finally(() => {
        loading.value = false
        inFlight = null
      })
    return inFlight
  }

  function setInfo(next: SystemInfo) {
    info.value = next
  }

  async function setOffline(enabled: boolean): Promise<void> {
    await systemApi.setOffline(enabled)
    if (info.value) {
      info.value = { ...info.value, offline: enabled }
    }
  }

  async function setConcurrency(concurrency: number, heavyConcurrency: number): Promise<SystemInfo> {
    const next = await systemApi.setConcurrency(concurrency, heavyConcurrency)
    info.value = next
    return next
  }

  async function setToolDirs(dirs: string[]): Promise<SystemInfo> {
    const next = await systemApi.setToolDirs(dirs)
    info.value = next
    return next
  }

  async function reprobe(): Promise<SystemInfo> {
    const next = await systemApi.reprobe()
    info.value = next
    return next
  }

  async function setAnalyzerOptions(
    analyzerName: string,
    options: Record<string, string>,
  ): Promise<void> {
    await systemApi.setAnalyzerOptions(analyzerName, options)
    if (info.value) {
      info.value = {
        ...info.value,
        analyzerOptions: {
          ...(info.value.analyzerOptions ?? {}),
          [analyzerName]: options,
        },
      }
    }
  }

  return {
    info,
    loading,
    analyzers,
    unavailable,
    minScore,
    fetch,
    setInfo,
    setOffline,
    setConcurrency,
    setToolDirs,
    reprobe,
    setAnalyzerOptions,
  }
})
