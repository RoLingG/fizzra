import axios, { type AxiosError, type AxiosInstance } from 'axios'
import { ElMessage } from 'element-plus'

import { i18n } from '@/locales'

import type {
  AIAnalysisMode,
  AIInsight,
  AIInsightEnvelope,
  AIProjectPrefs,
  AIPromptPack,
  AIPromptPackQuery,
  AIProvider,
  AIProviderList,
  Analysis,
  AnalysisDetail,
  AnalysisDiff,
  AnalyzerReadiness,
  CreateProjectInput,
  DetectedProject,
  DirListing,
  Envelope,
  Issue,
  IssueQuery,
  IssueStats,
  Project,
  ProjectOverview,
  ProjectSummary,
  QualityGate,
  Rule,
  SaveAIProviderInput,
  ScanPreflight,
  SystemInfo,
  TrendPoint,
} from './types'

// 调用方只拿数据或 ApiError，永远不碰信封
const http: AxiosInstance = axios.create({
  baseURL: '/api/v1',
  timeout: 120_000,
  headers: { 'Content-Type': 'application/json' },
})

export class ApiError extends Error {
  code: string
  status: number

  constructor(message: string, code: string, status: number) {
    super(message)
    this.name = 'ApiError'
    this.code = code
    this.status = status
  }
}

function unwrap<T>(payload: Envelope<T>): T {
  if (payload.error) {
    throw new ApiError(payload.error.message, payload.error.code, 0)
  }
  return payload.data as T
}

http.interceptors.response.use(
  (response) => response,
  async (error: AxiosError<Envelope<unknown>>) => {
    // blob 下载出错时 data 是 Blob 不是信封，直接读 .error 只会得到一句泛化的网络错误
    let body = error.response?.data as Envelope<unknown> | Blob | undefined
    if (body instanceof Blob) {
      try {
        body = JSON.parse(await body.text()) as Envelope<unknown>
      } catch {
        body = undefined
      }
    }
    // 优先用服务端的结构化错误，没有则回退传输层
    const envelope = body as Envelope<unknown> | undefined
    if (envelope?.error) {
      return Promise.reject(new ApiError(envelope.error.message, envelope.error.code, error.response?.status ?? 0))
    }
    const message =
      error.code === 'ECONNABORTED'
        ? i18n.global.t('errors.timeout')
        : error.message || i18n.global.t('errors.network')
    return Promise.reject(new ApiError(message, 'network_error', error.response?.status ?? 0))
  },
)

/** 按 error.code 查翻译，服务端英文文本只作回退 */
export function reportError(error: unknown, fallback?: string) {
  const message =
    error instanceof ApiError
      ? messageForCode(error.code) ?? error.message
      : (fallback ?? i18n.global.t('errors.generic'))
  ElMessage({ type: 'error', message, duration: 6000, showClose: true })
}

function messageForCode(code: string): string | undefined {
  const map: Record<string, string> = {
    not_found: 'errors.notFound',
    conflict: 'errors.conflict',
    invalid_input: 'errors.invalidInput',
    internal_error: 'errors.internalError',
    queue_full: 'errors.queueFull',
  }
  const key = map[code]
  return key ? i18n.global.t(key) : undefined
}

export const systemApi = {
  async info(): Promise<SystemInfo> {
    const { data } = await http.get<Envelope<SystemInfo>>('/system/info')
    return unwrap(data)
  },
  async analyzers(): Promise<AnalyzerReadiness[]> {
    const { data } = await http.get<Envelope<AnalyzerReadiness[]>>('/analyzers')
    return unwrap(data) ?? []
  },
  /** 联网开关是服务端设置，漏洞通告库由跑扫描的机器去取 */
  async setOffline(enabled: boolean): Promise<void> {
    await http.put('/system/offline', { enabled })
  },
  /** 运行时更新扫描总并发与重型组并发上限（传 0 恢复按核数自适应默认），返回刷新后的 SystemInfo */
  async setConcurrency(concurrency: number, heavyConcurrency: number): Promise<SystemInfo> {
    const { data } = await http.put<Envelope<SystemInfo>>('/system/concurrency', {
      concurrency,
      heavyConcurrency,
    })
    return unwrap(data)
  },
  /** 提交整份配置映射 */
  async setAnalyzerOptions(name: string, options: Record<string, string>): Promise<void> {
    await http.put(`/system/analyzers/${encodeURIComponent(name)}/options`, options)
  },
  /** 替换自定义工具目录并触发服务端立即重探，返回刷新后的 SystemInfo */
  async setToolDirs(toolDirs: string[]): Promise<SystemInfo> {
    const { data } = await http.put<Envelope<SystemInfo>>('/system/tool-dirs', { toolDirs })
    return unwrap(data)
  },
  /** 清空探测缓存并重新探测全部外部工具 */
  async reprobe(): Promise<SystemInfo> {
    const { data } = await http.post<Envelope<SystemInfo>>('/system/reprobe')
    return unwrap(data)
  },
  /** 列出服务端本机指定目录下的子文件夹，供自定义工具目录弹窗浏览选择 */
  async listDirs(path?: string): Promise<DirListing> {
    const params = path ? { path } : undefined
    const { data } = await http.get<Envelope<DirListing>>('/system/dirs', { params })
    return unwrap(data)
  },
}

export const projectApi = {
  async list(): Promise<ProjectSummary[]> {
    const { data } = await http.get<Envelope<ProjectSummary[]>>('/projects')
    return unwrap(data) ?? []
  },

  async get(id: string): Promise<Project> {
    const { data } = await http.get<Envelope<Project>>(`/projects/${encodeURIComponent(id)}`)
    return unwrap(data)
  },

  async overview(id: string): Promise<ProjectOverview> {
    const { data } = await http.get<Envelope<ProjectOverview>>(`/projects/${encodeURIComponent(id)}/overview`)
    return unwrap(data)
  },

  /** 自动识别本地目录的主语言、框架与多模块布局 */
  async detect(localPath: string): Promise<DetectedProject> {
    const { data } = await http.post<Envelope<DetectedProject>>('/projects/detect', { localPath })
    return unwrap(data)
  },

  async create(input: CreateProjectInput): Promise<Project> {
    const { data } = await http.post<Envelope<Project>>('/projects', input)
    return unwrap(data)
  },

  async update(id: string, input: Partial<CreateProjectInput>): Promise<Project> {
    const { data } = await http.patch<Envelope<Project>>(`/projects/${encodeURIComponent(id)}`, input)
    return unwrap(data)
  },

  async remove(id: string): Promise<void> {
    await http.delete(`/projects/${encodeURIComponent(id)}`)
  },

  /** 返回实际删掉的 ID。允许部分成功，某个 ID 可能已被别的标签页删掉 */
  async removeMany(ids: string[]): Promise<string[]> {
    const { data } = await http.delete<Envelope<{ deleted: string[] }>>('/projects', {
      data: { ids },
    })
    return unwrap(data).deleted ?? []
  },

  /** 按传入 ID 顺序持久化项目列表自定义排序 */
  async reorder(ids: string[]): Promise<void> {
    await http.put('/projects/reorder', { ids })
  },

  async trend(id: string, limit = 30): Promise<TrendPoint[]> {
    const { data } = await http.get<Envelope<TrendPoint[]>>(`/projects/${encodeURIComponent(id)}/trend`, {
      params: { limit },
    })
    return unwrap(data) ?? []
  },

  async getGate(id: string): Promise<QualityGate> {
    const { data } = await http.get<Envelope<QualityGate>>(`/projects/${encodeURIComponent(id)}/gate`)
    return unwrap(data)
  },

  async saveGate(id: string, gate: Partial<QualityGate>): Promise<QualityGate> {
    const { data } = await http.put<Envelope<QualityGate>>(`/projects/${encodeURIComponent(id)}/gate`, gate)
    return unwrap(data)
  },

  /** 入队前调用，blocked 为空即可直接开跑 */
  async preflight(id: string): Promise<ScanPreflight> {
    const { data } = await http.get<Envelope<ScanPreflight>>(
      `/projects/${encodeURIComponent(id)}/preflight`,
    )
    return unwrap(data)
  },
}

export const analysisApi = {
  async start(
    projectId: string,
    analyzers?: string[],
    opts?: { scope?: 'full' | 'changed'; baseRef?: string },
  ): Promise<Analysis> {
    const { data } = await http.post<Envelope<Analysis>>('/analyses', {
      projectId,
      analyzers: analyzers?.length ? analyzers : undefined,
      trigger: 'manual',
      scope: opts?.scope,
      baseRef: opts?.baseRef || undefined,
    })
    return unwrap(data)
  },

  async get(id: string): Promise<AnalysisDetail> {
    const { data } = await http.get<Envelope<AnalysisDetail>>(`/analyses/${encodeURIComponent(id)}`)
    return unwrap(data)
  },

  async cancel(id: string): Promise<Analysis> {
    const { data } = await http.post<Envelope<Analysis>>(`/analyses/${encodeURIComponent(id)}/cancel`)
    return unwrap(data)
  },

  async listForProject(projectId: string, limit = 50): Promise<Analysis[]> {
    const { data } = await http.get<Envelope<Analysis[]>>(`/projects/${encodeURIComponent(projectId)}/analyses`, {
      params: { limit },
    })
    return unwrap(data) ?? []
  },

  async stats(id: string): Promise<IssueStats> {
    const { data } = await http.get<Envelope<IssueStats>>(`/analyses/${encodeURIComponent(id)}/stats`)
    return unwrap(data)
  },

  async diff(targetId: string, baseId?: string): Promise<AnalysisDiff> {
    const params = baseId ? { base: baseId } : undefined
    const { data } = await http.get<Envelope<AnalysisDiff>>(
      `/analyses/${encodeURIComponent(targetId)}/diff`,
      { params },
    )
    return unwrap(data)
  },

  async issues(id: string, query: IssueQuery = {}): Promise<{ issues: Issue[]; total: number }> {
    // 数组以逗号分隔发送，与 Go 侧 handler 的 queryList 解析一致
    const params: Record<string, string | number> = {}
    if (query.severity?.length) params.severity = query.severity.join(',')
    if (query.analyzer?.length) params.analyzer = query.analyzer.join(',')
    if (query.rule?.length) params.rule = query.rule.join(',')
    if (query.status?.length) params.status = query.status.join(',')
    if (query.newOnly) params.newOnly = 'true'
    if (query.file) params.file = query.file
    if (query.search) params.search = query.search
    if (query.orderBy) params.orderBy = query.orderBy
    params.limit = query.limit ?? 50
    params.offset = query.offset ?? 0

    const { data } = await http.get<Envelope<Issue[]>>(`/analyses/${encodeURIComponent(id)}/issues`, { params })
    return { issues: unwrap(data) ?? [], total: data.meta?.total ?? 0 }
  },

  /** 走 blob 下载而非 window.open。Accept-Language 显式发，用面板语言而非系统语言 */
  async downloadReport(projectId: string, analysisId: string, format: ReportFormat = 'html'): Promise<void> {
    const response = await http.get(
      `/projects/${encodeURIComponent(projectId)}/report/${encodeURIComponent(analysisId)}`,
      {
        params: { format },
        responseType: 'blob',
        headers: { 'Accept-Language': i18n.global.locale.value },
      },
    )
    saveBlob(
      response.data,
      filenameFrom(response.headers['content-disposition'], `fizzra-report.${format}`),
    )
  },
}

/** 与后端 report.Format 一一对应 */
export type ReportFormat = 'html' | 'json' | 'sarif'

/** 认 filename*=UTF-8''…（中文项目名走这条）和 filename="…" 两种写法，缺失时用 fallback */
function filenameFrom(header: string | undefined, fallback: string): string {
  if (!header) return fallback

  const extended = /filename\*=UTF-8''([^;]+)/i.exec(header)
  if (extended) {
    try {
      return decodeURIComponent(extended[1])
    } catch {
      // 编码坏了就退回普通形式，不值得为此让下载失败
    }
  }

  const plain = /filename="?([^";]+)"?/i.exec(header)
  return plain ? plain[1] : fallback
}

/** 触发下载并释放临时地址 */
function saveBlob(blob: Blob, filename: string) {
  const url = URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = url
  link.download = filename
  document.body.appendChild(link)
  link.click()
  link.remove()
  setTimeout(() => URL.revokeObjectURL(url), 0)
}

export const issueApi = {
  async get(id: string): Promise<Issue> {
    const { data } = await http.get<Envelope<Issue>>(`/issues/${encodeURIComponent(id)}`)
    return unwrap(data)
  },

  async setStatus(id: string, status: string, note?: string): Promise<Issue> {
    const payload: { status: string; note?: string } = { status }
    if (note !== undefined) payload.note = note
    const { data } = await http.patch<Envelope<Issue>>(`/issues/${encodeURIComponent(id)}`, payload)
    return unwrap(data)
  },
}

export const ruleApi = {
  async list(): Promise<Rule[]> {
    const { data } = await http.get<Envelope<Rule[]>>('/rules')
    return unwrap(data) ?? []
  },

  async create(input: Partial<Rule>): Promise<Rule> {
    const { data } = await http.post<Envelope<Rule>>('/rules', input)
    return unwrap(data)
  },

  async update(id: string, input: Partial<Rule>): Promise<Rule> {
    const { data } = await http.put<Envelope<Rule>>(`/rules/${encodeURIComponent(id)}`, input)
    return unwrap(data)
  },

  async remove(id: string): Promise<void> {
    await http.delete(`/rules/${encodeURIComponent(id)}`)
  },

  async toggle(id: string, enabled: boolean): Promise<Rule> {
    const { data } = await http.post<Envelope<Rule>>(`/rules/${encodeURIComponent(id)}/toggle`, { enabled })
    return unwrap(data)
  },
}

interface AIStreamHandlers {
  onDelta: (text: string) => void
  onDone: (insight: AIInsight) => void
  onError: (message: string) => void
}

/** 使用原生 fetch 消费后端只读 AI SSE 流，支持 AbortController 随时中止 */
async function consumeAiStream(
  path: string,
  body: { providerId?: string; lang?: string; mode?: AIAnalysisMode; attachOnly?: boolean },
  handlers: AIStreamHandlers,
  signal?: AbortSignal,
): Promise<void> {
  const response = await fetch(`/api/v1${path}`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', Accept: 'text/event-stream' },
    body: JSON.stringify(body),
    signal,
  })
  if (!response.ok || !response.body) {
    handlers.onError(`HTTP ${response.status}`)
    return
  }

  const reader = response.body.getReader()
  const decoder = new TextDecoder()
  let buffer = ''
  let currentEvent = 'message'

  while (true) {
    const { done, value } = await reader.read()
    if (done) break
    buffer += decoder.decode(value, { stream: true })
    const lines = buffer.split(/\r?\n/)
    buffer = lines.pop() ?? ''

    for (const rawLine of lines) {
      const line = rawLine.trimEnd()
      if (line === '') {
        currentEvent = 'message'
        continue
      }
      if (line.startsWith('event:')) {
        currentEvent = line.slice(6).trim()
        continue
      }
      if (!line.startsWith('data:')) continue
      const payloadText = line.slice(5).trim()
      if (!payloadText) continue
      try {
        const parsed = JSON.parse(payloadText) as { text?: string; insight?: AIInsight; message?: string }
        if (currentEvent === 'delta' && parsed.text) {
          handlers.onDelta(parsed.text)
        } else if (currentEvent === 'done' && parsed.insight) {
          handlers.onDone(parsed.insight)
        } else if (currentEvent === 'error') {
          handlers.onError(parsed.message || 'AI request failed')
        }
      } catch {
        // 忽略非 JSON 心跳行
      }
    }
  }
}

export const aiApi = {
  async listProviders(): Promise<AIProviderList> {
    const { data } = await http.get<Envelope<AIProviderList>>('/ai/providers')
    return unwrap(data)
  },

  async createProvider(input: SaveAIProviderInput): Promise<AIProvider> {
    const { data } = await http.post<Envelope<AIProvider>>('/ai/providers', input)
    return unwrap(data)
  },

  async updateProvider(id: string, input: SaveAIProviderInput): Promise<AIProvider> {
    const { data } = await http.put<Envelope<AIProvider>>(`/ai/providers/${encodeURIComponent(id)}`, input)
    return unwrap(data)
  },

  async deleteProvider(id: string): Promise<void> {
    await http.delete(`/ai/providers/${encodeURIComponent(id)}`)
  },

  async testProvider(id: string): Promise<void> {
    await http.post(`/ai/providers/${encodeURIComponent(id)}/test`)
  },

  async listModels(input: {
    providerId?: string
    protocol: string
    baseUrl: string
    apiKey?: string
  }): Promise<string[]> {
    const { data } = await http.post<Envelope<{ models: string[] }>>('/ai/models', input)
    return unwrap(data)?.models ?? []
  },

  async getProjectPrefs(projectId: string): Promise<AIProjectPrefs> {
    const { data } = await http.get<Envelope<AIProjectPrefs>>(`/projects/${encodeURIComponent(projectId)}/ai/prefs`)
    return unwrap(data)
  },

  async saveProjectPrefs(projectId: string, prefs: AIProjectPrefs): Promise<AIProjectPrefs> {
    const { data } = await http.put<Envelope<AIProjectPrefs>>(
      `/projects/${encodeURIComponent(projectId)}/ai/prefs`,
      prefs,
    )
    return unwrap(data)
  },

  async getPromptPack(analysisId: string, query: AIPromptPackQuery = {}): Promise<AIPromptPack> {
    const params: Record<string, string | number> = {}
    if (query.severities?.length) params.severities = query.severities.join(',')
    if (query.newOnly) params.newOnly = 'true'
    if (query.includeTransitive) params.includeTransitive = 'true'
    if (query.limit) params.limit = query.limit
    if (query.lang) params.lang = query.lang
    const { data } = await http.get<Envelope<AIPromptPack>>(
      `/analyses/${encodeURIComponent(analysisId)}/ai/prompt-pack`,
      { params },
    )
    return unwrap(data)
  },

  async getAnalysisSummary(analysisId: string, mode?: AIAnalysisMode): Promise<AIInsightEnvelope> {
    const { data } = await http.get<Envelope<AIInsightEnvelope>>(
      `/analyses/${encodeURIComponent(analysisId)}/ai/summary`,
      { params: mode ? { mode } : undefined },
    )
    return unwrap(data)
  },

  streamAnalysisSummary(
    analysisId: string,
    opts: { providerId?: string; lang?: string; mode?: AIAnalysisMode; attachOnly?: boolean },
    handlers: AIStreamHandlers,
    signal?: AbortSignal,
  ): Promise<void> {
    return consumeAiStream(`/analyses/${encodeURIComponent(analysisId)}/ai/summary`, opts, handlers, signal)
  },

  async cancelAnalysisSummary(analysisId: string, mode?: AIAnalysisMode): Promise<void> {
    await http.post(`/analyses/${encodeURIComponent(analysisId)}/ai/summary/cancel`, { mode })
  },

  async getIssueExplain(issueId: string): Promise<AIInsightEnvelope> {
    const { data } = await http.get<Envelope<AIInsightEnvelope>>(
      `/issues/${encodeURIComponent(issueId)}/ai/explain`,
    )
    return unwrap(data)
  },

  streamIssueExplain(
    issueId: string,
    opts: { providerId?: string; lang?: string; attachOnly?: boolean },
    handlers: AIStreamHandlers,
    signal?: AbortSignal,
  ): Promise<void> {
    return consumeAiStream(`/issues/${encodeURIComponent(issueId)}/ai/explain`, opts, handlers, signal)
  },

  async cancelIssueExplain(issueId: string): Promise<void> {
    await http.post(`/issues/${encodeURIComponent(issueId)}/ai/explain/cancel`)
  },
}

export default http
