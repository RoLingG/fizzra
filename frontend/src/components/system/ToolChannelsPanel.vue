<script setup lang="ts">
// 多渠道工具探测说明与自定义工具目录管理面板（保留 #tool-channels 锚点供预检弹窗跳转）
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'

import { renderInlineCode } from '@/utils/inlineCode'
import HelpTip from '@/components/HelpTip.vue'

defineProps<{
  toolDirs: string[]
  workDir?: string
  saving: boolean
  reprobing: boolean
  error: string
}>()

const emit = defineEmits<{
  add: [dir: string]
  remove: [dir: string]
  reprobe: []
  browse: [initialDir: string]
  'clear-error': []
}>()

const { t } = useI18n()

const newToolDir = ref('')

const toolChannelRows = computed(() => [
  {
    channel: t('system.channelPathTitle'),
    tagType: 'success' as const,
    scope: t('system.channelScopeGlobal'),
    locations: t('system.channelPathLocations'),
  },
  {
    channel: t('system.channelToolsDirTitle'),
    tagType: 'success' as const,
    scope: t('system.channelScopeGlobal'),
    locations: t('system.channelToolsDirLocations'),
  },
  {
    channel: t('system.channelEnvHomeTitle'),
    tagType: 'success' as const,
    scope: t('system.channelScopeGlobal'),
    locations: t('system.channelEnvHomeLocations'),
  },
  {
    channel: t('system.channelProjectTitle'),
    tagType: 'warning' as const,
    scope: t('system.channelScopeProject'),
    locations: t('system.channelProjectLocations'),
  },
])

function submit() {
  const dir = newToolDir.value.trim()
  if (!dir) return
  emit('add', dir)
}

function clearInput() {
  newToolDir.value = ''
}

defineExpose({ clearInput })
</script>

<template>
  <section id="tool-channels" class="card panel no-card-wave" v-reveal>
    <div class="panel-head-bar">
      <div class="panel-head-copy">
        <div class="panel-head-title">
          <h2 class="section-title">{{ t('system.channelsHeading') }}</h2>
          <HelpTip :content="t('system.channelsHelp')" />
        </div>
        <p class="panel-head-sub">{{ t('system.channelsShort') }}</p>
      </div>
      <el-button size="small" :icon="'Refresh'" :loading="reprobing" @click="emit('reprobe')">
        {{ t('system.toolDirsReprobe') }}
      </el-button>
    </div>

    <el-table :data="toolChannelRows" size="small" class="cache-table">
      <el-table-column :label="t('system.channelsColChannel')" width="190">
        <template #default="{ row }">
          <span class="cache-tool">{{ row.channel }}</span>
        </template>
      </el-table-column>
      <el-table-column :label="t('system.channelsColScope')" width="110">
        <template #default="{ row }">
          <el-tag :type="row.tagType" size="small" effect="plain">{{ row.scope }}</el-tag>
        </template>
      </el-table-column>
      <el-table-column :label="t('system.channelsColLocations')" min-width="320">
        <template #default="{ row }">
          <!-- locations 已由 renderInlineCode 转义 -->
          <span class="cache-effect channel-locations" v-html="renderInlineCode(row.locations)" />
        </template>
      </el-table-column>
    </el-table>

    <div class="tool-dirs">
      <div class="tool-dirs-head">
        <span class="tool-dirs-title-wrap">
          <span class="tool-dirs-title">{{ t('system.toolDirsHeading') }}</span>
          <HelpTip :content="t('system.toolDirsHelp')" />
        </span>
      </div>

      <div class="tool-dirs-form">
        <el-input
          v-model="newToolDir"
          size="small"
          clearable
          :placeholder="t('system.toolDirsPlaceholder')"
          @input="emit('clear-error')"
          @keyup.enter="submit"
        />
        <div class="tool-dirs-actions">
          <el-button size="small" :icon="'Folder'" :disabled="saving" @click="emit('browse', newToolDir)">
            {{ t('system.toolDirsBrowse') }}
          </el-button>
          <el-button
            type="primary"
            size="small"
            :loading="saving"
            :disabled="!newToolDir.trim()"
            @click="submit"
          >
            {{ t('system.toolDirsAdd') }}
          </el-button>
        </div>
      </div>

      <p v-if="error" class="tool-dirs-error" role="alert">{{ error }}</p>
      <p v-if="workDir" class="muted tool-dirs-workdir">
        <span>{{ t('system.toolDirsWorkDir') }}</span>
        <code class="mono">{{ workDir }}</code>
      </p>

      <div v-if="toolDirs.length" class="tool-dirs-list">
        <div v-for="dir in toolDirs" :key="dir" class="tool-dir-row">
          <code class="mono">{{ dir }}</code>
          <el-button
            text
            size="small"
            :disabled="saving"
            @click="emit('remove', dir)"
          >
            {{ t('system.toolDirsRemove') }}
          </el-button>
        </div>
      </div>
      <p v-else class="muted tool-dirs-empty">{{ t('system.toolDirsEmpty') }}</p>
    </div>
  </section>
</template>

<style scoped>
.panel {
  padding: var(--s-lg);
}

.panel > .section-title {
  margin-bottom: var(--s-sm);
}

.panel > .section-title:has(+ .sub) {
  margin-bottom: var(--s-xs);
}

.sub {
  font-size: 12.5px;
  margin: 0 0 14px;
  line-height: 1.6;
}

.tool-dirs-title-wrap {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}

.cache-table {
  --el-table-border-color: var(--border);
}

.cache-tool {
  font-size: 12px;
  font-weight: 600;
}

.cache-effect {
  font-size: 12px;
  line-height: 1.5;
  color: var(--text-body);
}

.channel-locations :deep(code) {
  font-family: var(--font-mono);
  font-size: 11.5px;
  padding: 1px 5px;
  border-radius: var(--r-xs);
  background: var(--surface-card);
  color: var(--text-body);
}

.cache-footnote {
  font-size: 12px;
  line-height: 1.6;
  margin: var(--s-sm) 0 0;
}

.tool-dirs {
  margin-top: var(--s-lg);
}

.tool-dirs-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--s-sm);
  margin-bottom: var(--s-xs);
}

.tool-dirs-title {
  font: var(--t-title-sm);
  color: var(--text);
}

.tool-dirs-form {
  display: flex;
  gap: var(--s-xs);
  align-items: center;
}

.tool-dirs-actions {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  flex: none;
}

.tool-dirs-actions .el-button {
  margin-left: 0;
}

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

.tool-dirs-examples {
  margin: var(--s-xs) 0 0;
  font-size: 12px;
  line-height: 1.6;
}

.tool-dirs-workdir {
  margin: 4px 0 0;
  font-size: 12px;
  line-height: 1.5;
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 4px;
}

.tool-dirs-workdir code {
  font-size: 11.5px;
  padding: 1px 6px;
  border-radius: var(--r-xs);
  background: var(--surface-card);
  color: var(--text-body);
  word-break: break-all;
}

.tool-dirs-list {
  margin-top: var(--s-sm);
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.tool-dir-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--s-xs);
  padding: 6px 10px;
  border-radius: var(--r-sm);
  background: var(--surface-soft);
  border: 1px solid var(--border);
}

.tool-dir-row code {
  font-size: 12px;
  color: var(--text-body);
  word-break: break-all;
}

.tool-dirs-empty {
  margin: var(--s-xs) 0 0;
  font-size: 12px;
  line-height: 1.5;
}
</style>
