import { ref } from 'vue'

const reducedMotionQuery = '(prefers-reduced-motion: reduce)'

/** 读取当前系统是否开启「减少动态效果」 */
function prefersReduced(): boolean {
  if (typeof window === 'undefined' || !window.matchMedia) return false
  return window.matchMedia(reducedMotionQuery).matches
}

/** 响应式的无障碍减动效偏好状态 */
export const reduceMotion = ref(prefersReduced())

if (typeof window !== 'undefined' && window.matchMedia) {
  const mq = window.matchMedia(reducedMotionQuery)
  const sync = () => {
    reduceMotion.value = mq.matches
  }
  if (mq.addEventListener) mq.addEventListener('change', sync)
  else mq.addListener(sync)
}

/** 站点主缓动曲线 */
export const EASE_OUT = [0.22, 1, 0.36, 1] as const
