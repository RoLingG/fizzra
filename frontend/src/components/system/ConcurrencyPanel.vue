<script setup lang="ts">
// 系统页扫描并发与资源占用面板
// 提供低占用、均衡与自定义三档切换，保存后持久化并在下次扫描生效
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'

import HelpTip from '@/components/HelpTip.vue'
import SegmentedSwitch from '@/components/SegmentedSwitch.vue'

type ConcurrencyMode = 'eco' | 'balanced' | 'custom'

const props = defineProps<{
  cpuCount: number
  concurrency: number
  heavyConcurrency: number
  defaultConcurrency: number
  defaultHeavyConcurrency: number
  saving: boolean
}>()

const emit = defineEmits<{
  save: [concurrency: number, heavyConcurrency: number]
}>()

const { t } = useI18n()

/** 低占用档目标值，常规机器压到 2 和 1，弱机本身默认 2 和 1 时进一步降到 1 和 1 */
const ecoTarget = computed(() => ({
  concurrency: props.defaultConcurrency <= 2 ? 1 : 2,
  heavyConcurrency: 1,
}))

const derivedMode = computed<ConcurrencyMode>(() => {
  if (
    props.concurrency === props.defaultConcurrency &&
    props.heavyConcurrency === props.defaultHeavyConcurrency
  ) {
    return 'balanced'
  }
  if (
    props.concurrency === ecoTarget.value.concurrency &&
    props.heavyConcurrency === ecoTarget.value.heavyConcurrency
  ) {
    return 'eco'
  }
  return 'custom'
})

const mode = ref<ConcurrencyMode>(derivedMode.value)
const draftConcurrency = ref(props.concurrency)
const draftHeavy = ref(props.heavyConcurrency)

watch(
  () => [props.concurrency, props.heavyConcurrency, props.defaultConcurrency, props.defaultHeavyConcurrency],
  () => {
    mode.value = derivedMode.value
    draftConcurrency.value = props.concurrency
    draftHeavy.value = props.heavyConcurrency
  },
  { immediate: true },
)

const modeOptions = computed(() => [
  { value: 'eco' as const, label: t('system.concurrencyModeEco') },
  { value: 'balanced' as const, label: t('system.concurrencyModeBalanced') },
  { value: 'custom' as const, label: t('system.concurrencyModeCustom') },
])

function onModeChange(next: ConcurrencyMode) {
  mode.value = next
  if (next === 'balanced') {
    // 传 0 通知后端恢复按宿主机核数自动计算的默认值
    emit('save', 0, 0)
    return
  }
  if (next === 'eco') {
    emit('save', ecoTarget.value.concurrency, ecoTarget.value.heavyConcurrency)
    return
  }
  draftConcurrency.value = props.concurrency
  draftHeavy.value = props.heavyConcurrency
}

const customDirty = computed(
  () => draftConcurrency.value !== props.concurrency || draftHeavy.value !== props.heavyConcurrency,
)

function saveCustom() {
  const c = Math.min(16, Math.max(1, Math.round(draftConcurrency.value || 1)))
  const h = Math.min(4, c, Math.max(1, Math.round(draftHeavy.value || 1)))
  draftConcurrency.value = c
  draftHeavy.value = h
  emit('save', c, h)
}

function resetBalanced() {
  emit('save', 0, 0)
}
</script>

<template>
  <section class="card panel concurrency-card" v-reveal>
    <div class="panel-head-bar">
      <div class="panel-head-copy">
        <div class="panel-head-title">
          <h2 class="section-title">{{ t('system.concurrencyHeading') }}</h2>
          <HelpTip :content="t('system.concurrencyHelp')" />
        </div>
        <p class="panel-head-sub">{{ t('system.concurrencyShort') }}</p>
      </div>
      <div class="head-right">
        <span v-if="cpuCount > 0" class="cpu-pill mono">
          {{ t('system.concurrencyCpuBadge', { count: cpuCount }) }}
        </span>
        <SegmentedSwitch
          :model-value="mode"
          :options="modeOptions"
          :disabled="saving"
          :aria-label="t('system.concurrencyHeading')"
          @change="onModeChange"
        />
      </div>
    </div>

    <div class="concurrency-summary">
      <span class="muted">{{ t('system.concurrencyCurrentLabel') }}</span>
      <span class="pill mono">
        {{ t('system.concurrencyGlobalBadge', { count: concurrency }) }}
      </span>
      <span class="pill mono">
        {{ t('system.concurrencyHeavyBadge', { count: heavyConcurrency }) }}
      </span>
      <span class="muted next-note">{{ t('system.optionsFootnote') }}</span>
    </div>

    <Transition name="fz-swap">
      <div v-if="mode === 'custom'" class="custom-panel">
        <div class="custom-grid">
          <div class="custom-field">
            <label class="field-label">
              <span>{{ t('system.concurrencyGlobalLabel') }}</span>
              <HelpTip :content="t('system.concurrencyGlobalHelp', { def: defaultConcurrency })" />
            </label>
            <el-input-number
              v-model="draftConcurrency"
              :min="1"
              :max="16"
              :disabled="saving"
            />
          </div>

          <div class="custom-field">
            <label class="field-label">
              <span>{{ t('system.concurrencyHeavyLabel') }}</span>
              <HelpTip :content="t('system.concurrencyHeavyHelp', { def: defaultHeavyConcurrency })" />
            </label>
            <el-input-number
              v-model="draftHeavy"
              :min="1"
              :max="Math.min(4, draftConcurrency)"
              :disabled="saving"
            />
          </div>
        </div>

        <div class="custom-actions">
          <el-button
            type="primary"
            size="small"
            :loading="saving"
            :disabled="!customDirty"
            @click="saveCustom"
          >
            {{ t('system.concurrencyApply') }}
          </el-button>
          <el-button size="small" :disabled="saving" @click="resetBalanced">
            {{ t('system.concurrencyReset') }}
          </el-button>
        </div>
      </div>
    </Transition>
  </section>
</template>

<style scoped>
.panel {
  padding: var(--s-lg);
}

.head-right {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--s-xs);
}

.cpu-pill {
  font-size: 11.5px;
  padding: 2px 8px;
  border-radius: var(--r-pill);
  border: 1px solid var(--border);
  background: var(--bg-sunken);
  color: var(--text-muted);
}

.concurrency-summary {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--s-xs);
  font-size: 12.5px;
}

.next-note {
  margin-left: auto;
  font-size: 12px;
}

.custom-panel {
  margin-top: var(--s-md);
  padding-top: var(--s-md);
  border-top: 1px solid var(--border);
  display: flex;
  flex-direction: column;
  gap: var(--s-md);
}

.custom-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--s-md);
}

.custom-field {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.custom-field :deep(.el-input-number) {
  width: 100%;
}

.field-label {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: 13px;
  font-weight: 500;
  color: var(--text);
}

.custom-actions {
  display: flex;
  align-items: center;
  gap: var(--s-xs);
}

@media (max-width: 640px) {
  .custom-grid {
    grid-template-columns: 1fr;
  }

  .next-note {
    margin-left: 0;
  }
}
</style>
