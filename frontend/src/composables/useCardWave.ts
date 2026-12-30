/*
 * 卡片海浪悬停动效。
 *
 * 三层深浅不同的灰圆从指针处涌出，第四层以卡片底色收口并留出柔和环缘。
 * 指针在卡片内移动时水波持续跟随，并沿前进方向两侧弧缘剥离少量水泡；
 * 离开卡片后在冷却窗口内再进入任意卡片直接接续进度，超时后重新起浪。
 */

export interface WaveLayer {
  /** 这一层开始扩张前的等待秒数 */
  delay: number
  /** 从开始到铺满所需的秒数 */
  duration: number
  /** 最终旋转角，各层不同，波浪形的边缘才不会对齐 */
  rotate: number
}

export const WAVE_SPECS: WaveLayer[] = [
  { delay: 0, duration: 2.25, rotate: 16 },
  { delay: 0.12, duration: 2.2, rotate: -13 },
  { delay: 0.24, duration: 2.15, rotate: 9 },
  { delay: 0.36, duration: 2.05, rotate: 3 },
]

export const WAVE_LAYERS = WAVE_SPECS.length

/** 外层海浪最终直径与卡片短边的比例系数 */
export const WAVE_DIAMETER = 2.0

/** 顶层卡底色遮罩的最终比例，略小于外层以保留柔和环缘 */
const WAVE_INNER_DIAMETER = 1.92

/** 离开卡片后可无缝续播当前水波进度的冷却窗口（毫秒） */
export const WAVE_GRACE_MS = 1200

const LONGEST_SEC = Math.max(...WAVE_SPECS.map((s) => s.delay + s.duration))
export const WAVE_SHARE_MS = WAVE_GRACE_MS

const WAVE_EASING = 'cubic-bezier(0.16, 0.84, 0.24, 1)'
const BUBBLE_EASING = 'cubic-bezier(0.22, 1, 0.36, 1)'
const BUBBLE_BASE_SIZE = 6
const BUBBLE_POOL_SIZE = 8
const BUBBLE_MIN_SPACING = 16
const BUBBLE_MIN_GAP_MS = 48

/** 估算缓动曲线在进度 t 处的当前比例，用于计算水波当前半径与续播起点 */
function easeOutExpo(t: number): number {
  return t >= 1 ? 1 : 1 - 2 ** (-10 * t)
}

/** 返回第 index 层海浪的最终缩放比例 */
function finalScaleFor(index: number): number {
  return index === WAVE_SPECS.length - 1 ? WAVE_INNER_DIAMETER : WAVE_DIAMETER
}

/** 估算当前时刻最外层海浪的缩放比例 */
function currentOuterScale(now: number): number {
  if (!waterStartedAt) return WAVE_DIAMETER
  const elapsedSec = Math.max(0, (now - waterStartedAt) / 1000)
  const progress = Math.min(1, elapsedSec / WAVE_SPECS[0].duration)
  return 0.03 + (WAVE_DIAMETER - 0.03) * easeOutExpo(progress)
}

interface BubbleSlot {
  el: HTMLElement
  anim: Animation | null
}

interface WaveBox {
  el: HTMLDivElement
  origin: HTMLDivElement
  layers: HTMLSpanElement[]
  bubbles: BubbleSlot[]
  bubbleCursor: number
  runs: Animation[]
  played: boolean
  lastSize: number
  lastX: number
  lastY: number
  lastBubbleX: number
  lastBubbleY: number
  lastBubbleTime: number
  settleTimer: number
}

const boxes = new WeakMap<HTMLElement, WaveBox>()

let waterStartedAt = 0
let waterLeftAt = 0

const reducedMotion =
  typeof window !== 'undefined' && window.matchMedia
    ? window.matchMedia('(prefers-reduced-motion: reduce)')
    : null

/** 读取卡片上已挂载的海浪状态对象 */
export function getWaveBox(card: HTMLElement): WaveBox | undefined {
  return boxes.get(card)
}

/** 更新海浪圆心在卡片内的相对坐标 */
function moveOrigin(box: WaveBox, x: number, y: number): void {
  const rx = Math.round(x * 2) / 2
  const ry = Math.round(y * 2) / 2
  if (rx === box.lastX && ry === box.lastY) return
  box.lastX = rx
  box.lastY = ry
  box.origin.style.transform = `translate3d(${rx}px, ${ry}px, 0)`
}

/** 取消卡片上所有运行中的海浪扩散动画 */
function stopWaveRuns(box: WaveBox): void {
  for (const run of box.runs) {
    try {
      run.cancel()
    } catch {
      // 动画已结束或已回收
    }
  }
  box.runs = []
  if (box.settleTimer) {
    clearTimeout(box.settleTimer)
    box.settleTimer = 0
  }
  for (const layer of box.layers) layer.classList.remove('is-running')
}

/** 预约本轮扩散结束后的收尾：落定四层终态样式并释放动画实例 */
function scheduleSettle(box: WaveBox, waitMs: number): void {
  if (box.settleTimer) clearTimeout(box.settleTimer)
  box.settleTimer = window.setTimeout(() => {
    box.settleTimer = 0
    WAVE_SPECS.forEach((spec, i) => {
      const layer = box.layers[i]
      layer.style.transform = `scale(${finalScaleFor(i)}) rotate(${spec.rotate}deg)`
      layer.style.opacity = '1'
      layer.classList.remove('is-running')
    })
    for (const run of box.runs) {
      try {
        run.cancel()
      } catch {
        // 动画已结束
      }
    }
    box.runs = []
  }, waitMs)
}

/** 停止动画并隐藏四层海浪 */
function hide(box: WaveBox): void {
  stopWaveRuns(box)
  box.origin.classList.remove('is-running')
  for (const layer of box.layers) {
    layer.style.visibility = 'hidden'
    layer.style.opacity = '0'
    layer.style.transform = ''
  }
}

/** 从固定对象池中轮转取出下一个气泡槽位 */
function nextBubbleSlot(box: WaveBox): BubbleSlot {
  const slot = box.bubbles[box.bubbleCursor]
  box.bubbleCursor = (box.bubbleCursor + 1) % box.bubbles.length
  if (slot.anim) {
    try {
      slot.anim.cancel()
    } catch {
      // 动画已结束
    }
    slot.anim = null
  }
  return slot
}

/** 在当前水波可见弧缘的前进肩部采样一个落点，超出卡片边界时返回 null */
function pickBowRimPoint(
  ox: number,
  oy: number,
  radius: number,
  rectW: number,
  rectH: number,
  moveAngle: number,
): { x: number; y: number; angle: number } | null {
  const pad = 8
  for (let attempt = 0; attempt < 14; attempt++) {
    let angle: number
    if (attempt < 8) {
      const side = Math.random() < 0.5 ? 1 : -1
      angle = moveAngle + side * (0.45 + Math.random() * 1.15)
    } else {
      angle = Math.random() * Math.PI * 2
    }
    const r = radius * (0.95 + Math.random() * 0.06)
    const px = ox + Math.cos(angle) * r
    const py = oy + Math.sin(angle) * r
    if (px >= pad && px <= rectW - pad && py >= pad && py <= rectH - pad) {
      return { x: px, y: py, angle }
    }
  }
  return null
}

/** 按位移与时间节流在弧缘发射一颗切向滑离水泡 */
function maybeSpawnRimBubble(
  box: WaveBox,
  x: number,
  y: number,
  rect: DOMRect,
): void {
  const dx = x - box.lastBubbleX
  const dy = y - box.lastBubbleY
  const dist = Math.hypot(dx, dy)
  const now = performance.now()
  if (dist < BUBBLE_MIN_SPACING || now - box.lastBubbleTime < BUBBLE_MIN_GAP_MS) return

  const radius = box.lastSize * 0.5 * currentOuterScale(now)
  if (radius < 18) return

  const moveAngle = Math.atan2(dy, dx)
  const hit = pickBowRimPoint(x, y, radius, rect.width, rect.height, moveAngle)
  if (!hit) return

  box.lastBubbleX = x
  box.lastBubbleY = y
  box.lastBubbleTime = now

  const slot = nextBubbleSlot(box)
  const el = slot.el
  if (typeof el.animate !== 'function') return

  const hollow = Math.random() < 0.72
  const size = hollow ? 3.8 + Math.random() * 2.5 : 2.4 + Math.random() * 1.4
  const scaleRatio = size / BUBBLE_BASE_SIZE
  el.className = hollow ? 'b-hollow' : 'b-dot'

  const invDist = dist > 0.01 ? 1 / dist : 0
  const backX = -dx * invDist
  const backY = -dy * invDist
  const outX = Math.cos(hit.angle)
  const outY = Math.sin(hit.angle)
  const boost = Math.min(1.6, Math.max(0.7, dist / 28))

  const sx = hit.x - BUBBLE_BASE_SIZE / 2
  const sy = hit.y - BUBBLE_BASE_SIZE / 2
  const driftX = backX * (16 + Math.random() * 14) * boost + outX * (6 + Math.random() * 6)
  const driftY = backY * (14 + Math.random() * 12) * boost + outY * (5 + Math.random() * 5) - 6

  slot.anim = el.animate(
    [
      {
        transform: `translate3d(${sx}px, ${sy}px, 0) scale(${(0.35 * scaleRatio).toFixed(3)})`,
        opacity: 0,
      },
      {
        transform: `translate3d(${sx + driftX * 0.32}px, ${sy + driftY * 0.32}px, 0) scale(${(1.05 * scaleRatio).toFixed(3)})`,
        opacity: hollow ? 0.88 : 0.65,
        offset: 0.22,
      },
      {
        transform: `translate3d(${sx + driftX}px, ${sy + driftY}px, 0) scale(${(0.55 * scaleRatio).toFixed(3)})`,
        opacity: 0,
      },
    ],
    {
      duration: 620 + Math.random() * 240,
      easing: BUBBLE_EASING,
      fill: 'none',
    },
  )
}

/** 给卡片挂载四层海浪与池化气泡容器，重复调用为空操作 */
export function attachWave(card: HTMLElement): void {
  if (boxes.has(card)) return

  const el = document.createElement('div')
  el.className = 'card-wave'
  el.setAttribute('aria-hidden', 'true')

  const origin = document.createElement('div')
  origin.className = 'card-wave-origin'
  el.appendChild(origin)

  const layers: HTMLSpanElement[] = []
  for (let i = 0; i < WAVE_LAYERS; i++) {
    const span = document.createElement('span')
    origin.appendChild(span)
    layers.push(span)
  }

  const bubbleLayer = document.createElement('div')
  bubbleLayer.className = 'card-wave-bubbles'
  const bubbles: BubbleSlot[] = []
  for (let i = 0; i < BUBBLE_POOL_SIZE; i++) {
    const item = document.createElement('i')
    bubbleLayer.appendChild(item)
    bubbles.push({ el: item, anim: null })
  }
  el.appendChild(bubbleLayer)
  card.prepend(el)

  boxes.set(card, {
    el,
    origin,
    layers,
    bubbles,
    bubbleCursor: 0,
    runs: [],
    played: false,
    lastSize: 0,
    lastX: Number.NaN,
    lastY: Number.NaN,
    lastBubbleX: 0,
    lastBubbleY: 0,
    lastBubbleTime: 0,
    settleTimer: 0,
  })
}

/** 在指定指针位置播放或续接卡片海浪 */
export function playWave(
  card: HTMLElement,
  event: { clientX: number; clientY: number },
  knownRect?: DOMRect,
): void {
  const box = boxes.get(card)
  if (!box || reducedMotion?.matches) return
  if (box.played) return

  const rect = knownRect ?? card.getBoundingClientRect()
  if (rect.width < 80 || rect.height < 80) return
  box.played = true

  const x = event.clientX - rect.left
  const y = event.clientY - rect.top
  const shortSide = Math.round(Math.min(rect.width, rect.height))

  if (shortSide !== box.lastSize) {
    const sizePx = `${shortSide}px`
    const halfPx = `${-shortSide / 2}px`
    for (const layer of box.layers) {
      layer.style.width = sizePx
      layer.style.height = sizePx
      layer.style.marginLeft = halfPx
      layer.style.marginTop = halfPx
    }
    box.lastSize = shortSide
  }

  const now = performance.now()
  box.lastBubbleX = x
  box.lastBubbleY = y
  box.lastBubbleTime = now
  moveOrigin(box, x, y)

  const withinGrace =
    waterStartedAt > 0 && (waterLeftAt === 0 || now - waterLeftAt <= WAVE_GRACE_MS)
  if (!withinGrace) waterStartedAt = now
  waterLeftAt = 0

  const skippedSec = Math.max(0, (now - waterStartedAt) / 1000)
  stopWaveRuns(box)
  box.origin.classList.add('is-running')

  if (skippedSec >= LONGEST_SEC) {
    WAVE_SPECS.forEach((spec, i) => {
      const layer = box.layers[i]
      layer.style.visibility = 'visible'
      layer.style.transform = `scale(${finalScaleFor(i)}) rotate(${spec.rotate}deg)`
      layer.style.opacity = '1'
    })
    return
  }

  for (const layer of box.layers) layer.classList.add('is-running')

  let maxRemainingMs = 0

  WAVE_SPECS.forEach((spec, i) => {
    const layer = box.layers[i]
    const targetScale = finalScaleFor(i)
    layer.style.visibility = 'visible'

    const local = skippedSec - spec.delay
    if (local >= spec.duration) {
      layer.style.transform = `scale(${targetScale}) rotate(${spec.rotate}deg)`
      layer.style.opacity = '1'
      layer.classList.remove('is-running')
      return
    }

    const from =
      local > 0 ? 0.03 + (targetScale - 0.03) * easeOutExpo(local / spec.duration) : 0.03
    const durationMs = Math.max(16, (spec.duration - Math.max(0, local)) * 1000)
    const delayMs = Math.max(0, (spec.delay - skippedSec) * 1000)
    const endMs = delayMs + durationMs
    if (endMs > maxRemainingMs) maxRemainingMs = endMs

    if (typeof layer.animate === 'function') {
      const startOpacity = local > 0.15 ? 1 : 0
      const keyframes: Keyframe[] =
        startOpacity === 1
          ? [
              { transform: `scale(${from}) rotate(0deg)`, opacity: 1 },
              { transform: `scale(${targetScale}) rotate(${spec.rotate}deg)`, opacity: 1 },
            ]
          : [
              { transform: `scale(${from}) rotate(0deg)`, opacity: 0 },
              {
                transform: `scale(${from + (targetScale - from) * 0.25}) rotate(${(spec.rotate * 0.15).toFixed(2)}deg)`,
                opacity: 1,
                offset: Math.min(0.2, 200 / durationMs),
              },
              { transform: `scale(${targetScale}) rotate(${spec.rotate}deg)`, opacity: 1 },
            ]
      box.runs.push(
        layer.animate(keyframes, {
          duration: durationMs,
          delay: delayMs,
          easing: WAVE_EASING,
          fill: 'both',
        }),
      )
    } else {
      layer.style.transform = `scale(${targetScale}) rotate(${spec.rotate}deg)`
      layer.style.opacity = '1'
    }
  })

  if (maxRemainingMs > 0) {
    scheduleSettle(box, maxRemainingMs + 140)
  } else {
    for (const layer of box.layers) layer.classList.remove('is-running')
  }
}

/** 指针离开卡片时重置播放标记并隐藏海浪 */
export function settleWave(card: HTMLElement): void {
  const box = boxes.get(card)
  if (!box) return
  box.played = false
  hide(box)
}

/** 指针进入卡片时触发海浪 */
export function onWaveEnter(card: HTMLElement, event: PointerEvent): void {
  playWave(card, event)
}

/** 指针离开卡片时收起海浪 */
export function onWaveLeave(card: HTMLElement): void {
  settleWave(card)
}

export const CARD_SELECTOR = '.card:not(.no-card-wave)'

const attached = new WeakSet<HTMLElement>()

/** 确保目标卡片已挂载海浪容器 */
export function ensureWave(card: HTMLElement, knownRect?: DOMRect): void {
  if (attached.has(card)) return

  const rect = knownRect ?? card.getBoundingClientRect()
  if (rect.width < 80 || rect.height < 80) return

  attached.add(card)
  card.classList.add('card-wave-host')
  attachWave(card)
}

let installed = false
let hoveredCard: HTMLElement | null = null
let hoveredRect: DOMRect | null = null
let originFrame = 0
let pendingOrigin: { card: HTMLElement; clientX: number; clientY: number } | null = null

/** 取消已排队的圆心跟随帧回调 */
function cancelOriginFrame(): void {
  if (originFrame) {
    cancelAnimationFrame(originFrame)
    originFrame = 0
  }
  pendingOrigin = null
}

/** 安装全局卡片海浪事件委托 */
export function installCardWaves(): void {
  if (installed || typeof document === 'undefined') return
  installed = true

  const invalidateRect = (): void => {
    hoveredRect = null
  }
  window.addEventListener('scroll', invalidateRect, { passive: true, capture: true })
  window.addEventListener('resize', invalidateRect, { passive: true })

  document.addEventListener(
    'pointerover',
    (event) => {
      const target = event.target as Element | null
      const card = target?.closest?.(CARD_SELECTOR) as HTMLElement | null
      if (!card) return
      if (card.contains(event.relatedTarget as Node | null)) return

      const rect = card.getBoundingClientRect()
      ensureWave(card, rect)
      hoveredCard = card
      hoveredRect = rect
      playWave(card, event, rect)
    },
    { passive: true },
  )

  document.addEventListener(
    'pointerout',
    (event) => {
      const target = event.target as Element | null
      const card = target?.closest?.(CARD_SELECTOR) as HTMLElement | null
      if (!card || !attached.has(card)) return
      if (card.contains(event.relatedTarget as Node | null)) return
      if (hoveredCard === card) {
        hoveredCard = null
        hoveredRect = null
        cancelOriginFrame()
        waterLeftAt = performance.now()
      }
      settleWave(card)
    },
    { passive: true },
  )

  document.addEventListener(
    'pointermove',
    (event) => {
      const card = hoveredCard
      if (!card) return
      if (!card.isConnected) {
        hoveredCard = null
        hoveredRect = null
        cancelOriginFrame()
        waterLeftAt = performance.now()
        return
      }
      const box = boxes.get(card)
      if (!box || reducedMotion?.matches) return

      pendingOrigin = { card, clientX: event.clientX, clientY: event.clientY }
      if (originFrame) return
      originFrame = requestAnimationFrame(() => {
        originFrame = 0
        const next = pendingOrigin
        pendingOrigin = null
        if (!next || next.card !== hoveredCard) return
        const currentBox = boxes.get(next.card)
        if (!currentBox) return

        if (!hoveredRect) {
          hoveredRect = next.card.getBoundingClientRect()
        }
        const rect = hoveredRect
        const x = next.clientX - rect.left
        const y = next.clientY - rect.top
        moveOrigin(currentBox, x, y)
        maybeSpawnRimBubble(currentBox, x, y, rect)
      })
    },
    { passive: true },
  )
}
