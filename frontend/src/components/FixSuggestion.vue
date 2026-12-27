<script setup lang="ts">
/**
 * 修改前后对照。缩进原样保留（white-space: pre），复制按钮只复制 after
 */
import { computed, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { useI18n } from 'vue-i18n'

import type { FixExample } from '@/api/types'

const props = defineProps<{
  fix: FixExample
  /** 紧凑模式隐藏「修改前/修改后」标签 */
  compact?: boolean
  /** 标记来自内置规则的通用教学示例，避免读者误以为是针对当前源码的补丁 */
  isExample?: boolean
}>()

const { t } = useI18n()

const copied = ref(false)

const hasBefore = computed(() => props.fix.before?.trim().length > 0)
const hasAfter = computed(() => props.fix.after?.trim().length > 0)
const hasContent = computed(() => hasBefore.value || hasAfter.value)

async function copyAfter() {
  try {
    await navigator.clipboard.writeText(props.fix.after)
    copied.value = true
    setTimeout(() => (copied.value = false), 1500)
  } catch {
    // 剪贴板 API 需要安全上下文，失败时回退为提示
    ElMessage.info(t('errors.copyFailed'))
  }
}
</script>

<template>
  <div v-if="hasContent" class="fix">
    <div class="fix-head">
      <div class="fix-title-wrap">
        <span class="label">{{ isExample ? t('fix.exampleHeading') : t('fix.heading') }}</span>
        <span v-if="isExample" class="pill example-pill">{{ t('fix.genericTag') }}</span>
      </div>
      <el-button
        v-if="hasAfter"
        text
        size="small"
        :icon="copied ? 'Check' : 'CopyDocument'"
        @click.stop="copyAfter"
      >
        {{ copied ? t('common.copied') : t('common.copy') }}
      </el-button>
    </div>

    <div class="blocks">
      <div v-if="hasBefore" class="block block-before">
        <div v-if="!compact" class="block-label">
          <span class="marker marker-before" aria-hidden="true">−</span>
          <span>{{ t('fix.before') }}</span>
        </div>
        <pre class="code-block">{{ fix.before }}</pre>
      </div>

      <div v-if="hasAfter" class="block block-after">
        <div v-if="!compact" class="block-label">
          <span class="marker marker-after" aria-hidden="true">+</span>
          <span>{{ t('fix.after') }}</span>
        </div>
        <pre class="code-block">{{ fix.after }}</pre>
      </div>
    </div>

    <p v-if="fix.note" class="note">
      {{ fix.note }}
    </p>
  </div>
</template>

<style scoped>
.fix {
  container-type: inline-size;
  display: flex;
  flex-direction: column;
  gap: var(--s-xs);
}

.fix-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--s-sm);
}

.fix-title-wrap {
  display: inline-flex;
  align-items: center;
  gap: 8px;
}

.example-pill {
  font-size: 11px;
  padding: 1px 8px;
  color: var(--text-muted);
}

.blocks {
  display: flex;
  flex-direction: column;
  gap: var(--s-xs);
}

.block {
  border-radius: var(--r-md);
  overflow: hidden;
  border: 1px solid var(--border);
}

/* 沿用差异对比的红绿约定，着色压淡以保证代码可读性 */
.block-before {
  background: var(--sev-error-bg);
  border-color: color-mix(in srgb, var(--sev-error) 30%, transparent);
}

.block-after {
  background: var(--sev-ok-bg);
  border-color: color-mix(in srgb, var(--sev-ok) 30%, transparent);
}

.block-label {
  display: flex;
  align-items: center;
  gap: var(--s-xs);
  padding: 4px var(--s-sm);
  font: var(--t-caption-up);
  letter-spacing: var(--ls-caption-up);
  text-transform: uppercase;
  border-bottom: 1px solid color-mix(in srgb, currentColor 12%, transparent);
}

.block-before .block-label {
  color: var(--sev-error);
}

.block-after .block-label {
  color: var(--sev-ok);
}

.marker {
  font-family: var(--font-mono);
  font-size: 13px;
  line-height: 1;
}

.code-block {
  color: var(--text-body);
  background: transparent;
}

.note {
  margin: 0;
  font: var(--t-body-sm);
  color: var(--text-muted);
  line-height: 1.5;
}

/* 按容器实际宽度决定是否并排：抽屉窄容器内始终上下堆叠保证代码完整可读，宽屏独立页才左右并排 */
@container (min-width: 760px) {
  .blocks {
    flex-direction: row;
    align-items: stretch;
  }
  .blocks > .block {
    flex: 1 1 0;
    min-width: 0;
  }
}
</style>
