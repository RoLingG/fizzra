<script setup lang="ts">
// 通用圆圈问号提示徽标：将次要说明收敛进悬停气泡，并根据文案长度自适应气泡最大宽度
import { computed } from 'vue'

const props = defineProps<{
  content: string
  placement?: 'top' | 'bottom' | 'left' | 'right'
}>()

// 按文案字符量分档设置气泡宽度，避免较长说明被窄气泡挤成竖长多行
const popperClass = computed(() => {
  const len = props.content.trim().length
  if (len > 95) return 'settings-help-popper help-popper-lg'
  if (len > 45) return 'settings-help-popper help-popper-md'
  return 'settings-help-popper help-popper-sm'
})
</script>

<template>
  <el-tooltip
    v-if="content"
    :content="content"
    :placement="placement ?? 'top'"
    :popper-class="popperClass"
  >
    <button
      type="button"
      class="fz-help-dot"
      :aria-label="content"
      @click.prevent
    >
      ?
    </button>
  </el-tooltip>
</template>

<style scoped>
.fz-help-dot {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex: none;
  width: 16px;
  height: 16px;
  padding: 0;
  border-radius: 50%;
  border: 1px solid var(--line-strong);
  background: var(--surface);
  color: var(--text-muted);
  font-size: 11px;
  font-weight: 600;
  line-height: 1;
  cursor: help;
  vertical-align: middle;
  transition:
    border-color 0.15s var(--ease-out),
    color 0.15s var(--ease-out),
    background 0.15s var(--ease-out);
}

.fz-help-dot:hover,
.fz-help-dot:focus-visible {
  border-color: var(--text);
  color: var(--text);
  background: var(--bg-sunken);
  outline: none;
}
</style>
