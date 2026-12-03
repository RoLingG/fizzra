<script setup lang="ts">
// 项目设置卡片 1：扫描范围（忽略测试文件、自定义忽略路径）与项目框架类型切换
import { computed, ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import { useI18n } from 'vue-i18n'

import type { ProjectKind } from '@/api/types'
import DirBrowserDialog from '@/components/system/DirBrowserDialog.vue'
import { renderInlineCode } from '@/utils/inlineCode'

const props = defineProps<{
  language: string
  kind: ProjectKind
  localPath?: string
  ignoreTests: boolean
  ignorePaths: string[] | null
  savingIgnoreTests: boolean
  savingKind: boolean
  savingIgnorePaths: boolean
}>()

const emit = defineEmits<{
  'toggle-ignore-tests': [enabled: boolean]
  'change-kind': [kind: ProjectKind]
  'save-ignore-paths': [paths: string[]]
}>()

const { t } = useI18n()

const newPath = ref('')
const inputError = ref('')
const dirBrowserOpen = ref(false)

const persistedPaths = computed(() => props.ignorePaths ?? [])
const hasLocalPath = computed(() => Boolean(props.localPath?.trim()))

watch(
  () => props.ignorePaths,
  () => {
    newPath.value = ''
    inputError.value = ''
    dirBrowserOpen.value = false
  },
  { deep: true },
)

function stripWrappingQuotes(raw: string): string {
  const s = raw.trim()
  if (s.length >= 2 && ((s.startsWith('"') && s.endsWith('"')) || (s.startsWith("'") && s.endsWith("'")))) {
    return s.slice(1, -1).trim()
  }
  return s
}

// 统一清洗用户输入或目录选择器返回的路径，并与后端 cleanIgnorePaths 保持同口径
function normalizeInput(
  raw: string,
  fromBrowser: boolean,
): { ok: true; value: string } | { ok: false; error: string } {
  let cleaned = stripWrappingQuotes(raw).replace(/\\/g, '/')
  if (!cleaned || cleaned.startsWith('#')) {
    return { ok: false, error: t('project.ignorePathsErrInvalid') }
  }

  const base = (props.localPath ?? '').trim().replace(/\\/g, '/').replace(/\/+$/, '')
  if (base) {
    const isWin = /^[A-Za-z]:\//.test(base)
    const cleanedNoTrail = cleaned.replace(/\/+$/, '')
    const cmpBase = isWin ? base.toLowerCase() : base
    const cmpCleaned = isWin ? cleaned.toLowerCase() : cleaned
    const cmpNoTrail = isWin ? cleanedNoTrail.toLowerCase() : cleanedNoTrail

    if (cmpNoTrail === cmpBase) {
      return { ok: false, error: t('project.ignorePathsErrRoot') }
    }
    if (cmpCleaned.startsWith(`${cmpBase}/`)) {
      let rel = cleaned.slice(base.length + 1).replace(/^\/+/, '')
      if (!rel) {
        return { ok: false, error: t('project.ignorePathsErrRoot') }
      }
      if (fromBrowser && !rel.endsWith('/')) {
        rel = `${rel}/`
      }
      return { ok: true, value: rel }
    }
    if (fromBrowser || (isWin && /^[A-Za-z]:\//.test(cleaned))) {
      return { ok: false, error: t('project.ignorePathsErrOutside') }
    }
  }

  // 去掉手工输入时常见的前缀 ./
  if (cleaned.startsWith('./')) {
    cleaned = cleaned.slice(2)
  }
  if (!cleaned || cleaned === '.') {
    return { ok: false, error: t('project.ignorePathsErrInvalid') }
  }
  return { ok: true, value: cleaned }
}

function clearError() {
  inputError.value = ''
}

function addPath(raw: string, fromBrowser: boolean) {
  if (props.savingIgnorePaths) return
  const result = normalizeInput(raw, fromBrowser)
  if (!result.ok) {
    if (fromBrowser) {
      ElMessage.warning(result.error)
    } else {
      inputError.value = result.error
    }
    return
  }
  if (persistedPaths.value.includes(result.value)) {
    const msg = t('project.ignorePathsErrDuplicate')
    if (fromBrowser) {
      ElMessage.warning(msg)
    } else {
      inputError.value = msg
    }
    return
  }
  inputError.value = ''
  emit('save-ignore-paths', [...persistedPaths.value, result.value])
}

function submitPath() {
  if (!newPath.value.trim()) return
  addPath(newPath.value, false)
}

function openDirBrowser() {
  inputError.value = ''
  dirBrowserOpen.value = true
}

function onSelectDir(dir: string) {
  addPath(dir, true)
}

function removePath(target: string) {
  if (props.savingIgnorePaths) return
  inputError.value = ''
  emit(
    'save-ignore-paths',
    persistedPaths.value.filter((item) => item !== target),
  )
}

function clearIgnorePaths() {
  if (props.savingIgnorePaths || persistedPaths.value.length === 0) return
  inputError.value = ''
  emit('save-ignore-paths', [])
}

function onToggleIgnoreTests(value: string | number | boolean) {
  emit('toggle-ignore-tests', Boolean(value))
}

function onChangeKind(value: string | number | boolean | undefined) {
  const next: ProjectKind = value === 'wails' ? 'wails' : ''
  if (next === props.kind) return
  emit('change-kind', next)
}
</script>

<template>
  <section class="card panel scope-card stagger-item" :style="{ '--i': 0 }">
    <div class="card-head">
      <h3 class="section-title">{{ t('project.scanScopeHeading') }}</h3>
      <p class="muted sub">{{ t('project.scanScopeSub') }}</p>
    </div>

    <div class="scope-body">
      <div class="setting-row">
        <div class="setting-copy">
          <div class="setting-label">{{ t('project.ignoreTestsLabel') }}</div>
          <p class="muted setting-hint">{{ t('project.ignoreTestsHint') }}</p>
        </div>
        <el-switch
          class="row-control"
          :model-value="ignoreTests"
          :loading="savingIgnoreTests"
          @change="onToggleIgnoreTests"
        />
      </div>

      <div v-if="language === 'go'" class="setting-row divider">
        <div class="setting-copy">
          <div class="setting-label">{{ t('project.frameworkLabel') }}</div>
          <p class="muted setting-hint">{{ t('project.frameworkHint') }}</p>
        </div>
        <el-radio-group
          :model-value="kind"
          size="small"
          :disabled="savingKind"
          class="row-control"
          @change="onChangeKind"
        >
          <el-radio-button value="">{{ t('project.frameworkPlainGo') }}</el-radio-button>
          <el-radio-button value="wails">{{ t('project.frameworkWails') }}</el-radio-button>
        </el-radio-group>
      </div>

      <div class="setting-block divider">
        <div class="ignore-head">
          <div class="setting-label">{{ t('project.ignorePathsLabel') }}</div>
          <el-button
            v-if="persistedPaths.length > 0"
            text
            size="small"
            :disabled="savingIgnorePaths"
            @click="clearIgnorePaths"
          >
            {{ t('project.ignorePathsClear') }}
          </el-button>
        </div>
        <p class="muted setting-hint">{{ t('project.ignorePathsHint') }}</p>

        <div class="ignore-paths-form">
          <el-input
            v-model="newPath"
            size="small"
            clearable
            :placeholder="t('project.ignorePathsPlaceholder')"
            @input="clearError"
            @keyup.enter="submitPath"
          />
          <el-button
            v-if="hasLocalPath"
            size="small"
            :disabled="savingIgnorePaths"
            @click="openDirBrowser"
          >
            {{ t('project.ignorePathsBrowse') }}
          </el-button>
          <el-button
            type="primary"
            size="small"
            :loading="savingIgnorePaths"
            :disabled="!newPath.trim()"
            @click="submitPath"
          >
            {{ t('project.ignorePathsAdd') }}
          </el-button>
        </div>

        <p v-if="inputError" class="ignore-error" role="alert">{{ inputError }}</p>

        <!-- ignorePathsExamples 已由 renderInlineCode 转义 -->
        <p
          class="muted ignore-examples inline-code-text"
          v-html="renderInlineCode(t('project.ignorePathsExamples'))"
        />

        <div v-if="persistedPaths.length" class="ignore-paths-list">
          <div v-for="item in persistedPaths" :key="item" class="ignore-path-row">
            <code class="mono">{{ item }}</code>
            <el-button
              text
              size="small"
              :disabled="savingIgnorePaths"
              @click="removePath(item)"
            >
              {{ t('project.ignorePathsRemove') }}
            </el-button>
          </div>
        </div>
        <p v-else class="muted ignore-paths-empty">{{ t('project.ignorePathsEmpty') }}</p>
      </div>
    </div>

    <DirBrowserDialog
      v-if="hasLocalPath"
      v-model:open="dirBrowserOpen"
      :initial-path="localPath ?? ''"
      :saving="savingIgnorePaths"
      :title="t('project.ignorePathsBrowseTitle')"
      :highlight-tool-dirs="false"
      @select="onSelectDir"
    />
  </section>
</template>

<style scoped>
.panel {
  padding: var(--s-lg);
}

.scope-card {
  display: flex;
  flex-direction: column;
  min-width: 0;
}

.card-head {
  margin-bottom: var(--s-md);
}

.sub {
  font-size: 12px;
  line-height: 1.5;
  margin: 4px 0 0;
}

.scope-body {
  display: flex;
  flex-direction: column;
  flex: 1 1 auto;
}

.setting-row {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: var(--s-md);
}

.setting-row.divider,
.setting-block.divider {
  margin-top: var(--s-md);
  padding-top: var(--s-md);
  border-top: 1px solid var(--border);
}

.setting-row.divider {
  align-items: center;
}

.setting-block {
  display: flex;
  flex-direction: column;
  flex: 1 1 auto;
}

.setting-copy {
  min-width: 0;
}

.ignore-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--s-xs);
  margin-bottom: 4px;
}

.ignore-head .setting-label {
  margin-bottom: 0;
}

.setting-label {
  font-size: 14px;
  font-weight: 500;
  color: var(--text);
  margin-bottom: 4px;
}

.setting-hint {
  margin: 0;
  font-size: 12px;
  line-height: 1.5;
}

.row-control {
  flex: 0 0 auto;
}

.ignore-paths-form {
  margin-top: var(--s-sm);
  display: flex;
  align-items: center;
  gap: var(--s-xs);
}

.ignore-paths-form :deep(.el-input) {
  flex: 1 1 auto;
  min-width: 0;
}

.ignore-error {
  margin: var(--s-xs) 0 0;
  padding: 6px 10px;
  border-radius: var(--r-sm);
  background: var(--danger-bg);
  color: var(--danger);
  font-size: 12px;
  line-height: 1.5;
  word-break: break-all;
}

.ignore-examples {
  margin: var(--s-xs) 0 0;
  font-size: 12px;
  line-height: 1.6;
}

.inline-code-text :deep(code) {
  font-family: var(--font-mono);
  font-size: 11.5px;
  padding: 1px 5px;
  border-radius: var(--r-xs);
  background: var(--surface-card);
  color: var(--text-body);
}

.ignore-paths-list {
  margin-top: var(--s-sm);
  display: flex;
  flex-direction: column;
  gap: 6px;
  max-height: 220px;
  overflow-y: auto;
}

.ignore-path-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--s-xs);
  padding: 6px 10px;
  border-radius: var(--r-sm);
  background: var(--surface-soft);
  border: 1px solid var(--border);
}

.ignore-path-row code {
  font-size: 12px;
  color: var(--text-body);
  word-break: break-all;
}

.ignore-paths-empty {
  margin: var(--s-sm) 0 0;
  font-size: 12px;
  line-height: 1.5;
}

@media (max-width: 540px) {
  .setting-row {
    flex-wrap: wrap;
    gap: var(--s-sm);
  }

  .ignore-paths-form {
    flex-wrap: wrap;
  }
}
</style>
