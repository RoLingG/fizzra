<script setup lang="ts">
// 问题状态确认弹窗
// 支持标记为已忽略或误报并附带可选备注，后续扫描按指纹自动继承
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'

import type { Issue } from '@/api/types'

const props = defineProps<{
  open: boolean
  mode: 'ignored' | 'false_positive'
  issue: Issue | null
  submitting?: boolean
}>()

const emit = defineEmits<{
  'update:open': [value: boolean]
  confirm: [note: string]
}>()

const { t } = useI18n()

const visible = computed({
  get: () => props.open,
  set: (v: boolean) => emit('update:open', v),
})

const note = ref('')

watch(
  () => [props.open, props.issue?.id] as const,
  ([isOpen]) => {
    if (isOpen) {
      note.value = props.issue?.triageNote ?? ''
    }
  },
)

const title = computed(() =>
  props.mode === 'false_positive' ? t('issue.triageFalsePositiveTitle') : t('issue.triageIgnoreTitle'),
)

const confirmLabel = computed(() =>
  props.mode === 'false_positive' ? t('issue.falsePositive') : t('issue.ignore'),
)

function submit() {
  emit('confirm', note.value.trim())
}
</script>

<template>
  <el-dialog
    v-model="visible"
    :title="title"
    width="500px"
    append-to-body
    destroy-on-close
    class="fz-dialog triage-dialog"
  >
    <div v-if="issue" class="triage-body">
      <div class="fz-group triage-target">
        <div class="triage-rule-row">
          <span class="triage-rule">{{ issue.rule }}</span>
          <el-tag size="small" effect="plain">{{ issue.analyzer }}</el-tag>
        </div>
        <code v-if="issue.file" class="mono triage-loc">
          {{ issue.file }}<template v-if="issue.line">:{{ issue.line }}</template>
        </code>
      </div>

      <p class="triage-desc">{{ t('issue.triageInheritHint') }}</p>

      <div class="triage-field">
        <label class="triage-label" for="triage-note-input">{{ t('issue.triageNoteLabel') }}</label>
        <el-input
          id="triage-note-input"
          v-model="note"
          type="textarea"
          :rows="3"
          maxlength="500"
          show-word-limit
          :placeholder="t('issue.triageNotePlaceholder')"
        />
      </div>
    </div>

    <template #footer>
      <div class="triage-footer">
        <el-button :disabled="submitting" @click="visible = false">{{ t('common.cancel') }}</el-button>
        <el-button type="primary" :loading="submitting" @click="submit">
          {{ confirmLabel }}
        </el-button>
      </div>
    </template>
  </el-dialog>
</template>

<style scoped>
.triage-body {
  display: flex;
  flex-direction: column;
  gap: var(--s-md);
}

.triage-target {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.triage-rule-row {
  display: flex;
  align-items: center;
  gap: var(--s-xs);
  flex-wrap: wrap;
}

.triage-rule {
  font-weight: 600;
  color: var(--text);
}

.triage-loc {
  font-size: 12px;
  color: var(--text-muted);
  word-break: break-all;
}

.triage-desc {
  margin: 0;
  font-size: 13px;
  line-height: 1.55;
  color: var(--text-muted);
}

.triage-field {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.triage-label {
  font-size: 12.5px;
  font-weight: 600;
  color: var(--text);
}

.triage-footer {
  display: flex;
  justify-content: flex-end;
  gap: var(--s-xs);
}
</style>
