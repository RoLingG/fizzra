<script setup lang="ts">
// 服务端目录浏览弹窗：用于选取自定义工具目录，支持多盘符切换与工具目录高亮
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'

import { ApiError, systemApi } from '@/api/client'
import type { DirListing } from '@/api/types'

const props = withDefaults(
  defineProps<{
    open: boolean
    initialPath: string
    saving: boolean
    title?: string
    highlightToolDirs?: boolean
  }>(),
  {
    title: '',
    highlightToolDirs: true,
  },
)

const emit = defineEmits<{
  'update:open': [value: boolean]
  select: [dir: string]
}>()

const { t } = useI18n()

const visible = computed({
  get: () => props.open,
  set: (value: boolean) => emit('update:open', value),
})

const loading = ref(false)
const error = ref('')
const listing = ref<DirListing | null>(null)

function isToolDirName(name: string): boolean {
  const lower = name.toLowerCase()
  return lower === 'tools' || lower === '_tools' || lower === '.tools' || lower === 'bin'
}

function formatDirError(err: unknown): string {
  if (err instanceof ApiError) {
    const notFound = err.message.match(/directory not found:\s*(.+)$/i)
    if (notFound) {
      return t('system.toolDirsErrNotFound', { path: notFound[1].trim() })
    }
    const reason = err.message.replace(/^invalid input:\s*/i, '').trim()
    if (reason) {
      return t('system.toolDirsErrFallback', { reason })
    }
  }
  return t('errors.invalidInput')
}

async function browseDir(path?: string) {
  loading.value = true
  error.value = ''
  try {
    listing.value = await systemApi.listDirs(path)
  } catch (err) {
    error.value = formatDirError(err)
  } finally {
    loading.value = false
  }
}

watch(
  () => props.open,
  async (opened) => {
    if (!opened) return
    error.value = ''
    const initial = props.initialPath.trim() || undefined
    await browseDir(initial)
    if (error.value && initial) {
      await browseDir()
    }
  },
)

function confirmSelection() {
  const current = listing.value?.current
  if (current) emit('select', current)
}
</script>

<template>
  <el-dialog
    v-model="visible"
    width="620px"
    class="fz-dialog dir-browser-dialog"
    align-center
    append-to-body
    :show-close="false"
  >
    <template #header="{ titleId, titleClass }">
      <div class="fz-dialog-head">
        <span :id="titleId" :class="titleClass" class="fz-dialog-title">
          {{ title || t('system.dirBrowserTitle') }}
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
    <div v-if="listing" class="dir-browser">
      <div v-if="listing.roots.length > 1" class="dir-browser-roots">
        <el-button
          v-for="root in listing.roots"
          :key="root"
          size="small"
          :type="listing.current.toLowerCase().startsWith(root.toLowerCase()) ? 'primary' : 'default'"
          plain
          @click="browseDir(root)"
        >
          {{ root }}
        </el-button>
      </div>

      <div class="dir-browser-bar">
        <span class="dir-browser-label muted">{{ t('system.dirBrowserCurrent') }}</span>
        <code class="mono dir-browser-current">{{ listing.current }}</code>
        <el-button
          size="small"
          :disabled="!listing.parent || loading"
          @click="browseDir(listing.parent)"
        >
          {{ t('system.dirBrowserUp') }}
        </el-button>
      </div>

      <p v-if="error" class="tool-dirs-error" role="alert">{{ error }}</p>

      <div v-loading="loading" class="dir-browser-list">
        <button
          v-for="entry in listing.entries"
          :key="entry.path"
          type="button"
          class="dir-browser-item"
          @click="browseDir(entry.path)"
        >
          <span class="dir-browser-name mono">{{ entry.name }}</span>
          <el-tag
            v-if="highlightToolDirs && isToolDirName(entry.name)"
            size="small"
            type="success"
            effect="plain"
          >
            {{ t('system.dirBrowserToolTag') }}
          </el-tag>
        </button>
        <p v-if="!loading && !listing.entries.length" class="muted dir-browser-empty">
          {{ t('system.dirBrowserEmpty') }}
        </p>
      </div>
    </div>
    <div v-else v-loading="loading" class="dir-browser-placeholder">
      <p v-if="error" class="tool-dirs-error" role="alert">{{ error }}</p>
    </div>

    <template #footer>
      <el-button @click="visible = false">{{ t('system.dirBrowserCancel') }}</el-button>
      <el-button
        type="primary"
        :loading="saving"
        :disabled="!listing?.current"
        @click="confirmSelection"
      >
        {{ t('system.dirBrowserSelect') }}
      </el-button>
    </template>
  </el-dialog>
</template>

<style scoped>
.tool-dirs-error {
  margin: var(--s-xs) 0 0;
  padding: 6px 10px;
  border-radius: var(--r-sm);
  background: var(--danger-bg);
  color: var(--danger);
  font-size: 12px;
  line-height: 1.5;
  word-break: break-all;
}

.dir-browser {
  display: flex;
  flex-direction: column;
  gap: var(--s-sm);
}

.dir-browser-roots {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.dir-browser-bar {
  display: flex;
  align-items: center;
  gap: var(--s-xs);
  padding: 6px 10px;
  border-radius: var(--r-sm);
  background: var(--surface-soft);
  border: 1px solid var(--border);
}

.dir-browser-label {
  font-size: 12px;
  flex-shrink: 0;
}

.dir-browser-current {
  flex: 1;
  font-size: 12px;
  color: var(--text-body);
  word-break: break-all;
}

.dir-browser-list {
  max-height: 320px;
  min-height: 120px;
  overflow-y: auto;
  border: 1px solid var(--border);
  border-radius: var(--r-sm);
  background: var(--bg);
  display: flex;
  flex-direction: column;
}

.dir-browser-item {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--s-xs);
  width: 100%;
  padding: 8px 12px;
  border: 0;
  border-bottom: 1px solid var(--border-soft);
  background: transparent;
  color: var(--text-body);
  text-align: left;
  cursor: pointer;
  font-size: 12.5px;
}

.dir-browser-item:last-child {
  border-bottom: 0;
}

.dir-browser-item:hover {
  background: var(--surface-soft);
  color: var(--text);
}

.dir-browser-name {
  word-break: break-all;
}

.dir-browser-empty {
  margin: 0;
  padding: var(--s-md);
  font-size: 12px;
  text-align: center;
}

.dir-browser-placeholder {
  min-height: 120px;
}
</style>
