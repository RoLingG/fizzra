<script setup lang="ts" generic="T extends string">
// 通用滑块分段切换器：采用 GPU translate3d 弹性平移滑块（与顶栏 ThemeSwitcher 同源动效），
// 自动测量每项宽度并响应语言切换/窗口缩放，支持键盘方向键与 prefers-reduced-motion
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'

export interface SegmentedOption<V extends string = string> {
  value: V
  label: string
  badge?: string | number
  disabled?: boolean
}

const props = withDefaults(
  defineProps<{
    modelValue: T
    options: ReadonlyArray<SegmentedOption<T>>
    ariaLabel?: string
    size?: 'sm' | 'md'
    tone?: 'surface' | 'accent'
    block?: boolean
    disabled?: boolean
  }>(),
  {
    ariaLabel: '',
    size: 'sm',
    tone: 'surface',
    block: false,
    disabled: false,
  },
)

const emit = defineEmits<{
  'update:modelValue': [value: T]
  change: [value: T]
}>()

const { locale } = useI18n()

const trackRef = ref<HTMLElement>()
const btnMap = new Map<string, HTMLButtonElement>()
const thumb = ref({ x: 0, w: 0 })
const ready = ref(false)
let readyRaf = 0
let resizeObserver: ResizeObserver | null = null

function setBtnRef(value: string, el: unknown) {
  if (el instanceof HTMLButtonElement) {
    btnMap.set(value, el)
  } else {
    btnMap.delete(value)
  }
}

function measureThumb() {
  const active = btnMap.get(props.modelValue)
  if (!active) return
  const x = active.offsetLeft
  const w = active.offsetWidth
  if (w <= 0) return
  thumb.value = { x, w }
  if (!ready.value) {
    cancelAnimationFrame(readyRaf)
    readyRaf = requestAnimationFrame(() => {
      ready.value = true
    })
  }
}

const thumbStyle = computed(() => ({
  width: `${thumb.value.w}px`,
  transform: `translate3d(${thumb.value.x}px, 0, 0)`,
  opacity: thumb.value.w > 0 ? 1 : 0,
}))

function select(value: T, itemDisabled?: boolean) {
  if (props.disabled || itemDisabled || value === props.modelValue) return
  emit('update:modelValue', value)
  emit('change', value)
}

function onKeydown(event: KeyboardEvent) {
  if (props.disabled) return
  if (event.key !== 'ArrowRight' && event.key !== 'ArrowLeft') return
  const enabled = props.options.filter((o) => !o.disabled)
  if (enabled.length < 2) return
  event.preventDefault()
  const idx = enabled.findIndex((o) => o.value === props.modelValue)
  const step = event.key === 'ArrowRight' ? 1 : -1
  const next = enabled[(idx + step + enabled.length) % enabled.length]
  if (next) {
    select(next.value)
    btnMap.get(next.value)?.focus()
  }
}

watch(
  [() => props.modelValue, () => props.options, locale],
  () => void nextTick(measureThumb),
  { flush: 'post' },
)

onMounted(() => {
  void nextTick(measureThumb)
  if (typeof ResizeObserver !== 'undefined' && trackRef.value) {
    resizeObserver = new ResizeObserver(() => measureThumb())
    resizeObserver.observe(trackRef.value)
  }
})

onBeforeUnmount(() => {
  cancelAnimationFrame(readyRaf)
  resizeObserver?.disconnect()
  resizeObserver = null
})
</script>

<template>
  <div
    ref="trackRef"
    class="fz-seg-track"
    :class="[`is-${size}`, `tone-${tone}`, { 'is-block': block, 'is-ready': ready, 'is-disabled': disabled }]"
    role="radiogroup"
    :aria-label="ariaLabel || undefined"
    @keydown="onKeydown"
  >
    <span class="fz-seg-thumb" :style="thumbStyle" aria-hidden="true" />
    <button
      v-for="opt in options"
      :key="opt.value"
      :ref="(el) => setBtnRef(opt.value, el)"
      type="button"
      role="radio"
      class="fz-seg-option"
      :class="{ active: modelValue === opt.value }"
      :aria-checked="modelValue === opt.value"
      :tabindex="modelValue === opt.value ? 0 : -1"
      :disabled="disabled || opt.disabled"
      @click="select(opt.value, opt.disabled)"
    >
      <span>{{ opt.label }}</span>
      <span v-if="opt.badge !== undefined && opt.badge !== ''" class="fz-seg-badge">
        {{ opt.badge }}
      </span>
    </button>
  </div>
</template>

<style scoped>
.fz-seg-track {
  --track-pad: 2px;
  position: relative;
  display: inline-flex;
  align-items: center;
  padding: var(--track-pad);
  border-radius: var(--r-sm);
  background: var(--surface-card);
  border: 1px solid var(--border);
  gap: 2px;
  user-select: none;
  isolation: isolate;
}

.fz-seg-track.is-md {
  --track-pad: 3px;
  border-radius: var(--r-md);
  background: var(--bg-sunken);
}

.fz-seg-track.is-block {
  display: flex;
  width: 100%;
  height: 32px;
  box-sizing: border-box;
  border-radius: var(--r-md);
  background: var(--surface-card);
}

.fz-seg-track.is-block .fz-seg-thumb {
  border-radius: calc(var(--r-md) - var(--track-pad));
}

.fz-seg-track.is-block .fz-seg-option {
  flex: 1 1 0;
  height: 100%;
  padding: 0 10px;
  border-radius: calc(var(--r-md) - var(--track-pad));
  font-size: 13px;
}

.fz-seg-track.tone-accent {
  border-radius: var(--r-pill);
  background: var(--bg-sunken);
}

.fz-seg-track.is-disabled {
  opacity: 0.6;
}

.fz-seg-thumb {
  position: absolute;
  top: var(--track-pad);
  bottom: var(--track-pad);
  left: 0;
  border-radius: calc(var(--r-sm) - 2px);
  background: var(--surface);
  box-shadow: var(--shadow-sm);
  pointer-events: none;
  z-index: 0;
  will-change: transform, width;
}

.fz-seg-track.is-md .fz-seg-thumb {
  border-radius: calc(var(--r-md) - 3px);
}

.fz-seg-track.tone-accent .fz-seg-thumb {
  border-radius: var(--r-pill);
  background: var(--accent);
  box-shadow: var(--shadow-sm);
}

.fz-seg-track.is-ready .fz-seg-thumb {
  transition:
    transform 0.28s cubic-bezier(0.34, 1.24, 0.64, 1),
    width 0.26s cubic-bezier(0.22, 1, 0.36, 1),
    opacity 0.16s var(--ease-out);
}

.fz-seg-option {
  position: relative;
  z-index: 1;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 6px;
  border: 0;
  background: transparent;
  color: var(--text-muted);
  font-size: 12px;
  font-weight: 500;
  line-height: 1;
  padding: 5px 11px;
  border-radius: calc(var(--r-sm) - 2px);
  cursor: pointer;
  white-space: nowrap;
  transition:
    color 0.2s var(--ease-out),
    transform 0.14s var(--ease-out);
}

.fz-seg-track.is-md .fz-seg-option {
  font-size: 13px;
  padding: 6px 14px;
  border-radius: calc(var(--r-md) - 3px);
}

.fz-seg-track.tone-accent .fz-seg-option {
  padding: 5px 12px;
  border-radius: var(--r-pill);
}

.fz-seg-option:hover:not(.active):not(:disabled) {
  color: var(--text);
}

.fz-seg-option:active:not(:disabled) {
  transform: scale(0.96);
}

.fz-seg-option:focus-visible {
  outline: 2px solid var(--accent);
  outline-offset: -1px;
}

.fz-seg-option:disabled {
  cursor: not-allowed;
}

.fz-seg-option.active {
  color: var(--text);
  font-weight: 600;
}

.fz-seg-track.tone-accent .fz-seg-option.active {
  color: var(--on-accent);
}

.fz-seg-badge {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-width: 17px;
  height: 17px;
  padding: 0 5px;
  border-radius: var(--r-pill);
  font-size: 11px;
  font-weight: 600;
  background: var(--surface-soft);
  color: var(--text-body);
  transition:
    background 0.2s var(--ease-out),
    color 0.2s var(--ease-out);
}

.fz-seg-option.active .fz-seg-badge {
  background: var(--bg-sunken);
  color: var(--text);
}

@media (prefers-reduced-motion: reduce) {
  .fz-seg-track.is-ready .fz-seg-thumb,
  .fz-seg-option,
  .fz-seg-badge {
    transition: none;
  }
}
</style>
