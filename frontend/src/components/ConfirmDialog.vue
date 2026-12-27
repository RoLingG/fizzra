<script setup lang="ts">
import { useI18n } from 'vue-i18n'

import type { ConfirmDialogState } from '@/composables/useConfirmDialog'

const props = defineProps<{
  state: ConfirmDialogState
}>()

const emit = defineEmits<{
  settle: [ok: boolean]
}>()

const { t } = useI18n()

function canConfirm(): boolean {
  return !props.state.confirmWord || props.state.typed === props.state.confirmWord
}
</script>

<template>
  <el-dialog
    v-model="state.open"
    width="450px"
    class="fz-dialog confirm-dialog"
    align-center
    append-to-body
    :show-close="false"
    :close-on-click-modal="false"
    @closed="emit('settle', false)"
  >
    <template #header="{ titleId, titleClass }">
      <div class="fz-dialog-head">
        <span :id="titleId" :class="titleClass" class="fz-dialog-title">{{ state.title }}</span>
        <button
          type="button"
          class="fz-dialog-close"
          :aria-label="t('common.close')"
          @click="emit('settle', false)"
        >
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round">
            <path d="M18 6 6 18M6 6l12 12" />
          </svg>
        </button>
      </div>
    </template>

    <div class="confirm-stack">
      <aside v-if="state.warning" class="confirm-notice">
        <span class="confirm-notice-mark" aria-hidden="true">
          <svg viewBox="0 0 16 16" width="15" height="15">
            <path d="M8 1.8 15 14H1z" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linejoin="round" />
            <path d="M8 6.2v3.4" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" />
            <circle cx="8" cy="11.7" r="0.95" fill="currentColor" />
          </svg>
        </span>
        <span class="confirm-notice-text">{{ state.warning }}</span>
      </aside>

      <p v-if="state.body" class="confirm-body">{{ state.body }}</p>

      <!-- 结构化键值对摘要卡片（如外发远程 AI 模型时的端点/模型/范围一览） -->
      <dl v-if="state.facts.length" class="confirm-facts">
        <div v-for="(fact, idx) in state.facts" :key="idx" class="confirm-fact-row">
          <dt class="confirm-fact-label">{{ fact.label }}</dt>
          <dd class="confirm-fact-value" :class="{ mono: fact.mono }">{{ fact.value }}</dd>
        </div>
      </dl>

      <aside v-if="state.note" class="confirm-note">
        <span class="confirm-note-icon" aria-hidden="true">
          <svg viewBox="0 0 16 16" width="14" height="14" fill="none" stroke="currentColor" stroke-width="1.5">
            <path d="M8 1.8 13.5 4v3.8c0 3.2-2.2 5.4-5.5 6.4-3.3-1-5.5-3.2-5.5-6.4V4L8 1.8Z" stroke-linejoin="round" />
            <path d="m5.8 8.1 1.5 1.5 3-3.1" stroke-linecap="round" stroke-linejoin="round" />
          </svg>
        </span>
        <span>{{ state.note }}</span>
      </aside>

      <div v-if="state.confirmWord" class="confirm-word">
        <el-input
          v-model="state.typed"
          :placeholder="state.confirmWord"
          @keyup.enter="canConfirm() && emit('settle', true)"
        />
        <div v-if="state.confirmWordHint" class="field-hint muted">
          {{ state.confirmWordHint }}
        </div>
      </div>
    </div>

    <template #footer>
      <el-button @click="emit('settle', false)">{{ t('common.cancel') }}</el-button>
      <el-button
        type="primary"
        :disabled="!canConfirm()"
        @click="emit('settle', true)"
      >
        {{ state.confirmText || t('common.delete') }}
      </el-button>
    </template>
  </el-dialog>
</template>

<style scoped>
.confirm-stack {
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.confirm-notice {
  display: flex;
  gap: 10px;
  padding: 11px 13px;
  border-radius: var(--r-md);
  background: var(--danger-bg);
  border: 1px solid var(--border);
}

.confirm-notice-mark {
  flex: none;
  margin-top: 1px;
  color: var(--danger);
}

.confirm-notice-text {
  font-size: 12.5px;
  line-height: 1.55;
  color: var(--text-body);
}

.confirm-body {
  margin: 0;
  font-size: 13.5px;
  line-height: 1.6;
  color: var(--text-body);
}

.confirm-facts {
  margin: 0;
  border-radius: var(--r-md);
  background: var(--bg-sunken);
  border: 1px solid var(--border);
  overflow: hidden;
}

.confirm-fact-row {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 16px;
  padding: 9px 14px;
  border-bottom: 1px solid var(--border);
  font-size: 12.5px;
}

.confirm-fact-row:last-child {
  border-bottom: 0;
}

.confirm-fact-label {
  flex: none;
  color: var(--text-muted);
}

.confirm-fact-value {
  margin: 0;
  color: var(--text);
  font-weight: 500;
  text-align: right;
  word-break: break-all;
}

.confirm-note {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  padding: 9px 12px;
  border-radius: var(--r-sm);
  background: var(--surface-soft);
  border: 1px solid var(--border);
  font-size: 12px;
  line-height: 1.5;
  color: var(--text-muted);
}

.confirm-note-icon {
  flex: none;
  margin-top: 1px;
  color: var(--text-body);
}

.confirm-word {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.field-hint {
  font-size: 12px;
  line-height: 1.5;
}
</style>
