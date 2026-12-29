<script setup lang="ts">
// 系统页：服务端运行信息、离线开关、缓存说明，以及分析器/工具目录/缺失工具/CI 模板等子面板协调
import { computed, onMounted, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { useI18n } from 'vue-i18n'
import { storeToRefs } from 'pinia'

import { ApiError, reportError } from '@/api/client'
import type { AnalyzerOption, AnalyzerReadiness } from '@/api/types'
import { useSystemStore } from '@/stores/system'
import AnalyzerGridPanel from '@/components/system/AnalyzerGridPanel.vue'
import AnalyzerSettingsDrawer from '@/components/system/AnalyzerSettingsDrawer.vue'
import AiProvidersPanel from '@/components/system/AiProvidersPanel.vue'
import CiTemplateCard from '@/components/system/CiTemplateCard.vue'
import ConcurrencyPanel from '@/components/system/ConcurrencyPanel.vue'
import DirBrowserDialog from '@/components/system/DirBrowserDialog.vue'
import HelpTip from '@/components/HelpTip.vue'
import MissingToolsPanel from '@/components/system/MissingToolsPanel.vue'
import ToolChannelsPanel from '@/components/system/ToolChannelsPanel.vue'

const { t } = useI18n()
const systemStore = useSystemStore()
const { info, unavailable } = storeToRefs(systemStore)

const loading = ref(!info.value)
const savingOffline = ref(false)
const savingConcurrency = ref(false)
const savingOption = ref('')
const toolDirError = ref('')
const savingToolDirs = ref(false)
const reprobing = ref(false)

const dirBrowserOpen = ref(false)
const dirBrowserInitial = ref('')
const channelsRef = ref<InstanceType<typeof ToolChannelsPanel> | null>(null)

const settingsAnalyzer = ref<AnalyzerReadiness | null>(null)
const settingsOpen = ref(false)

function openSettings(analyzer: AnalyzerReadiness) {
  settingsAnalyzer.value = analyzer
  settingsOpen.value = true
}

const networkAnalyzers = ['cargo-audit', 'govulncheck', 'osv-scanner']

// 用 computed 才能在切换语言后重建
const cacheRows = computed(() => [
  {
    tool: 'ruff',
    state: t('system.cacheDisabled'),
    tagType: 'success' as const,
    effect: t('system.cacheRuff'),
  },
  {
    tool: 'golangci-lint',
    state: t('system.cacheActive'),
    tagType: 'warning' as const,
    effect: t('system.cacheGolangci'),
  },
  {
    tool: 'staticcheck',
    state: t('system.cacheActive'),
    tagType: 'warning' as const,
    effect: t('system.cacheStaticcheck'),
  },
  {
    tool: 'govulncheck',
    state: t('system.cacheActive'),
    tagType: 'warning' as const,
    effect: t('system.cacheGovulncheck'),
  },
  {
    tool: 'go vet',
    state: t('system.cacheBuildOnly'),
    tagType: 'info' as const,
    effect: t('system.cacheGovet'),
  },
])

// 保存成功后由 systemStore 回写状态，顶栏与各视图自动同步
async function setOffline(enabled: boolean) {
  savingOffline.value = true
  try {
    await systemStore.setOffline(enabled)
    ElMessage.success(t('system.offlineSaved'))
  } catch (error) {
    reportError(error, t('errors.loadSystem'))
  } finally {
    savingOffline.value = false
  }
}

async function setConcurrency(concurrency: number, heavyConcurrency: number) {
  savingConcurrency.value = true
  try {
    await systemStore.setConcurrency(concurrency, heavyConcurrency)
    ElMessage.success(t('system.concurrencySaved'))
  } catch (error) {
    reportError(error, t('errors.loadSystem'))
  } finally {
    savingConcurrency.value = false
  }
}

function formatToolDirError(error: unknown): string {
  if (error instanceof ApiError) {
    const notFound = error.message.match(/directory not found:\s*(.+)$/i)
    if (notFound) {
      return t('system.toolDirsErrNotFound', { path: notFound[1].trim() })
    }
    const reason = error.message.replace(/^invalid input:\s*/i, '').trim()
    if (reason) {
      return t('system.toolDirsErrFallback', { reason })
    }
  }
  return t('errors.invalidInput')
}

// 添加自定义工具目录并立即触发服务端重探，校验失败时在输入框下方给出具体路径原因
async function submitToolDir(raw: string): Promise<boolean> {
  const dir = raw.trim()
  if (!dir || savingToolDirs.value) return false
  toolDirError.value = ''
  savingToolDirs.value = true
  try {
    const next = [...(info.value?.toolDirs ?? []), dir]
    await systemStore.setToolDirs(next)
    channelsRef.value?.clearInput()
    ElMessage.success(t('system.toolDirsSaved'))
    return true
  } catch (error) {
    toolDirError.value = formatToolDirError(error)
    return false
  } finally {
    savingToolDirs.value = false
  }
}

function openDirBrowser(initialDir: string) {
  dirBrowserInitial.value = initialDir
  dirBrowserOpen.value = true
}

async function onSelectDir(dir: string) {
  const ok = await submitToolDir(dir)
  if (ok) {
    dirBrowserOpen.value = false
  }
}

// 移除某个自定义工具目录并立即重探
async function removeToolDir(dir: string) {
  if (savingToolDirs.value) return
  savingToolDirs.value = true
  try {
    const next = (info.value?.toolDirs ?? []).filter((d) => d !== dir)
    await systemStore.setToolDirs(next)
    ElMessage.success(t('system.toolDirsSaved'))
  } catch (error) {
    reportError(error, t('errors.loadSystem'))
  } finally {
    savingToolDirs.value = false
  }
}

// 手动刷新全部外部工具探测结果，放完二进制后无需重启 Fizzra
async function reprobeTools() {
  if (reprobing.value) return
  reprobing.value = true
  try {
    await systemStore.reprobe()
    ElMessage.success(t('system.toolDirsReprobed'))
  } catch (error) {
    reportError(error, t('errors.loadSystem'))
  } finally {
    reprobing.value = false
  }
}

// 接口是替换非合并，须发整份映射
async function setOption(analyzerName: string, option: AnalyzerOption, enabled: boolean) {
  const name = `${analyzerName}.${option.key}`
  savingOption.value = name
  try {
    const next: Record<string, string> = {
      ...(info.value?.analyzerOptions?.[analyzerName] ?? {}),
      [option.key]: enabled ? 'true' : 'false',
    }
    await systemStore.setAnalyzerOptions(analyzerName, next)
    ElMessage.success(t('system.optionSaved'))
  } catch (error) {
    reportError(error, t('errors.loadSystem'))
  } finally {
    savingOption.value = ''
  }
}

onMounted(async () => {
  try {
    await systemStore.fetch(true)
  } catch (error) {
    reportError(error, t('errors.loadSystem'))
  } finally {
    loading.value = false
  }
})
</script>

<template>
  <div v-loading="loading" class="system">
    <div class="page-head" v-reveal>
      <h1 class="page-title">{{ t('nav.system') }}</h1>
      <p class="page-sub">{{ t('system.intro') }}</p>
    </div>
    <template v-if="info">
      <section class="card panel" v-reveal>
        <div class="panel-head-bar">
          <div class="panel-head-title">
            <h2 class="section-title">{{ t('system.server') }}</h2>
          </div>
        </div>
        <dl class="kv">
          <dt>{{ t('system.version') }}</dt>
          <dd class="mono">{{ info.version }}</dd>
          <dt>{{ t('system.mode') }}</dt>
          <dd>{{ info.mode }}</dd>
          <dt>{{ t('system.database') }}</dt>
          <dd class="mono path">{{ info.database }}</dd>
          <dt>{{ t('system.workspace') }}</dt>
          <dd class="mono path">{{ info.workspace }}</dd>
          <dt>{{ t('system.configFile') }}</dt>
          <dd class="mono path">{{ info.configFile || t('system.builtinDefaults') }}</dd>
          <dt>{{ t('system.projects') }}</dt>
          <dd>{{ info.projectCount }}</dd>
          <dt>{{ t('system.rules') }}</dt>
          <dd>{{ info.ruleCount }}</dd>
          <dt>{{ t('system.runningTasks') }}</dt>
          <dd>{{ info.runningTasks }}</dd>
        </dl>
      </section>

      <section class="card panel offline-card" v-reveal>
        <div class="panel-head-bar">
          <div class="panel-head-copy">
            <div class="panel-head-title">
              <h2 class="section-title">{{ t('system.offlineLabel') }}</h2>
              <HelpTip :content="t('system.offlineHint')" />
            </div>
            <p class="panel-head-sub">{{ t('system.offlineShort') }}</p>
          </div>
          <el-switch
            class="offline-switch"
            :model-value="info.offline"
            :loading="savingOffline"
            :aria-label="t('system.offlineLabel')"
            @change="setOffline($event as boolean)"
          />
        </div>
        <div class="offline-affects">
          <span class="muted">{{ t('system.offlineAffectsLabel') }}</span>
          <span
            v-for="name in networkAnalyzers"
            :key="name"
            class="pill mono affect-pill"
            :class="{ active: info.offline }"
          >
            {{ name }}
          </span>
        </div>
      </section>

      <ConcurrencyPanel
        :cpu-count="info.cpuCount ?? 0"
        :concurrency="info.scanConcurrency ?? info.defaultConcurrency ?? 4"
        :heavy-concurrency="info.heavyConcurrency ?? info.defaultHeavyConcurrency ?? 2"
        :default-concurrency="info.defaultConcurrency ?? 4"
        :default-heavy-concurrency="info.defaultHeavyConcurrency ?? 2"
        :saving="savingConcurrency"
        @save="setConcurrency"
      />

      <AiProvidersPanel :offline="info.offline" />

      <section class="card panel no-card-wave" v-reveal>
        <div class="panel-head-bar">
          <div class="panel-head-copy">
            <div class="panel-head-title">
              <h2 class="section-title">{{ t('system.cacheHeading') }}</h2>
              <HelpTip :content="t('system.cacheHelp')" />
            </div>
            <p class="panel-head-sub">{{ t('system.cacheShort') }}</p>
          </div>
        </div>

        <el-table :data="cacheRows" size="small" class="cache-table">
          <el-table-column :label="t('system.cacheColTool')" width="150">
            <template #default="{ row }">
              <span class="mono cache-tool">{{ row.tool }}</span>
            </template>
          </el-table-column>
          <el-table-column :label="t('system.cacheColState')" width="130">
            <template #default="{ row }">
              <el-tag :type="row.tagType" size="small" effect="plain">{{ row.state }}</el-tag>
            </template>
          </el-table-column>
          <el-table-column :label="t('system.cacheColEffect')" min-width="280">
            <template #default="{ row }">
              <span class="cache-effect">{{ row.effect }}</span>
            </template>
          </el-table-column>
        </el-table>
      </section>

      <AnalyzerGridPanel
        :analyzers="info.analyzers"
        :analyzer-options="info.analyzerOptions"
        @configure="openSettings"
      />

      <AnalyzerSettingsDrawer
        v-model:open="settingsOpen"
        :analyzer="settingsAnalyzer"
        :analyzer-options="info.analyzerOptions"
        :saving-option="savingOption"
        @toggle="setOption"
      />

      <ToolChannelsPanel
        ref="channelsRef"
        :tool-dirs="info.toolDirs ?? []"
        :work-dir="info.workDir"
        :saving="savingToolDirs"
        :reprobing="reprobing"
        :error="toolDirError"
        @add="submitToolDir"
        @remove="removeToolDir"
        @reprobe="reprobeTools"
        @browse="openDirBrowser"
        @clear-error="toolDirError = ''"
      />

      <MissingToolsPanel :unavailable="unavailable" />

      <CiTemplateCard />

      <DirBrowserDialog
        v-model:open="dirBrowserOpen"
        :initial-path="dirBrowserInitial"
        :saving="savingToolDirs"
        @select="onSelectDir"
      />
    </template>
  </div>
</template>

<style scoped>
.system {
  display: flex;
  flex-direction: column;
  gap: var(--s-md);
}

/* 外层 gap 负责间距，页头不要再叠一层下边距 */
.system .page-head {
  margin-bottom: 0;
}

.panel {
  padding: var(--s-lg);
}

.panel > .section-title {
  margin-bottom: var(--s-sm);
}

.panel > .section-title:has(+ .sub) {
  margin-bottom: var(--s-xs);
}

.kv {
  display: grid;
  grid-template-columns: 160px 1fr;
  gap: 7px 16px;
  margin: 0;
  font-size: 13px;
}

.kv dt {
  color: var(--text-muted);
}

.kv dd {
  margin: 0;
  word-break: break-all;
}

.path {
  font-size: 12px;
}

.sub {
  font-size: 12.5px;
  margin: 0 0 14px;
  line-height: 1.6;
}

.offline-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: var(--s-md);
}

.offline-copy {
  display: flex;
  flex-direction: column;
  gap: 6px;
  min-width: 0;
  flex: 1 1 auto;
}

.offline-copy .section-title {
  margin: 0;
}

.offline-desc {
  margin: 0;
  font-size: 12.5px;
  line-height: 1.55;
}

.offline-switch {
  flex: none;
  margin-right: 0;
  margin-top: 2px;
}

.offline-affects {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px;
  font-size: 12px;
  margin-top: 2px;
}

.affect-pill {
  font-size: 11.5px;
  line-height: 1.3;
  padding: 2px 9px;
  color: var(--text-body);
  background: var(--bg-sunken);
  border: 1px solid var(--border);
  transition:
    background-color 0.2s var(--ease-out),
    border-color 0.2s var(--ease-out),
    color 0.2s var(--ease-out);
}

.affect-pill.active {
  background: var(--surface-card);
  border-color: var(--line-strong);
  color: var(--text);
  font-weight: 500;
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

.cache-footnote {
  font-size: 12px;
  line-height: 1.6;
  margin: var(--s-sm) 0 0;
}
</style>
