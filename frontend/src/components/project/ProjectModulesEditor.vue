<script setup lang="ts">
// 可复用的项目模块列表编辑器：支持输入/浏览相对子目录、选择语言与 Wails 框架，供新建弹窗与设置页共用
import { computed, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { useI18n } from 'vue-i18n'

import type { ProjectKind, ProjectLanguage, ProjectModule } from '@/api/types'
import { projectFramework } from '@/api/format'
import DirBrowserDialog from '@/components/system/DirBrowserDialog.vue'

const props = defineProps<{
  modelValue: ProjectModule[]
  primaryLanguage: string
  primaryKind?: ProjectKind
  localPath?: string
  disabled?: boolean
}>()

const emit = defineEmits<{
  'update:modelValue': [modules: ProjectModule[]]
}>()

const { t } = useI18n()

const languageOptions: ProjectLanguage[] = [
  'go',
  'rust',
  'python',
  'javascript',
  'java',
  'csharp',
  'cpp',
  'php',
]

const newPath = ref('')
const newLanguage = ref<ProjectLanguage>('javascript')
const inputError = ref('')
const dirBrowserOpen = ref(false)

const hasLocalPath = computed(() => Boolean(props.localPath?.trim()))

// stripWrappingQuotes 去掉复制路径时常见的首尾成对引号
function stripWrappingQuotes(raw: string): string {
  const s = raw.trim()
  if (
    s.length >= 2 &&
    ((s.startsWith('"') && s.endsWith('"')) || (s.startsWith("'") && s.endsWith("'")))
  ) {
    return s.slice(1, -1).trim()
  }
  return s
}

// normalizeModulePathInput 归一化相对模块路径并校验越界，口径与后端 model.normalizeModulePath 一致
function normalizeModulePathInput(
  raw: string,
  fromBrowser: boolean,
): { ok: true; value: string } | { ok: false; error: string } {
  let cleaned = stripWrappingQuotes(raw).replace(/\\/g, '/')
  if (!cleaned) {
    return { ok: false, error: t('project.modulesErrInvalidPath') }
  }

  const base = (props.localPath ?? '').trim().replace(/\\/g, '/').replace(/\/+$/, '')
  if (base) {
    const isWin = /^[A-Za-z]:\//.test(base)
    const cleanedNoTrail = cleaned.replace(/\/+$/, '')
    const cmpBase = isWin ? base.toLowerCase() : base
    const cmpCleaned = isWin ? cleaned.toLowerCase() : cleaned
    const cmpNoTrail = isWin ? cleanedNoTrail.toLowerCase() : cleanedNoTrail

    if (cmpNoTrail === cmpBase) {
      return { ok: true, value: '.' }
    }
    if (cmpCleaned.startsWith(`${cmpBase}/`)) {
      const rel = cleaned.slice(base.length + 1).replace(/^\/+/, '').replace(/\/+$/, '')
      return { ok: true, value: rel || '.' }
    }
    if (fromBrowser || (isWin && /^[A-Za-z]:\//.test(cleaned))) {
      return { ok: false, error: t('project.modulesErrOutside') }
    }
  }

  // 去掉手工输入时常见的前缀 ./ 与末尾 /
  while (cleaned.startsWith('./')) {
    cleaned = cleaned.slice(2)
  }
  cleaned = cleaned.replace(/\/+$/, '')
  if (!cleaned || cleaned === '.') {
    return { ok: true, value: '.' }
  }
  if (cleaned.startsWith('/') || /^[A-Za-z]:/.test(cleaned)) {
    return { ok: false, error: t('project.modulesErrOutside') }
  }
  const parts = cleaned.split('/')
  if (parts.some((seg) => seg === '' || seg === '.' || seg === '..')) {
    return { ok: false, error: t('project.modulesErrInvalidPath') }
  }
  return { ok: true, value: cleaned }
}

// clearError 在重新输入模块路径时清除校验错误提示
function clearError() {
  inputError.value = ''
}

// addModuleWithPath 校验并追加新模块条目，单模块首次加子目录时自动补全根目录模块
function addModuleWithPath(rawPath: string, fromBrowser: boolean) {
  if (props.disabled) return
  const result = normalizeModulePathInput(rawPath, fromBrowser)
  if (!result.ok) {
    if (fromBrowser) {
      ElMessage.warning(result.error)
    } else {
      inputError.value = result.error
    }
    return
  }

  const current = props.modelValue.map((m) => ({
    path: m.path || '.',
    language: m.language || 'go',
    kind: projectFramework(m.kind),
  }))

  // 单模块状态下首次添加非根目录子模块时，自动保留当前根目录模块，避免漏扫原有代码
  if (current.length === 0 && result.value !== '.') {
    current.push({
      path: '.',
      language: props.primaryLanguage || 'go',
      kind: props.primaryLanguage === 'go' ? projectFramework(props.primaryKind) : '',
    })
  }

  if (current.some((m) => m.path === result.value)) {
    const msg = t('project.modulesErrDuplicate')
    if (fromBrowser) {
      ElMessage.warning(msg)
    } else {
      inputError.value = msg
    }
    return
  }

  current.push({
    path: result.value,
    language: newLanguage.value,
    kind: '',
  })

  inputError.value = ''
  newPath.value = ''
  emit('update:modelValue', current)
}

// submitAdd 提交输入框中的子模块路径
function submitAdd() {
  if (!newPath.value.trim()) return
  addModuleWithPath(newPath.value, false)
}

// openDirBrowser 打开本地子目录选择弹窗
function openDirBrowser() {
  inputError.value = ''
  dirBrowserOpen.value = true
}

// onSelectDir 接收目录选择弹窗返回的目录路径并添加为模块
function onSelectDir(dir: string) {
  addModuleWithPath(dir, true)
}

// updateModuleLanguage 修改指定模块的语言，切离 Go 时自动清空框架标记
function updateModuleLanguage(index: number, language: ProjectLanguage) {
  const next = props.modelValue.map((m, idx) => {
    if (idx !== index) return { ...m }
    return {
      ...m,
      language,
      kind: language === 'go' ? projectFramework(m.kind) : '',
    }
  })
  emit('update:modelValue', next)
}

// toggleModuleWails 切换指定 Go 模块的 Wails 框架标记
function toggleModuleWails(index: number, enabled: string | number | boolean) {
  const next = props.modelValue.map((m, idx) => {
    if (idx !== index) return { ...m }
    return {
      ...m,
      kind: (enabled ? 'wails' : '') as ProjectKind,
    }
  })
  emit('update:modelValue', next)
}

// removeModule 移除指定索引位置的模块条目
function removeModule(index: number) {
  if (props.disabled) return
  inputError.value = ''
  const next = props.modelValue.filter((_, idx) => idx !== index)
  emit('update:modelValue', next)
}
</script>

<template>
  <div class="modules-editor">
    <div v-if="modelValue.length > 0" class="module-list">
      <div v-for="(item, index) in modelValue" :key="item.path" class="module-row">
        <code class="mono module-path" :title="item.path === '.' ? t('project.modulesRootLabel') : item.path">
          {{ item.path === '.' ? '.' : item.path }}
        </code>

        <el-select
          :model-value="item.language"
          size="small"
          class="module-lang-select"
          :disabled="disabled"
          @change="updateModuleLanguage(index, $event as ProjectLanguage)"
        >
          <el-option
            v-for="lang in languageOptions"
            :key="lang"
            :value="lang"
            :label="t(`projectsView.language_${lang}`)"
          />
        </el-select>

        <el-checkbox
          v-if="item.language === 'go'"
          :model-value="projectFramework(item.kind) === 'wails'"
          size="small"
          class="module-wails"
          :disabled="disabled"
          @change="toggleModuleWails(index, $event)"
        >
          Wails
        </el-checkbox>

        <el-button
          text
          size="small"
          class="module-remove"
          :disabled="disabled"
          @click="removeModule(index)"
        >
          {{ t('project.modulesRemove') }}
        </el-button>
      </div>
    </div>

    <div class="module-add-form">
      <el-input
        v-model="newPath"
        size="small"
        clearable
        class="path-input"
        :disabled="disabled"
        :placeholder="t('project.modulesPathPlaceholder')"
        @input="clearError"
        @keyup.enter="submitAdd"
      />
      <el-select
        v-model="newLanguage"
        size="small"
        class="add-lang-select"
        :disabled="disabled"
      >
        <el-option
          v-for="lang in languageOptions"
          :key="lang"
          :value="lang"
          :label="t(`projectsView.language_${lang}`)"
        />
      </el-select>
      <el-button
        v-if="hasLocalPath"
        size="small"
        :disabled="disabled"
        @click="openDirBrowser"
      >
        {{ t('project.ignorePathsBrowse') }}
      </el-button>
      <el-button
        type="primary"
        size="small"
        :disabled="disabled || !newPath.trim()"
        @click="submitAdd"
      >
        {{ t('project.modulesAdd') }}
      </el-button>
    </div>

    <p v-if="inputError" class="module-error" role="alert">{{ inputError }}</p>

    <DirBrowserDialog
      v-if="hasLocalPath"
      v-model:open="dirBrowserOpen"
      :initial-path="localPath ?? ''"
      :saving="Boolean(disabled)"
      :title="t('project.modulesBrowseTitle')"
      :highlight-tool-dirs="false"
      @select="onSelectDir"
    />
  </div>
</template>

<style scoped>
.modules-editor {
  display: flex;
  flex-direction: column;
  gap: var(--s-xs);
}

.module-list {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.module-row {
  display: flex;
  align-items: center;
  gap: var(--s-xs);
  padding: 6px 10px;
  border-radius: var(--r-sm);
  background: var(--surface-soft);
  border: 1px solid var(--border);
}

.module-path {
  flex: 1 1 auto;
  min-width: 0;
  font-size: 12px;
  color: var(--text-body);
  word-break: break-all;
}

.module-lang-select {
  width: 146px;
  flex: 0 0 auto;
}

.module-wails {
  flex: 0 0 auto;
  margin-right: 0;
}

.module-remove {
  flex: 0 0 auto;
}

.module-add-form {
  display: flex;
  align-items: center;
  gap: var(--s-xs);
  flex-wrap: wrap;
}

.path-input {
  flex: 1 1 150px;
  min-width: 0;
}

.add-lang-select {
  width: 136px;
  flex: 0 0 auto;
}

.module-error {
  margin: 0;
  padding: 6px 10px;
  border-radius: var(--r-sm);
  background: var(--danger-bg);
  color: var(--danger);
  font-size: 12px;
  line-height: 1.5;
  word-break: break-all;
}
</style>
