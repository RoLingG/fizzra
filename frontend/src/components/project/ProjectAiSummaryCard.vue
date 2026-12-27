<script setup lang="ts">
// 项目「AI 诊断」统一工作台：顶部三态切换「分步修复指令 / 诊断报告 / 本地提示词」，
// 两种 AI 提炼模式独立后台异步生成并自动落盘，切换视图或刷新不中断、不丢失，支持居中「专注阅读」弹窗
import { computed, onBeforeUnmount, reactive, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import { useI18n } from 'vue-i18n'

import { aiApi, reportError } from '@/api/client'
import type { AIAnalysisMode, AIInsight, AIPromptPack, AISendPreview } from '@/api/types'
import { useConfirmDialog } from '@/composables/useConfirmDialog'
import ConfirmDialog from '@/components/ConfirmDialog.vue'
import HelpTip from '@/components/HelpTip.vue'
import SegmentedSwitch from '@/components/SegmentedSwitch.vue'
import { renderSimpleMarkdown } from '@/utils/simpleMarkdown'

type WorkspaceTab = AIAnalysisMode | 'local_pack'

interface ModeRuntime {
  loading: boolean
  streaming: boolean
  insight: AIInsight | null
  buffer: string
  errorMsg: string
  abort: AbortController | null
}

const props = defineProps<{
  projectId: string
  analysisId: string
}>()

const router = useRouter()
const { t, locale } = useI18n()
const confirmDialog = useConfirmDialog()

const activeTab = ref<WorkspaceTab>('fix_prompt')
const preview = ref<AISendPreview | null>(null)
const readerOpen = ref(false)

// 两种 BYOK 模式各自维护独立状态与 SSE 订阅，切来切去互不打断
const modeState = reactive<Record<AIAnalysisMode, ModeRuntime>>({
  fix_prompt: { loading: false, streaming: false, insight: null, buffer: '', errorMsg: '', abort: null },
  scan_summary: { loading: false, streaming: false, insight: null, buffer: '', errorMsg: '', abort: null },
})

// 零 Token 本地确定性修复提示词状态
const packLoading = ref(false)
const promptPack = ref<AIPromptPack | null>(null)
const packFilters = reactive({
  critical: true,
  error: true,
  warning: true,
  info: false,
  newOnly: false,
  includeTransitive: false,
})

const prefsOpen = ref(false)
const prefsSaving = ref(false)
const prefsForm = reactive({
  note: '',
  includeRepoGuide: false,
  repoGuideFile: '',
})

const tabOptions = computed(() => [
  {
    value: 'fix_prompt' as WorkspaceTab,
    label: t('ai.modeFixPrompt'),
    badge: modeState.fix_prompt.streaming ? t('ai.runningBadge') : undefined,
  },
  {
    value: 'scan_summary' as WorkspaceTab,
    label: t('ai.modeScanSummary'),
    badge: modeState.scan_summary.streaming ? t('ai.runningBadge') : undefined,
  },
  {
    value: 'local_pack' as WorkspaceTab,
    label: t('ai.modeLocalPack'),
  },
])

const isLocalTab = computed(() => activeTab.value === 'local_pack')
const currentAIMode = computed<AIAnalysisMode>(() =>
  activeTab.value === 'scan_summary' ? 'scan_summary' : 'fix_prompt',
)
const currentModeState = computed(() => modeState[currentAIMode.value])

const selectedSeverities = computed(() => {
  const list: string[] = []
  if (packFilters.critical) list.push('critical')
  if (packFilters.error) list.push('error')
  if (packFilters.warning) list.push('warning')
  if (packFilters.info) list.push('info')
  return list
})

const packStatsText = computed(() => {
  const p = promptPack.value
  if (!p) return ''
  if (p.includedCount === 0) {
    return t('ai.promptPackStatsZero', { tokens: p.estimatedTokens })
  }
  if (p.totalMatched > p.includedCount) {
    return t('ai.promptPackStatsTruncated', {
      included: p.includedCount,
      total: p.totalMatched,
      files: p.fileCount,
      tokens: p.estimatedTokens,
    })
  }
  return t('ai.promptPackStats', {
    included: p.includedCount,
    files: p.fileCount,
    tokens: p.estimatedTokens,
  })
})

const modelBadge = computed(() => {
  if (isLocalTab.value) return packStatsText.value
  const st = currentModeState.value
  if (st.insight) {
    return st.insight.providerName === st.insight.model
      ? st.insight.model
      : `${st.insight.providerName} · ${st.insight.model}`
  }
  if (preview.value?.hasProvider) {
    const suffix = preview.value.isLocal ? t('ai.localTag') : preview.value.host
    return suffix ? `${preview.value.providerName} · ${suffix}` : (preview.value.providerName ?? '')
  }
  return ''
})

const activeMarkdown = computed(() => {
  if (isLocalTab.value) {
    return selectedSeverities.value.length > 0 ? (promptPack.value?.promptMd ?? '') : ''
  }
  const st = currentModeState.value
  return st.streaming ? st.buffer : (st.insight?.contentMd ?? '')
})

const renderedHtml = computed(() => renderSimpleMarkdown(activeMarkdown.value))

const activeHeading = computed(() => {
  if (activeTab.value === 'local_pack') return t('ai.promptPackHeading')
  if (activeTab.value === 'scan_summary') return t('ai.summaryHeading')
  return t('ai.modeFixPrompt')
})

const generateBtnLabel = computed(() => {
  const st = currentModeState.value
  if (st.insight) return t('ai.regenerateSummary')
  return currentAIMode.value === 'fix_prompt' ? t('ai.generateFixPrompt') : t('ai.generateSummary')
})

const emptyHintText = computed(() =>
  currentAIMode.value === 'fix_prompt' ? t('ai.fixPromptHint') : t('ai.summaryHint'),
)

let packReqSeq = 0

async function loadPromptPack() {
  if (!props.analysisId) return
  if (selectedSeverities.value.length === 0) {
    promptPack.value = null
    return
  }
  const seq = ++packReqSeq
  packLoading.value = true
  try {
    const res = await aiApi.getPromptPack(props.analysisId, {
      severities: selectedSeverities.value,
      newOnly: packFilters.newOnly,
      includeTransitive: packFilters.includeTransitive,
      lang: locale.value,
    })
    if (seq === packReqSeq) promptPack.value = res
  } catch {
    if (seq === packReqSeq) promptPack.value = null
  } finally {
    if (seq === packReqSeq) packLoading.value = false
  }
}

async function loadMode(mode: AIAnalysisMode) {
  if (!props.analysisId) return
  const st = modeState[mode]
  st.loading = true
  st.errorMsg = ''
  try {
    const env = await aiApi.getAnalysisSummary(props.analysisId, mode)
    st.insight = env.insight
    preview.value = env.preview
    // 若后端该模式任务仍在后台生成中，立即恢复已生成缓冲并无缝续传 SSE
    if (env.activeJob?.running) {
      st.buffer = env.activeJob.buffer
      if (!st.streaming) {
        void runModeStream(mode, true)
      }
    } else if (!st.streaming) {
      st.buffer = ''
    }
  } catch {
    st.insight = null
  } finally {
    st.loading = false
  }
}

async function loadAllModes() {
  detachAllStreams()
  await Promise.all([loadMode('fix_prompt'), loadMode('scan_summary')])
}

async function generateActiveMode() {
  const mode = currentAIMode.value
  const st = modeState[mode]
  if (st.streaming || !props.analysisId) return
  const p = preview.value
  if (!p?.hasProvider) {
    ElMessage.warning(t('ai.noProviderWarn'))
    return
  }
  if (p.offlineBlocked) {
    ElMessage.warning(t('ai.offlineBlockedWarn'))
    return
  }

  // 外发至非本机端点前使用项目统一的结构化确认框展示端点、模型、范围与脱敏边界
  if (!p.isLocal) {
    const leadKey = mode === 'fix_prompt' ? 'ai.confirmLeadFixPrompt' : 'ai.confirmLeadSummary'
    const confirmed = await confirmDialog.ask({
      title: t('ai.confirmSendTitle'),
      body: t(leadKey),
      facts: [
        { label: t('ai.confirmFactHost'), value: p.host || '-', mono: true },
        { label: t('ai.confirmFactModel'), value: p.model || '-', mono: true },
        {
          label: t('ai.confirmFactScope'),
          value: t('ai.confirmFactScopeSummary', { count: p.sampleCount ?? 0 }),
        },
      ],
      note: t('ai.confirmPrivacyNote'),
      confirmText: t('ai.confirmProceed'),
    })
    if (!confirmed) return
  }

  st.buffer = ''
  await runModeStream(mode, false)
}

async function runModeStream(mode: AIAnalysisMode, attachOnly: boolean) {
  const st = modeState[mode]
  detachModeStream(mode)

  st.streaming = true
  st.errorMsg = ''
  const controller = new AbortController()
  st.abort = controller
  const analysisId = props.analysisId
  let receivedFirstSnapshot = false

  try {
    await aiApi.streamAnalysisSummary(
      analysisId,
      { lang: locale.value, mode, attachOnly },
      {
        onDelta: (delta) => {
          // 续传首帧已包含后端完整历史缓冲，直接覆盖避免与快照重复
          if (attachOnly && !receivedFirstSnapshot) {
            receivedFirstSnapshot = true
            st.buffer = delta
            return
          }
          st.buffer += delta
        },
        onDone: (saved) => {
          if (saved) st.insight = saved
          st.buffer = ''
        },
        onError: (msg) => {
          st.errorMsg = msg
        },
      },
      controller.signal,
    )
  } catch (error) {
    if ((error as Error)?.name !== 'AbortError') {
      st.errorMsg = (error as Error)?.message || t('ai.streamFailed')
    }
  } finally {
    if (st.abort === controller) {
      st.streaming = false
      st.abort = null
    }
  }
}

/** 仅断开本地 SSE 连接，不中止后端异步生成与落盘 */
function detachModeStream(mode: AIAnalysisMode) {
  const st = modeState[mode]
  if (st.abort) {
    st.abort.abort()
    st.abort = null
  }
  st.streaming = false
}

function detachAllStreams() {
  detachModeStream('fix_prompt')
  detachModeStream('scan_summary')
}

/** 用户显式点击「停止」：同时取消后端对应模式的后台生成任务 */
async function cancelActiveMode() {
  const mode = currentAIMode.value
  detachModeStream(mode)
  if (props.analysisId) {
    await aiApi.cancelAnalysisSummary(props.analysisId, mode).catch(() => {})
  }
}

async function copyActive() {
  if (!activeMarkdown.value) return
  try {
    await navigator.clipboard.writeText(activeMarkdown.value)
    if (activeTab.value === 'local_pack') {
      ElMessage.success(t('ai.promptPackCopied'))
    } else if (activeTab.value === 'fix_prompt') {
      ElMessage.success(t('ai.copiedFixPrompt'))
    } else {
      ElMessage.success(t('ai.copiedSummary'))
    }
  } catch {
    ElMessage.info(activeMarkdown.value)
  }
}

async function openPrefs() {
  try {
    const prefs = await aiApi.getProjectPrefs(props.projectId)
    prefsForm.note = prefs.note ?? ''
    prefsForm.includeRepoGuide = Boolean(prefs.includeRepoGuide)
    prefsForm.repoGuideFile = prefs.repoGuideFile ?? ''
    prefsOpen.value = true
  } catch (error) {
    reportError(error, t('ai.loadPrefsError'))
  }
}

async function savePrefs() {
  prefsSaving.value = true
  try {
    await aiApi.saveProjectPrefs(props.projectId, {
      note: prefsForm.note,
      includeRepoGuide: prefsForm.includeRepoGuide,
    })
    prefsOpen.value = false
    ElMessage.success(t('ai.prefsSaved'))
    await Promise.all([loadPromptPack(), loadMode('fix_prompt'), loadMode('scan_summary')])
  } catch (error) {
    reportError(error, t('ai.savePrefsError'))
  } finally {
    prefsSaving.value = false
  }
}

watch(
  [
    () => props.analysisId,
    () => locale.value,
    () => packFilters.critical,
    () => packFilters.error,
    () => packFilters.warning,
    () => packFilters.info,
    () => packFilters.newOnly,
    () => packFilters.includeTransitive,
  ],
  () => void loadPromptPack(),
  { immediate: true },
)

watch(() => props.analysisId, () => void loadAllModes(), { immediate: true })
onBeforeUnmount(detachAllStreams)
</script>

<template>
  <section
    class="card panel ai-workspace no-card-wave stagger-item"
    :style="{ '--i': 0 }"
    v-loading="isLocalTab ? packLoading : currentModeState.loading"
  >
    <div class="panel-head-bar ai-bar">
      <div class="ai-bar-left">
        <SegmentedSwitch
          v-model="activeTab"
          :options="tabOptions"
          size="md"
          tone="accent"
          :aria-label="t('ai.refineHeading')"
        />
        <span v-if="modelBadge" class="pill mono model-pill">{{ modelBadge }}</span>
      </div>

      <div class="ai-bar-actions">
        <el-button size="small" text :icon="'Setting'" @click="openPrefs">
          {{ t('ai.prefsBtn') }}
        </el-button>

        <template v-if="isLocalTab">
          <el-button
            size="small"
            type="primary"
            :icon="'CopyDocument'"
            :disabled="!activeMarkdown"
            @click="copyActive"
          >
            {{ t('ai.promptPackCopy') }}
          </el-button>
        </template>

        <template v-else>
          <el-button
            v-if="!preview?.hasProvider"
            size="small"
            @click="router.push({ name: 'system' })"
          >
            {{ t('ai.configureInSystem') }}
          </el-button>
          <template v-else>
            <el-button
              v-if="currentModeState.streaming"
              size="small"
              :icon="'Close'"
              @click="cancelActiveMode"
            >
              {{ t('ai.stopBtn') }}
            </el-button>
            <el-button
              v-else
              size="small"
              type="primary"
              :icon="'Refresh'"
              :disabled="preview.offlineBlocked"
              @click="generateActiveMode"
            >
              {{ generateBtnLabel }}
            </el-button>
          </template>

          <el-button
            v-if="activeMarkdown && !currentModeState.streaming"
            size="small"
            :icon="'CopyDocument'"
            @click="copyActive"
          >
            {{ t('common.copy') }}
          </el-button>
        </template>

        <el-button
          v-if="activeMarkdown"
          size="small"
          text
          @click="readerOpen = true"
        >
          {{ t('ai.focusRead') }}
        </el-button>
      </div>
    </div>

    <Transition name="fz-swap" mode="out-in">
      <!-- 本地零 Token 修复提示词视图 -->
      <div v-if="isLocalTab" key="local" class="workspace-pane">
        <div class="filter-strip">
          <el-checkbox v-model="packFilters.critical" size="small">
            {{ t('severity.critical') }}
          </el-checkbox>
          <el-checkbox v-model="packFilters.error" size="small">
            {{ t('severity.error') }}
          </el-checkbox>
          <el-checkbox v-model="packFilters.warning" size="small">
            {{ t('severity.warning') }}
          </el-checkbox>
          <el-checkbox v-model="packFilters.info" size="small">
            {{ t('severity.info') }}
          </el-checkbox>

          <span class="filter-divider" aria-hidden="true" />

          <el-checkbox v-model="packFilters.newOnly" size="small">
            {{ t('ai.filterNewOnly') }}
          </el-checkbox>
          <el-checkbox v-model="packFilters.includeTransitive" size="small">
            {{ t('ai.filterIncludeTransitive') }}
          </el-checkbox>
        </div>

        <p v-if="selectedSeverities.length === 0" class="muted hint-line">
          {{ t('ai.promptPackSelectSeverity') }}
        </p>
        <div v-else-if="activeMarkdown" class="doc-surface">
          <div class="md-body doc-measure" v-html="renderedHtml" />
        </div>
      </div>

      <!-- BYOK 深度提炼双模式视图（后台异步生成，切换不丢失） -->
      <div v-else :key="currentAIMode" class="workspace-pane">
        <p v-if="preview?.offlineBlocked" class="muted hint-line">
          {{ t('ai.offlineBlockedWarn') }}
        </p>
        <p v-else-if="currentModeState.errorMsg" class="error-line">
          {{ currentModeState.errorMsg }}
        </p>

        <div v-if="activeMarkdown" class="doc-surface">
          <div class="md-body doc-measure" v-html="renderedHtml" />
        </div>
        <p v-else-if="preview?.hasProvider && !currentModeState.streaming" class="muted hint-line">
          {{ emptyHintText }}
        </p>
      </div>
    </Transition>

    <!-- 屏幕正中「专注阅读」大弹窗：适合长篇分步修复指令与诊断报告沉浸阅读 -->
    <el-dialog
      v-model="readerOpen"
      width="min(960px, 92vw)"
      class="fz-dialog reader-dialog"
      align-center
      :show-close="false"
      append-to-body
    >
      <template #header="{ titleId, titleClass }">
        <div class="fz-dialog-head">
          <div class="fz-dialog-head-main">
            <span :id="titleId" :class="titleClass" class="fz-dialog-title">{{ activeHeading }}</span>
            <span v-if="modelBadge" class="pill mono model-pill">{{ modelBadge }}</span>
          </div>
          <button
            type="button"
            class="fz-dialog-close"
            :aria-label="t('common.close')"
            @click="readerOpen = false"
          >
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round">
              <path d="M18 6 6 18M6 6l12 12" />
            </svg>
          </button>
        </div>
      </template>

      <div class="md-body reader-body" v-html="renderedHtml" />

      <template #footer>
        <el-button @click="readerOpen = false">{{ t('common.close') }}</el-button>
        <el-button type="primary" :icon="'CopyDocument'" :disabled="!activeMarkdown" @click="copyActive">
          {{ t('common.copy') }}
        </el-button>
      </template>
    </el-dialog>

    <!-- 项目 AI 上下文偏好弹窗 -->
    <el-dialog
      v-model="prefsOpen"
      width="500px"
      class="fz-dialog"
      align-center
      :show-close="false"
      append-to-body
    >
      <template #header="{ titleId, titleClass }">
        <div class="fz-dialog-head">
          <span :id="titleId" :class="titleClass" class="fz-dialog-title">{{ t('ai.prefsTitle') }}</span>
          <button
            type="button"
            class="fz-dialog-close"
            :aria-label="t('common.close')"
            @click="prefsOpen = false"
          >
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round">
              <path d="M18 6 6 18M6 6l12 12" />
            </svg>
          </button>
        </div>
      </template>

      <el-form label-position="top" class="fz-group-stack">
        <div class="fz-group">
          <div class="fz-group-head">
            <div class="fz-group-title-wrap">
              <span class="fz-group-title">{{ t('ai.sectionPrefsNote') }}</span>
              <HelpTip :content="t('ai.prefsNotePlaceholder')" />
            </div>
          </div>

          <el-form-item>
            <el-input
              v-model="prefsForm.note"
              type="textarea"
              :rows="4"
              maxlength="2000"
              show-word-limit
              :placeholder="t('ai.prefsNotePlaceholder')"
            />
          </el-form-item>
        </div>

        <div class="fz-group">
          <div class="fz-group-head">
            <div class="fz-group-title-wrap">
              <span class="fz-group-title">{{ t('ai.sectionPrefsGuide') }}</span>
              <HelpTip
                :content="
                  prefsForm.repoGuideFile
                    ? t('ai.prefsGuideFound', { file: prefsForm.repoGuideFile })
                    : t('ai.prefsGuideNotFound')
                "
              />
            </div>
            <span class="pill mono guide-pill">
              {{
                prefsForm.repoGuideFile
                  ? t('ai.prefsGuideFoundBadge', { file: prefsForm.repoGuideFile })
                  : t('ai.prefsGuideNoneBadge')
              }}
            </span>
          </div>

          <el-form-item class="guide-item">
            <el-checkbox v-model="prefsForm.includeRepoGuide">
              {{ t('ai.prefsGuideLabel') }}
            </el-checkbox>
          </el-form-item>
        </div>
      </el-form>

      <template #footer>
        <el-button @click="prefsOpen = false">{{ t('common.cancel') }}</el-button>
        <el-button type="primary" :loading="prefsSaving" @click="savePrefs">{{ t('common.save') }}</el-button>
      </template>
    </el-dialog>

    <ConfirmDialog :state="confirmDialog.state" @settle="confirmDialog.settle" />
  </section>
</template>

<style scoped>
.ai-workspace {
  padding: var(--s-lg);
}

.ai-bar {
  align-items: center;
}

.ai-bar-left {
  display: flex;
  align-items: center;
  gap: var(--s-xs);
  flex-wrap: wrap;
}

.ai-bar-actions {
  display: flex;
  align-items: center;
  gap: var(--s-xs);
  flex-wrap: wrap;
}

.model-pill {
  font-size: 12px;
  padding: 2px 10px;
  color: var(--text-muted);
}

.workspace-pane {
  display: flex;
  flex-direction: column;
  gap: var(--s-sm);
}

.filter-strip {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--s-xs) var(--s-md);
  padding: 8px 12px;
  border-radius: var(--r-sm);
  background: var(--bg-sunken);
  border: 1px solid var(--border);
}

.filter-strip :deep(.el-checkbox) {
  height: auto;
  margin-right: 0;
}

.filter-divider {
  width: 1px;
  height: 14px;
  background: var(--border);
}

.doc-surface {
  padding: 20px 24px;
  border-radius: var(--r-md);
  background: var(--bg);
  border: 1px solid var(--border);
}

/* 居中舒适阅读宽度，同时允许宽表格铺满容器 */
.doc-measure {
  max-width: 880px;
  margin: 0 auto;
  font-size: 14px;
  line-height: 1.75;
  color: var(--text);
}

.reader-body {
  max-height: 68vh;
  overflow-y: auto;
  padding-right: 6px;
  font-size: 14.5px;
  line-height: 1.8;
  color: var(--text);
}

.hint-line {
  margin: 4px 0 0;
  font-size: 13px;
  line-height: 1.6;
}

.error-line {
  margin: 4px 0 0;
  font-size: 13px;
  color: var(--sev-error);
}

.guide-item {
  margin-bottom: 0;
}

.guide-pill {
  font-size: 11.5px;
  padding: 2px 8px;
  color: var(--text-muted);
}
</style>
