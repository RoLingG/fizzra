<script setup lang="ts">
// 单问题只读 AI 解读区块：复用在问题详情抽屉与独立问题页面中，不写入用户源码
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import { useI18n } from 'vue-i18n'

import { aiApi } from '@/api/client'
import type { AIInsight, AISendPreview } from '@/api/types'
import { useConfirmDialog } from '@/composables/useConfirmDialog'
import ConfirmDialog from '@/components/ConfirmDialog.vue'
import { renderSimpleMarkdown } from '@/utils/simpleMarkdown'

const props = defineProps<{
  issueId: string
}>()

const router = useRouter()
const { t, locale } = useI18n()
const confirmDialog = useConfirmDialog()

const loading = ref(false)
const streaming = ref(false)
const expanded = ref(true)
const insight = ref<AIInsight | null>(null)
const preview = ref<AISendPreview | null>(null)
const streamBuffer = ref('')
const errorMsg = ref('')

let abortController: AbortController | null = null

const activeMarkdown = computed(() => (streaming.value ? streamBuffer.value : insight.value?.contentMd ?? ''))
const renderedHtml = computed(() => renderSimpleMarkdown(activeMarkdown.value))

// 收起态保留一行精简摘要预览，避免外框塌成空白占位盒
const collapsedPreview = computed(() => {
  const firstLine = activeMarkdown.value
    .split(/\r?\n/)
    .map((l) => l.replace(/^#+\s*/, '').replace(/[`*_~]/g, '').trim())
    .find((l) => l.length > 0)
  return firstLine ? firstLine.slice(0, 80) : t('ai.explainCollapsedHint')
})

async function loadCached() {
  if (!props.issueId) return
  detachStream()
  loading.value = true
  errorMsg.value = ''
  try {
    const env = await aiApi.getIssueExplain(props.issueId)
    insight.value = env.insight
    preview.value = env.preview
    expanded.value = true
    if (env.activeJob?.running) {
      streamBuffer.value = env.activeJob.buffer
      void runStream(true)
    } else {
      streamBuffer.value = ''
    }
  } catch {
    insight.value = null
    preview.value = null
  } finally {
    loading.value = false
  }
}

async function generateExplain() {
  if (streaming.value || !props.issueId) return
  const p = preview.value
  if (!p?.hasProvider) {
    ElMessage.warning(t('ai.noProviderWarn'))
    return
  }
  if (p.offlineBlocked) {
    ElMessage.warning(t('ai.offlineBlockedWarn'))
    return
  }

  if (!p.isLocal) {
    const confirmed = await confirmDialog.ask({
      title: t('ai.confirmSendTitle'),
      body: t('ai.confirmLeadExplain'),
      facts: [
        { label: t('ai.confirmFactHost'), value: p.host || '-', mono: true },
        { label: t('ai.confirmFactModel'), value: p.model || '-', mono: true },
        {
          label: t('ai.confirmFactScope'),
          value: t('ai.confirmFactScopeExplain', { file: p.file || t('common.projectWide') }),
          mono: true,
        },
      ],
      note: t('ai.confirmPrivacyNote'),
      confirmText: t('ai.confirmProceed'),
    })
    if (!confirmed) return
  }

  streamBuffer.value = ''
  await runStream(false)
}

async function runStream(attachOnly: boolean) {
  detachStream()
  streaming.value = true
  expanded.value = true
  errorMsg.value = ''
  const controller = new AbortController()
  abortController = controller
  let receivedFirstSnapshot = false

  try {
    await aiApi.streamIssueExplain(
      props.issueId,
      { lang: locale.value, attachOnly },
      {
        onDelta: (delta) => {
          // 续传首帧已含完整历史缓冲，避免与快照重复拼接
          if (attachOnly && !receivedFirstSnapshot) {
            receivedFirstSnapshot = true
            streamBuffer.value = delta
            return
          }
          streamBuffer.value += delta
        },
        onDone: (saved) => {
          if (saved) insight.value = saved
          streamBuffer.value = ''
        },
        onError: (msg) => {
          errorMsg.value = msg
        },
      },
      controller.signal,
    )
  } catch (error) {
    if ((error as Error)?.name !== 'AbortError') {
      errorMsg.value = (error as Error)?.message || t('ai.streamFailed')
    }
  } finally {
    if (abortController === controller) {
      streaming.value = false
      abortController = null
    }
  }
}

/** 仅断开当前 SSE 订阅，不中止后端仍在进行的异步生成与落盘 */
function detachStream() {
  if (abortController) {
    abortController.abort()
    abortController = null
  }
  streaming.value = false
}

/** 用户主动点击「停止」：同时通知后端取消后台生成任务 */
async function stopStream() {
  detachStream()
  if (props.issueId) {
    await aiApi.cancelIssueExplain(props.issueId).catch(() => {})
  }
}

async function copyMarkdown() {
  if (!activeMarkdown.value) return
  try {
    await navigator.clipboard.writeText(activeMarkdown.value)
    ElMessage.success(t('ai.copiedExplain'))
  } catch {
    ElMessage.info(activeMarkdown.value)
  }
}

watch(() => props.issueId, () => void loadCached(), { immediate: true })
onBeforeUnmount(detachStream)
</script>

<template>
  <div class="explain-block" v-loading="loading">
    <div class="explain-head">
      <h3 class="block-title">{{ t('ai.explainHeading') }}</h3>
      <div class="explain-actions">
        <el-button
          v-if="!preview?.hasProvider"
          size="small"
          text
          @click="router.push({ name: 'system' })"
        >
          {{ t('ai.configureInSystem') }}
        </el-button>
        <template v-else>
          <el-button v-if="streaming" size="small" :icon="'Close'" @click="stopStream">
            {{ t('ai.stopBtn') }}
          </el-button>
          <el-button
            v-else
            size="small"
            :icon="'Refresh'"
            :disabled="preview.offlineBlocked"
            @click="generateExplain"
          >
            {{ insight ? t('ai.regenerateExplain') : t('ai.explainBtn') }}
          </el-button>
        </template>
        <el-button
          v-if="activeMarkdown && !streaming"
          size="small"
          text
          :icon="'CopyDocument'"
          @click="copyMarkdown"
        >
          {{ t('common.copy') }}
        </el-button>
        <button
          v-if="activeMarkdown"
          type="button"
          class="collapse-toggle"
          :aria-expanded="expanded"
          @click="expanded = !expanded"
        >
          <span>{{ expanded ? t('ai.collapse') : t('ai.expand') }}</span>
          <svg class="collapse-chevron" :class="{ open: expanded }" viewBox="0 0 16 16" aria-hidden="true">
            <path d="M4 6l4 4 4-4" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" />
          </svg>
        </button>
      </div>
    </div>

    <div class="explain-box">
      <p v-if="preview?.offlineBlocked" class="muted hint">{{ t('ai.offlineBlockedWarn') }}</p>
      <p v-else-if="errorMsg" class="error-line">{{ errorMsg }}</p>
      <template v-else-if="activeMarkdown">
        <button
          v-if="!expanded"
          type="button"
          class="collapsed-summary"
          @click="expanded = true"
        >
          <span class="collapsed-preview">{{ collapsedPreview }}</span>
          <span class="collapsed-action">{{ t('ai.explainClickExpand') }}</span>
        </button>
        <div class="ai-collapse" :class="{ open: expanded }">
          <div class="ai-collapse-inner">
            <div class="md-body" v-html="renderedHtml" />
          </div>
        </div>
      </template>
      <p v-else class="muted hint">
        {{ preview?.hasProvider ? t('ai.explainHint') : t('ai.explainNoProviderHint') }}
      </p>
    </div>

    <ConfirmDialog :state="confirmDialog.state" @settle="confirmDialog.settle" />
  </div>
</template>

<style scoped>
.explain-block {
  display: flex;
  flex-direction: column;
  gap: var(--s-xxs);
}

.explain-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--s-xs);
  flex-wrap: wrap;
}

.block-title {
  font-size: 12.5px;
  font-weight: 600;
  letter-spacing: 0.05em;
  text-transform: uppercase;
  color: var(--text-muted);
  margin: 0;
}

.explain-actions {
  display: flex;
  align-items: center;
  gap: var(--s-xxs);
}

.collapse-toggle {
  display: inline-flex;
  align-items: center;
  gap: 3px;
  border: 0;
  background: none;
  padding: 3px 6px;
  border-radius: var(--r-sm);
  font-size: 12.5px;
  color: var(--text-muted);
  cursor: pointer;
  transition:
    color 0.15s var(--ease-out),
    background 0.15s var(--ease-out);
}

.collapse-toggle:hover {
  color: var(--text);
  background: var(--bg-sunken);
}

.collapse-chevron {
  width: 13px;
  height: 13px;
  transition: transform 0.24s cubic-bezier(0.16, 1, 0.3, 1);
}

.collapse-chevron.open {
  transform: rotate(180deg);
}

.ai-collapse {
  display: grid;
  grid-template-rows: 0fr;
  opacity: 0;
  transition:
    grid-template-rows 0.26s cubic-bezier(0.16, 1, 0.3, 1),
    opacity 0.22s var(--ease-out);
}

.ai-collapse.open {
  grid-template-rows: 1fr;
  opacity: 1;
}

.ai-collapse-inner {
  overflow: hidden;
}

.explain-box {
  background: var(--bg);
  border: 1px solid var(--border);
  border-radius: var(--r-sm);
  padding: var(--s-sm);
}

.hint {
  margin: 0;
  font-size: 12.5px;
  line-height: 1.5;
}

.collapsed-summary {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--s-sm);
  width: 100%;
  border: 0;
  background: transparent;
  padding: 2px 0;
  text-align: left;
  cursor: pointer;
  color: var(--text-muted);
  transition: color 0.16s var(--ease-out);
}

.collapsed-summary:hover {
  color: var(--text);
}

.collapsed-preview {
  min-width: 0;
  flex: 1 1 auto;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 12.5px;
}

.collapsed-action {
  flex: none;
  font-size: 12px;
  color: var(--text-soft);
}

.error-line {
  margin: 0;
  font-size: 13px;
  color: var(--sev-error);
}

.md-body {
  font-size: 13.5px;
  line-height: 1.65;
  color: var(--text);
}
</style>
