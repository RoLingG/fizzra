<script setup lang="ts">
// 系统页极简 BYOK 模型配置面板：支持 OpenAI 兼容 / Anthropic 原生与本机 Ollama，接口永不回传明文 Key
import { computed, onMounted, reactive, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { useI18n } from 'vue-i18n'

import { aiApi, reportError } from '@/api/client'
import type { AIProtocol, AIProvider } from '@/api/types'
import { useConfirmDialog } from '@/composables/useConfirmDialog'
import ConfirmDialog from '@/components/ConfirmDialog.vue'
import HelpTip from '@/components/HelpTip.vue'
import SegmentedSwitch from '@/components/SegmentedSwitch.vue'

const props = defineProps<{
  offline: boolean
}>()

const { t } = useI18n()
const confirmDialog = useConfirmDialog()

const loading = ref(false)
const protocolOptions = computed(() => [
  { value: 'openai' as AIProtocol, label: t('ai.protoOpenAIShort') },
  { value: 'anthropic' as AIProtocol, label: t('ai.protoAnthropicShort') },
])
const providers = ref<AIProvider[]>([])
const testingId = ref('')
const dialogOpen = ref(false)
const saving = ref(false)
const editingId = ref('')
const fetchingModels = ref(false)
const availableModels = ref<string[]>([])

const form = reactive({
  name: '',
  protocol: 'openai' as AIProtocol,
  baseUrl: 'https://api.openai.com/v1',
  apiKey: '',
  clearKey: false,
  model: '',
  timeoutSec: 120,
  isDefault: true,
})

async function load() {
  loading.value = true
  try {
    const res = await aiApi.listProviders()
    providers.value = res.providers ?? []
  } catch (error) {
    reportError(error, t('ai.loadProvidersError'))
  } finally {
    loading.value = false
  }
}

function openAdd() {
  editingId.value = ''
  availableModels.value = []
  form.name = ''
  form.protocol = 'openai'
  form.baseUrl = 'https://api.openai.com/v1'
  form.apiKey = ''
  form.clearKey = false
  form.model = ''
  form.timeoutSec = 120
  form.isDefault = providers.value.length === 0
  dialogOpen.value = true
}

function openEdit(item: AIProvider) {
  editingId.value = item.id
  availableModels.value = item.model ? [item.model] : []
  form.name = item.name
  form.protocol = item.protocol
  form.baseUrl = item.baseUrl
  form.apiKey = ''
  form.clearKey = false
  form.model = item.model
  form.timeoutSec = item.timeoutSec || 120
  form.isDefault = item.isDefault
  dialogOpen.value = true
}

async function fetchModels() {
  const baseUrl = form.baseUrl.trim()
  if (!baseUrl) {
    ElMessage.warning(t('ai.needBaseUrlForModels'))
    return
  }
  if (fetchingModels.value) return
  fetchingModels.value = true
  try {
    const list = await aiApi.listModels({
      providerId: editingId.value || undefined,
      protocol: form.protocol,
      baseUrl,
      apiKey: form.apiKey.trim() || undefined,
    })
    availableModels.value = list
    if (list.length === 0) {
      ElMessage.info(t('ai.fetchModelsEmpty'))
      return
    }
    if (!form.model.trim()) {
      form.model = list[0]
    }
    ElMessage.success(t('ai.fetchModelsSuccess', { count: list.length }))
  } catch (error) {
    reportError(error, t('ai.fetchModelsError'))
  } finally {
    fetchingModels.value = false
  }
}

async function submit() {
  if (!form.name.trim() || !form.baseUrl.trim() || !form.model.trim()) {
    ElMessage.warning(t('ai.validateRequired'))
    return
  }
  saving.value = true
  try {
    const payload = {
      name: form.name.trim(),
      protocol: form.protocol,
      baseUrl: form.baseUrl.trim(),
      apiKey: form.apiKey.trim(),
      clearKey: form.clearKey,
      model: form.model.trim(),
      timeoutSec: form.timeoutSec,
      isDefault: form.isDefault,
    }
    if (editingId.value) {
      await aiApi.updateProvider(editingId.value, payload)
      ElMessage.success(t('ai.providerUpdated'))
    } else {
      await aiApi.createProvider(payload)
      ElMessage.success(t('ai.providerCreated'))
    }
    dialogOpen.value = false
    await load()
  } catch (error) {
    reportError(error, t('ai.saveProviderError'))
  } finally {
    saving.value = false
  }
}

async function remove(item: AIProvider) {
  const confirmed = await confirmDialog.ask({
    title: t('ai.deleteConfirmTitle'),
    body: t('ai.deleteConfirmBody', { name: item.name }),
    confirmText: t('common.delete'),
  })
  if (!confirmed) return
  try {
    await aiApi.deleteProvider(item.id)
    ElMessage.success(t('ai.providerDeleted'))
    await load()
  } catch (error) {
    reportError(error, t('ai.deleteProviderError'))
  }
}

async function testConnection(item: AIProvider) {
  if (testingId.value) return
  testingId.value = item.id
  try {
    await aiApi.testProvider(item.id)
    ElMessage.success(t('ai.testSuccess', { name: item.name }))
  } catch (error) {
    reportError(error, t('ai.testFailed'))
  } finally {
    testingId.value = ''
  }
}

onMounted(load)
</script>

<template>
  <section class="card panel no-card-wave" v-reveal>
    <div class="panel-head-bar">
      <div class="panel-head-copy">
        <div class="panel-head-title">
          <h2 class="section-title">{{ t('ai.providersHeading') }}</h2>
          <HelpTip :content="t('ai.offlineNoteIdle')" />
        </div>
        <p class="panel-head-sub">{{ t('ai.providersSubShort') }}</p>
      </div>
      <el-button size="small" :icon="'Plus'" @click="openAdd">
        {{ t('ai.addProvider') }}
      </el-button>
    </div>

    <p v-if="props.offline" class="offline-banner">
      {{ t('ai.offlineNoteActive') }}
    </p>

    <el-table v-if="providers.length" v-loading="loading" :data="providers" size="small" class="ai-table">
      <el-table-column :label="t('ai.colName')" min-width="140">
        <template #default="{ row }">
          <div class="name-cell">
            <span class="provider-name">{{ row.name }}</span>
            <span v-if="row.isDefault" class="meta-pill is-default">{{ t('ai.defaultTag') }}</span>
          </div>
        </template>
      </el-table-column>

      <el-table-column :label="t('ai.colProtocol')" width="120">
        <template #default="{ row }">
          <span class="meta-pill mono">{{ row.protocol }}</span>
        </template>
      </el-table-column>

      <el-table-column :label="t('ai.colModel')" min-width="150">
        <template #default="{ row }">
          <span class="mono">{{ row.model }}</span>
        </template>
      </el-table-column>

      <el-table-column :label="t('ai.colEndpoint')" min-width="180">
        <template #default="{ row }">
          <div class="endpoint-cell">
            <span class="mono">{{ row.host }}</span>
            <span class="meta-pill" :class="{ 'is-local': row.isLocal }">
              {{ row.isLocal ? t('ai.localTag') : t('ai.cloudTag') }}
            </span>
          </div>
        </template>
      </el-table-column>

      <el-table-column :label="t('ai.colKey')" width="150">
        <template #default="{ row }">
          <span class="mono muted">{{ row.hasKey ? row.keyMask : t('ai.noKey') }}</span>
        </template>
      </el-table-column>

      <el-table-column :label="t('ai.colActions')" width="200" align="right">
        <template #default="{ row }">
          <el-button
            size="small"
            text
            :loading="testingId === row.id"
            :disabled="props.offline && !row.isLocal"
            @click="testConnection(row)"
          >
            {{ t('ai.testBtn') }}
          </el-button>
          <el-button size="small" text :icon="'Edit'" @click="openEdit(row)" />
          <el-button size="small" text :icon="'Delete'" @click="remove(row)" />
        </template>
      </el-table-column>
    </el-table>

    <p v-else class="muted empty-hint">{{ t('ai.providersEmpty') }}</p>

    <el-dialog
      v-model="dialogOpen"
      width="540px"
      class="fz-dialog"
      align-center
      :show-close="false"
      append-to-body
    >
      <template #header="{ titleId, titleClass }">
        <div class="fz-dialog-head">
          <span :id="titleId" :class="titleClass" class="fz-dialog-title">
            {{ editingId ? t('ai.editProviderTitle') : t('ai.addProviderTitle') }}
          </span>
          <button
            type="button"
            class="fz-dialog-close"
            :aria-label="t('common.close')"
            @click="dialogOpen = false"
          >
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round">
              <path d="M18 6 6 18M6 6l12 12" />
            </svg>
          </button>
        </div>
      </template>

      <el-form label-position="top" class="fz-group-stack" @submit.prevent="submit">
        <div class="fz-group">
          <div class="fz-group-head">
            <div class="fz-group-title-wrap">
              <span class="fz-group-title">{{ t('ai.sectionConnection') }}</span>
            </div>
            <SegmentedSwitch
              v-model="form.protocol"
              :options="protocolOptions"
              :aria-label="t('ai.formProtocol')"
            />
          </div>

          <el-form-item :label="t('ai.formName')" required>
            <el-input v-model="form.name" :placeholder="t('ai.phName')" />
          </el-form-item>

          <el-form-item required>
            <template #label>
              <span class="fz-label-inline">
                <span>{{ t('ai.formBaseUrl') }}</span>
                <HelpTip :content="t('ai.hintBaseUrl')" />
              </span>
            </template>
            <el-input v-model="form.baseUrl" :placeholder="t('ai.phBaseUrl')" />
          </el-form-item>

          <el-form-item>
            <template #label>
              <span class="fz-label-inline">
                <span>{{ t('ai.formApiKey') }}</span>
                <HelpTip :content="t('ai.hintApiKey')" />
              </span>
            </template>
            <el-input
              v-model="form.apiKey"
              type="password"
              show-password
              :placeholder="editingId ? t('ai.phApiKeyEdit') : t('ai.phApiKey')"
            />
          </el-form-item>
        </div>

        <div class="fz-group">
          <div class="fz-group-head">
            <div class="fz-group-title-wrap">
              <span class="fz-group-title">{{ t('ai.sectionModelParams') }}</span>
            </div>
          </div>

          <el-form-item :label="t('ai.formModel')" required>
            <div class="model-row">
              <el-select
                v-model="form.model"
                filterable
                allow-create
                default-first-option
                clearable
                :placeholder="t('ai.phModel')"
                class="model-select"
              >
                <el-option v-for="m in availableModels" :key="m" :label="m" :value="m" />
              </el-select>
              <el-button
                class="fetch-btn"
                :icon="'Refresh'"
                :loading="fetchingModels"
                @click="fetchModels"
              >
                {{ t('ai.fetchModels') }}
              </el-button>
            </div>
          </el-form-item>

          <div class="option-strip">
            <div class="option-cell">
              <span class="option-label">{{ t('ai.formTimeout') }}</span>
              <el-input-number v-model="form.timeoutSec" size="small" :min="15" :max="600" :step="15" />
            </div>
            <div class="option-cell">
              <span class="option-label">{{ t('ai.formDefault') }}</span>
              <el-switch v-model="form.isDefault" />
            </div>
          </div>
        </div>
      </el-form>

      <template #footer>
        <el-button @click="dialogOpen = false">{{ t('common.cancel') }}</el-button>
        <el-button type="primary" :loading="saving" @click="submit">{{ t('common.save') }}</el-button>
      </template>
    </el-dialog>

    <ConfirmDialog :state="confirmDialog.state" @settle="confirmDialog.settle" />
  </section>
</template>

<style scoped>
.offline-banner {
  margin: 0 0 var(--s-sm);
  padding: 8px 12px;
  border-radius: var(--r-sm);
  border: 1px solid var(--border);
  background: var(--bg-sunken);
  color: var(--text-body);
  font-size: 12px;
  line-height: 1.5;
}

.ai-table {
  width: 100%;
}

.name-cell,
.endpoint-cell {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
}

.provider-name {
  font-weight: 600;
}

.meta-pill {
  display: inline-block;
  padding: 1px 8px;
  border-radius: var(--r-pill);
  background: var(--bg-sunken);
  color: var(--text-muted);
  font-size: 11.5px;
  line-height: 1.5;
  white-space: nowrap;
}

.meta-pill.is-default {
  color: var(--text);
  border: 1px solid var(--border);
  font-weight: 500;
}

.meta-pill.is-local {
  background: var(--sev-ok-bg);
  color: var(--sev-ok);
}

.empty-hint {
  margin: var(--s-xs) 0 0;
  font-size: 13px;
}

.model-row {
  display: flex;
  align-items: center;
  gap: 8px;
  width: 100%;
}

.model-select {
  flex: 1;
  min-width: 0;
}

.fetch-btn {
  flex: none;
  height: 38px;
}

.option-strip {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--s-md);
  flex-wrap: wrap;
  padding-top: 12px;
  margin-top: 12px;
  border-top: 1px solid var(--border);
}

.option-cell {
  display: flex;
  align-items: center;
  gap: 10px;
}

.option-label {
  font-size: 12.5px;
  color: var(--text-body);
}
</style>
