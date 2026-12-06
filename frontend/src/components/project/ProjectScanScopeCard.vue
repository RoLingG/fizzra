<script setup lang="ts">
// 项目设置卡片 2：扫描过滤（忽略测试文件开关与自定义忽略路径），长说明收纳至 ? Tooltip 保持界面清爽
import { computed, ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import { useI18n } from 'vue-i18n'

import DirBrowserDialog from '@/components/system/DirBrowserDialog.vue'

const props = defineProps<{
  localPath?: string
  ignoreTests: boolean
  ignorePaths: string[] | null
  savingIgnoreTests: boolean
  savingIgnorePaths: boolean
}>()

const emit = defineEmits<{
  'toggle-ignore-tests': [enabled: boolean]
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

// stripWrappingQuotes 去掉用户从终端或资源管理器复制路径时带入的首尾引号
function stripWrappingQuotes(raw: string): string {
  const s = raw.trim()
  if (s.length >= 2 && ((s.startsWith('"') && s.endsWith('"')) || (s.startsWith("'") && s.endsWith("'")))) {
    return s.slice(1, -1).trim()
  }
  return s
}

// normalizeInput 统一清洗手工输入或目录选择器返回的路径，并与后端 cleanIgnorePaths 保持同口径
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

// clearError 在用户重新编辑输入框时清掉上一次校验错误
function clearError() {
  inputError.value = ''
}

// addPath 校验并去重后追加一条忽略路径，触发父组件落库保存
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

// submitPath 提交输入框中的忽略路径
function submitPath() {
  if (!newPath.value.trim()) return
  addPath(newPath.value, false)
}

// openDirBrowser 打开项目子目录选择弹窗
function openDirBrowser() {
  inputError.value = ''
  dirBrowserOpen.value = true
}

// onSelectDir 接收目录选择弹窗返回的绝对路径并按忽略目录添加
function onSelectDir(dir: string) {
  addPath(dir, true)
}

// removePath 从已保存忽略列表中移除指定条目
function removePath(target: string) {
  if (props.savingIgnorePaths) return
  inputError.value = ''
  emit(
    'save-ignore-paths',
    persistedPaths.value.filter((item) => item !== target),
  )
}

// clearIgnorePaths 清空全部自定义忽略路径
function clearIgnorePaths() {
  if (props.savingIgnorePaths || persistedPaths.value.length === 0) return
  inputError.value = ''
  emit('save-ignore-paths', [])
}

// onToggleIgnoreTests 切换「忽略测试文件」开关并通知父组件保存
function onToggleIgnoreTests(value: string | number | boolean) {
  emit('toggle-ignore-tests', Boolean(value))
}
</script>

<template>
  <section class="card panel filter-card stagger-item" :style="{ '--i': 1 }">
    <div class="card-head">
      <h3 class="section-title">{{ t('project.scanFilterHeading') }}</h3>
      <p class="muted sub">{{ t('project.scanFilterSub') }}</p>
    </div>

    <div class="filter-body">
      <div class="toggle-box">
        <div class="toggle-copy">
          <div class="label-with-help">
            <span class="setting-label">{{ t('project.ignoreTestsLabel') }}</span>
            <el-tooltip
              placement="top"
              :content="t('project.ignoreTestsHint')"
              popper-class="settings-help-popper"
            >
              <button type="button" class="help-dot" :aria-label="t('project.ignoreTestsHint')">?</button>
            </el-tooltip>
          </div>
          <p class="muted short-hint">{{ t('project.ignoreTestsShort') }}</p>
        </div>
        <el-switch
          class="row-control"
          :model-value="ignoreTests"
          :loading="savingIgnoreTests"
          @change="onToggleIgnoreTests"
        />
      </div>

      <div class="ignore-section">
        <div class="ignore-head">
          <div class="label-with-help">
            <span class="setting-label">{{ t('project.ignorePathsLabel') }}</span>
            <el-tooltip
              placement="top"
              :content="`${t('project.ignorePathsHint')} ${t('project.ignorePathsExamples')}`"
              popper-class="settings-help-popper"
            >
              <button type="button" class="help-dot" :aria-label="t('project.ignorePathsHint')">?</button>
            </el-tooltip>
          </div>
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
        <p class="muted short-hint">{{ t('project.ignorePathsShort') }}</p>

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

.filter-card {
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

.filter-body {
  display: flex;
  flex-direction: column;
  gap: var(--s-md);
  flex: 1 1 auto;
}

.toggle-box {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--s-md);
  padding: 10px 12px;
  border-radius: var(--r-sm);
  border: 1px solid var(--border);
  background: var(--bg-sunken);
}

.toggle-copy {
  min-width: 0;
}

.label-with-help {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}

.setting-label {
  font-size: 13px;
  font-weight: 500;
  color: var(--text);
}

.short-hint {
  margin: 3px 0 0;
  font-size: 12px;
  line-height: 1.45;
}

.help-dot {
  display: inline-grid;
  place-items: center;
  width: 16px;
  height: 16px;
  padding: 0;
  border-radius: 50%;
  border: 1px solid var(--line-strong);
  background: transparent;
  color: var(--text-muted);
  font-size: 11px;
  font-weight: 600;
  line-height: 1;
  cursor: help;
  flex: none;
  transition:
    border-color 0.15s var(--ease-out),
    color 0.15s var(--ease-out);
}

.help-dot:hover {
  border-color: var(--text);
  color: var(--text);
}

.row-control {
  flex: 0 0 auto;
}

.ignore-section {
  display: flex;
  flex-direction: column;
}

.ignore-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--s-xs);
}

.ignore-paths-form {
  margin-top: var(--s-xs);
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

.ignore-paths-list {
  margin-top: var(--s-sm);
  display: flex;
  flex-direction: column;
  gap: 6px;
  max-height: 180px;
  overflow-y: auto;
}

.ignore-path-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--s-xs);
  padding: 5px 10px;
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
  margin: var(--s-xs) 0 0;
  font-size: 12px;
  line-height: 1.5;
}

@media (max-width: 540px) {
  .toggle-box,
  .ignore-paths-form {
    flex-wrap: wrap;
  }
}
</style>
