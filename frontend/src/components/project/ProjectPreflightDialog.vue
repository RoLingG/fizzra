<script setup lang="ts">
// 扫描前缺失工具预检弹窗：展示缺失分析器与安装命令，支持复制或仍然扫描
import { computed } from 'vue'
import { ElMessage } from 'element-plus'
import { useI18n } from 'vue-i18n'

import { reportError } from '@/api/client'
import type { BlockedAnalyzer } from '@/api/types'
import { resolveToolInstallGuide, type ResolvedToolGuide } from '@/data/toolGuides'
import { localizeAnalyzerSummary } from '@/locales/analyzerText'
import { renderInlineCode } from '@/utils/inlineCode'

const props = defineProps<{
  open: boolean
  items: BlockedAnalyzer[]
}>()

const emit = defineEmits<{
  'update:open': [value: boolean]
  'scan-anyway': []
  'open-channels': []
}>()

const { t, te } = useI18n()

const visible = computed({
  get: () => props.open,
  set: (value: boolean) => emit('update:open', value),
})

// 使用目录中的短标签。目录缺少条目时返回 undefined，模板据此整句省略
function blockedSummary(name: string): string | undefined {
  return localizeAnalyzerSummary(name)
}

/** 复制安装命令到剪贴板 */
async function copyCommand(text: string) {
  try {
    await navigator.clipboard.writeText(text)
    ElMessage.success(t('common.copied'))
  } catch {
    reportError(null, t('errors.copyFailed'))
  }
}

// 按缺失工具名或分析器名解析成对的安装命令、对应说明与公共备注
function preflightGuide(item: BlockedAnalyzer): ResolvedToolGuide {
  return resolveToolInstallGuide(
    [...(item.missingTools ?? []), item.name],
    item.installHint,
    t,
    te,
  )
}
</script>

<template>
  <!-- 自建弹窗而非 ElMessageBox：后者仅支持两个按钮，无法容纳警示、卡片和命令块 -->
  <el-dialog
    v-model="visible"
    width="600px"
    class="fz-dialog"
    align-center
    append-to-body
    :show-close="false"
    :close-on-click-modal="false"
  >
    <template #header="{ titleId, titleClass }">
      <div class="fz-dialog-head">
        <span :id="titleId" :class="titleClass" class="fz-dialog-title">
          {{ t('project.preflightTitle') }}
        </span>
        <button
          type="button"
          class="fz-dialog-close"
          :aria-label="t('common.close')"
          @click="visible = false"
        >
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round">
            <path d="M18 6 6 18M6 6l12 12" />
          </svg>
        </button>
      </div>
    </template>
    <div class="preflight">
      <aside class="notice notice-warn">
        <span class="notice-mark" aria-hidden="true">
          <svg viewBox="0 0 16 16" width="16" height="16">
            <path d="M8 1.8 15 14H1z" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linejoin="round" />
            <path d="M8 6.2v3.4" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" />
            <circle cx="8" cy="11.7" r="0.95" fill="currentColor" />
          </svg>
        </span>
        <div class="notice-body">
          <p class="notice-title">
            {{ t('project.preflightLead', { count: items.length }) }}
          </p>
        </div>
      </aside>

      <div class="pf-item" v-for="item in items" :key="item.name">
        <div class="pf-top">
          <!-- 分析器短标签取自本地目录，跟随界面语言。缺条目时整句省略 -->
          <span class="pf-name">{{ item.name }}</span>
          <span v-if="blockedSummary(item.name)" class="pf-what">{{ blockedSummary(item.name) }}</span>
          <!-- 可执行文件名不翻译，它就是用户要安装的目标 -->
          <span v-if="item.missingTools?.length" class="pf-tool mono">
            {{ item.missingTools.join(', ') }}
          </span>
        </div>
        <p v-if="preflightGuide(item).methods.length > 1" class="pf-mode-hint">
          {{
            preflightGuide(item).mode === 'additive'
              ? t('system.installAdditive')
              : t('system.installPickOne', { count: preflightGuide(item).methods.length })
          }}
        </p>
        <div v-if="preflightGuide(item).methods.length" class="pf-methods">
          <template v-for="(method, idx) in preflightGuide(item).methods" :key="idx">
            <div v-if="idx > 0" class="pf-divider" role="separator">
              <span>{{ preflightGuide(item).mode === 'additive' ? t('system.installOptionalAddOn') : t('system.installOr') }}</span>
            </div>
            <div class="pf-method">
              <div class="pf-cmd">
                <code class="mono">{{ method.command }}</code>
                <el-button size="small" text :icon="'CopyDocument'" @click="copyCommand(method.command)">
                  {{ t('common.copy') }}
                </el-button>
              </div>
              <!-- hint 已由 renderInlineCode 转义，只能经 v-html 渲染 -->
              <p v-if="method.hint" class="pf-steps" v-html="renderInlineCode(method.hint)" />
            </div>
          </template>
        </div>
        <!-- note 已由 renderInlineCode 转义，只能经 v-html 渲染 -->
        <p v-if="preflightGuide(item).note" class="pf-note" v-html="renderInlineCode(preflightGuide(item).note)" />
      </div>

      <div class="pf-channels-tip">
        <!-- 文案已由 renderInlineCode 转义 -->
        <span class="pf-channels-text" v-html="renderInlineCode(t('project.preflightChannelsNote'))" />
        <el-button link type="primary" size="small" @click="emit('open-channels')">
          {{ t('project.preflightChannelsLink') }}
        </el-button>
      </div>
    </div>

    <template #footer>
      <el-button @click="visible = false">{{ t('project.preflightCancel') }}</el-button>
      <el-button @click="emit('scan-anyway')">{{ t('project.preflightScanAnyway') }}</el-button>
    </template>
  </el-dialog>
</template>

<style scoped>
.preflight {
  display: flex;
  flex-direction: column;
  gap: var(--s-sm);
}

.pf-item {
  border: 1px solid var(--border);
  border-radius: var(--r-md);
  padding: var(--s-sm) var(--s-md);
}

.pf-top {
  display: flex;
  align-items: baseline;
  gap: var(--s-xs);
  flex-wrap: wrap;
}

.pf-name {
  font: var(--t-title-sm);
  color: var(--text);
}

.pf-what {
  font: var(--t-body-sm);
  font-size: 13px;
  color: var(--text-muted);
}

.pf-tool {
  margin-left: auto;
  font-size: 11px;
  color: var(--text-soft);
  background: var(--surface-soft);
  padding: 1px 6px;
  border-radius: var(--r-xs);
}

.pf-mode-hint {
  margin: 6px 0 0;
  font-size: 11.5px;
  color: var(--text-soft);
}

.pf-methods {
  margin-top: var(--s-xs);
  display: flex;
  flex-direction: column;
  gap: var(--s-xs);
}

.pf-divider {
  display: flex;
  align-items: center;
  gap: var(--s-xs);
  margin: 2px 0;
  font-size: 11px;
  color: var(--text-soft);
}

.pf-divider::before,
.pf-divider::after {
  content: '';
  flex: 1;
  height: 1px;
  background: var(--border);
}

.pf-method {
  display: flex;
  flex-direction: column;
}

.pf-cmd {
  display: flex;
  align-items: stretch;
  gap: var(--s-xs);
}

.pf-cmd code {
  flex: 1;
  min-width: 0;
  font-size: 12px;
  line-height: 1.5;
  padding: 7px 10px;
  border-radius: var(--r-sm);
  background: var(--surface-soft);
  border: 1px solid var(--border);
  color: var(--text-body);
  /* 不换行，放不下时横向滚动：折行会让一条命令看起来像两条 */
  overflow-x: auto;
  white-space: pre;

  scrollbar-width: thin;
  scrollbar-color: #8f8878 transparent;
}
.pf-cmd code::-webkit-scrollbar { height: 6px; }
.pf-cmd code::-webkit-scrollbar-track { background: transparent; }
.pf-cmd code::-webkit-scrollbar-button { display: none; width: 0; height: 0; }
.pf-cmd code::-webkit-scrollbar-thumb { background: #8f8878; border-radius: 999px; }

.pf-steps {
  margin: 5px 0 0;
  font: var(--t-body-sm);
  font-size: 12px;
  line-height: 1.65;
  color: var(--text-muted);
  white-space: pre-line;
}

.pf-note {
  margin: var(--s-sm) 0 0;
  padding-top: var(--s-xs);
  border-top: 1px dashed var(--border);
  font: var(--t-body-sm);
  font-size: 11.5px;
  line-height: 1.6;
  color: var(--text-muted);
  white-space: pre-line;
}

.pf-steps :deep(code),
.pf-note :deep(code) {
  font-family: var(--font-mono);
  font-size: 11.5px;
  padding: 1px 5px;
  border-radius: var(--r-xs);
  background: var(--surface-soft);
  color: var(--text-body);
}

.pf-channels-tip {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: var(--s-xs);
  padding: var(--s-xs) var(--s-sm);
  border-radius: var(--r-sm);
  background: var(--surface-soft);
  border: 1px solid var(--border);
  font-size: 12px;
  line-height: 1.55;
  color: var(--text-muted);
}

.pf-channels-text :deep(code) {
  font-family: var(--font-mono);
  font-size: 11.5px;
  padding: 1px 4px;
  border-radius: var(--r-xs);
  background: var(--surface-card);
  color: var(--text-body);
}
</style>
