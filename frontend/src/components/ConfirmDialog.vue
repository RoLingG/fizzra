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
    width="420px"
    class="confirm-dialog"
    :close-on-click-modal="false"
    @closed="emit('settle', false)"
  >
    <template #header="{ titleId, titleClass }">
      <div class="dialog-head">
        <span :id="titleId" :class="titleClass" class="dialog-title">{{ state.title }}</span>
        <button
          type="button"
          class="dialog-close"
          :aria-label="t('common.close')"
          @click="emit('settle', false)"
        >
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round">
            <path d="M18 6 6 18M6 6l12 12" />
          </svg>
        </button>
      </div>
    </template>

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

    <p class="confirm-body">{{ state.body }}</p>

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
.dialog-head {
  display: flex;
  align-items: center;
  gap: 12px;
}

.dialog-title {
  line-height: 1.2;
}

.dialog-close {
  display: grid;
  place-items: center;
  width: 32px;
  height: 32px;
  border: 0;
  border-radius: 50%;
  background: none;
  cursor: pointer;
  color: var(--text-muted);
  padding: 0;
  margin-left: auto;
  transition:
    background 0.15s var(--ease-out),
    color 0.15s var(--ease-out);
}

.dialog-close:hover {
  background: var(--bg-sunken);
  color: var(--text);
}

.dialog-close svg {
  width: 18px;
  height: 18px;
}

.confirm-notice {
  display: flex;
  gap: 10px;
  padding: 12px 14px;
  margin-bottom: 16px;
  border-radius: var(--r-md);
  background: var(--danger-bg);
}

.confirm-notice-mark {
  flex: none;
  margin-top: 1px;
  color: var(--danger);
}

.confirm-notice-text {
  font-size: 12px;
  line-height: 1.6;
  color: var(--text-body);
}

.confirm-body {
  margin: 0;
  font-size: 13px;
  line-height: 1.7;
  color: var(--text-body);
}

.confirm-word {
  margin-top: 16px;
}

.field-hint {
  margin-top: 6px;
  font-size: 12px;
  line-height: 1.5;
}

.confirm-dialog :deep(.el-dialog__headerbtn) {
  display: none;
}

.confirm-dialog :deep(.el-dialog__header) {
  padding: 26px 28px 0;
  margin-right: 0;
}

.confirm-dialog :deep(.el-dialog__body) {
  padding: 20px 28px 0;
}

.confirm-dialog :deep(.el-dialog__footer) {
  padding: 20px 28px 26px;
}

:deep(.el-overlay-dialog) {
  display: flex;
  align-items: center;
  justify-content: center;
}

:deep(.el-dialog) {
  margin-top: 0;
}
</style>
