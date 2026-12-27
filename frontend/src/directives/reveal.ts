/*
 * `v-reveal`：滚动渐现指令。
 *
 * 元素进入视口时淡入到位；完全离开视口后在屏外无过渡瞬间复位，
 * 并记录离开方向（.is-down），回滚时再顺着滚动方向浮入。
 * 标签页切换等隐藏面板场景可显式调用 restartReveal 重播。
 */
import type { Directive } from 'vue'

const ENTER_OFFSET = '0px 0px -5% 0px'
const MOUNT_VISIBLE_RATIO = 0.95

const REPLAY = new WeakMap<HTMLElement, () => void>()
const ROUND = new WeakMap<HTMLElement, number>()

let enterObserver: IntersectionObserver | null = null
let exitObserver: IntersectionObserver | null = null

const pendingMount = new Set<HTMLElement>()
let mountFrame = 0

/** 批量检测新挂载元素的首屏可见性，合并为单次布局读取 */
function scheduleMountReveal(el: HTMLElement): void {
  pendingMount.add(el)
  if (mountFrame) return
  mountFrame = requestAnimationFrame(() => {
    mountFrame = 0
    if (pendingMount.size === 0) return

    const batch = Array.from(pendingMount)
    pendingMount.clear()

    const limit = window.innerHeight * MOUNT_VISIBLE_RATIO
    const visible: HTMLElement[] = []
    const above: HTMLElement[] = []

    for (const item of batch) {
      if (!item.isConnected || item.classList.contains('revealed')) continue
      const rect = item.getBoundingClientRect()
      if (rect.width === 0 && rect.height === 0) continue
      if (rect.top < limit && rect.bottom > 0) {
        visible.push(item)
      } else if (rect.bottom <= 1) {
        above.push(item)
      }
    }

    for (const item of visible) {
      item.classList.remove('is-down')
      item.classList.add('revealed')
    }
    for (const item of above) {
      item.classList.add('is-down')
    }
  })
}

/** 将元素复位至隐藏态，并在下一帧重新播放入场动效 */
function replayNow(el: HTMLElement): void {
  if (!el.offsetParent) return

  el.classList.remove('revealed', 'is-down')

  const round = (ROUND.get(el) ?? 0) + 1
  ROUND.set(el, round)

  // 强制提交隐藏态，确保下一帧加回 revealed 时能触发真实过渡
  void el.offsetWidth

  requestAnimationFrame(() => {
    if (!el.isConnected || ROUND.get(el) !== round) return
    el.classList.add('revealed')
  })
}

/** 让挂了 v-reveal 的元素重新播放入场，未挂载指令时为空操作 */
export function restartReveal(el: Element | null | undefined): void {
  if (el instanceof HTMLElement) REPLAY.get(el)?.()
}

/** 初始化入场与离场共享观察器：入场带底边距缓冲，离场在完全出屏后复位 */
function ensureObservers(): boolean {
  if (typeof IntersectionObserver === 'undefined') return false
  if (enterObserver && exitObserver) return true

  enterObserver = new IntersectionObserver(
    (entries) => {
      for (const entry of entries) {
        if (!entry.isIntersecting) continue
        const el = entry.target as HTMLElement
        el.classList.remove('is-down')
        el.classList.add('revealed')
      }
    },
    { threshold: 0, rootMargin: ENTER_OFFSET },
  )

  exitObserver = new IntersectionObserver(
    (entries) => {
      for (const entry of entries) {
        if (entry.isIntersecting) continue
        const rect = entry.boundingClientRect
        // 跳过被 v-show 隐藏的元素，避免尺寸为 0 时被误判为从上方离场
        if (rect.width === 0 && rect.height === 0) continue

        const goneAbove = rect.bottom <= 1
        const goneBelow = rect.top >= window.innerHeight - 1
        if (!goneAbove && !goneBelow) continue

        const el = entry.target as HTMLElement
        if (el.classList.contains('revealed')) {
          el.classList.remove('revealed')
        }
        if (el.classList.contains('is-down') !== goneAbove) {
          el.classList.toggle('is-down', goneAbove)
        }
      }
    },
    { threshold: 0, rootMargin: '0px' },
  )

  return true
}

/**
 * 以命令式方式将单个 DOM 节点接入 v-reveal 进出场观察器并返回清理函数
 *
 * 用于第三方组件内部生成的子元素（如 el-tabs 内部的 .el-tabs__header），
 * 使其能随整页滚动一起渐入渐出而不影响外层面板尺寸测量
 */
export function attachReveal(el: HTMLElement): () => void {
  el.classList.add('reveal')

  if (!ensureObservers()) {
    el.classList.add('revealed')
    REPLAY.set(el, () => replayNow(el))
  } else {
    scheduleMountReveal(el)
    enterObserver!.observe(el)
    exitObserver!.observe(el)
    REPLAY.set(el, () => replayNow(el))
  }

  return () => {
    pendingMount.delete(el)
    enterObserver?.unobserve(el)
    exitObserver?.unobserve(el)
    REPLAY.delete(el)
    ROUND.delete(el)
    el.classList.remove('reveal', 'revealed', 'is-down')
  }
}

const DETACH = new WeakMap<HTMLElement, () => void>()

export const reveal: Directive<HTMLElement> = {
  mounted(el) {
    DETACH.set(el, attachReveal(el))
  },

  unmounted(el) {
    DETACH.get(el)?.()
    DETACH.delete(el)
  },
}
