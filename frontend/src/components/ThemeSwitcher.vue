<script setup lang="ts">
// 顶栏主题三态切换器：胶囊轨道 + 弹性平移滑块 + 按模式区分的图标微动效
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'

import type { ThemeChoice } from '@/composables/useTheme'

const props = defineProps<{
  modelValue: ThemeChoice
}>()

const emit = defineEmits<{
  'update:modelValue': [value: ThemeChoice]
}>()

const { t } = useI18n()

const options: Array<{ value: ThemeChoice; icon: string; labelKey: string }> = [
  { value: 'light', icon: 'Sunny', labelKey: 'theme.light' },
  { value: 'dark', icon: 'Moon', labelKey: 'theme.dark' },
  { value: 'auto', icon: 'Monitor', labelKey: 'theme.auto' },
]

const activeIndex = computed(() => {
  const idx = options.findIndex((o) => o.value === props.modelValue)
  return idx >= 0 ? idx : 0
})

function select(value: ThemeChoice) {
  if (value === props.modelValue) return
  emit('update:modelValue', value)
}

function onKeydown(event: KeyboardEvent) {
  if (event.key !== 'ArrowRight' && event.key !== 'ArrowLeft') return
  event.preventDefault()
  const step = event.key === 'ArrowRight' ? 1 : -1
  const next = options[(activeIndex.value + step + options.length) % options.length]
  if (next) emit('update:modelValue', next.value)
}
</script>

<template>
  <div
    class="theme-switcher"
    role="radiogroup"
    :aria-label="t('theme.label')"
    :style="{ '--active-index': activeIndex }"
    @keydown="onKeydown"
  >
    <span class="theme-thumb" aria-hidden="true" />
    <el-tooltip
      v-for="option in options"
      :key="option.value"
      placement="bottom"
      :content="t(option.labelKey)"
      :show-after="150"
      :hide-after="0"
      :enterable="false"
    >
      <button
        type="button"
        role="radio"
        class="theme-btn"
        :class="[`is-${option.value}`, { 'is-active': modelValue === option.value }]"
        :aria-checked="modelValue === option.value"
        :aria-label="t(option.labelKey)"
        :tabindex="modelValue === option.value ? 0 : -1"
        @click="select(option.value)"
      >
        <el-icon class="theme-icon" :size="14">
          <component :is="option.icon" />
        </el-icon>
      </button>
    </el-tooltip>
  </div>
</template>

<style scoped>
.theme-switcher {
  --slot-w: 28px;
  --slot-h: 24px;
  --track-pad: 2px;
  position: relative;
  display: inline-grid;
  grid-template-columns: repeat(3, var(--slot-w));
  align-items: center;
  padding: var(--track-pad);
  border-radius: var(--r-pill);
  background: var(--bg-sunken);
  border: 1px solid var(--card-line);
  flex: 0 0 auto;
  user-select: none;
  isolation: isolate;
}

.theme-thumb {
  position: absolute;
  top: var(--track-pad);
  left: var(--track-pad);
  width: var(--slot-w);
  height: var(--slot-h);
  border-radius: var(--r-pill);
  background: var(--accent);
  box-shadow: 0 1px 3px rgba(0, 0, 0, 0.16);
  pointer-events: none;
  z-index: 0;
  transform: translate3d(calc(var(--active-index, 0) * 100%), 0, 0);
  transition: transform 0.28s cubic-bezier(0.34, 1.28, 0.64, 1);
}

.theme-btn {
  position: relative;
  z-index: 1;
  width: var(--slot-w);
  height: var(--slot-h);
  padding: 0;
  border: 0;
  border-radius: var(--r-pill);
  background: transparent;
  color: var(--text-muted);
  display: inline-flex;
  align-items: center;
  justify-content: center;
  cursor: pointer;
  transition:
    color 0.2s var(--ease-out),
    transform 0.14s var(--ease-out);
}

.theme-btn:hover:not(.is-active) {
  color: var(--text);
}

.theme-btn:active {
  transform: scale(0.9);
}

.theme-btn:focus-visible {
  outline: 2px solid var(--accent);
  outline-offset: 1px;
}

.theme-btn.is-active {
  color: var(--on-accent);
}

.theme-icon {
  display: inline-flex;
}

.theme-btn.is-active.is-light .theme-icon {
  animation: theme-sun-pop 0.38s var(--ease-out);
}

.theme-btn.is-active.is-dark .theme-icon {
  animation: theme-moon-tilt 0.36s var(--ease-out);
}

.theme-btn.is-active.is-auto .theme-icon {
  animation: theme-auto-pop 0.3s var(--ease-out);
}

@keyframes theme-sun-pop {
  0% {
    transform: rotate(-38deg) scale(0.82);
  }
  55% {
    transform: rotate(10deg) scale(1.12);
  }
  100% {
    transform: rotate(0deg) scale(1);
  }
}

@keyframes theme-moon-tilt {
  0% {
    transform: rotate(26deg) scale(0.84);
  }
  55% {
    transform: rotate(-10deg) scale(1.1);
  }
  100% {
    transform: rotate(0deg) scale(1);
  }
}

@keyframes theme-auto-pop {
  0% {
    transform: scale(0.82);
  }
  55% {
    transform: scale(1.1);
  }
  100% {
    transform: scale(1);
  }
}

@media (prefers-reduced-motion: reduce) {
  .theme-thumb,
  .theme-btn {
    transition: none;
  }
  .theme-btn.is-active .theme-icon {
    animation: none;
  }
}
</style>
