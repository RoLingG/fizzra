<script setup lang="ts">
// CI 集成模板卡片：支持 GitHub Actions / GitLab CI 与 8 门语言切换，带高度平滑过渡与复制
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'

import { buildCiSnippet, ciLanguages, type CiLanguage, type CiPlatform } from '@/data/ciTemplates'
import HelpTip from '@/components/HelpTip.vue'

const { t } = useI18n()

const ciPlatform = ref<CiPlatform>('github')
const ciLanguage = ref<CiLanguage>('go')

const ciSnippet = computed(() => buildCiSnippet(ciPlatform.value, ciLanguage.value))

// 模板长短随语言与平台变化，在 Transition 切换钩子里对容器高度做平滑插值
const snippetWrap = ref<HTMLElement>()
let startHeight = 0

function onSnippetBeforeLeave() {
  const wrap = snippetWrap.value
  if (!wrap) return
  startHeight = wrap.offsetHeight
  wrap.style.height = `${startHeight}px`
}

function onSnippetEnter(el: Element) {
  const wrap = snippetWrap.value
  if (!wrap) return
  const target = (el as HTMLElement).offsetHeight
  if (!target || target === startHeight) return
  requestAnimationFrame(() => {
    wrap.style.height = `${target}px`
  })
}

function onSnippetAfterEnter() {
  const wrap = snippetWrap.value
  if (wrap) wrap.style.height = ''
}

async function copy(text: string) {
  try {
    await navigator.clipboard.writeText(text)
  } catch {
    // 剪贴板 API 仅在安全上下文可用，失败时静默，值本身仍可见
  }
}
</script>

<template>
  <section class="card panel" v-reveal>
    <div class="panel-head-bar">
      <div class="panel-head-copy">
        <div class="panel-head-title">
          <h2 class="section-title">{{ t('system.ciIntegration') }}</h2>
          <HelpTip :content="t('system.ciHelp')" />
        </div>
        <p class="panel-head-sub">{{ t('system.ciBody') }}</p>
      </div>
    </div>

    <el-tabs v-model="ciPlatform" class="ci-tabs">
      <el-tab-pane label="GitHub Actions" name="github" />
      <el-tab-pane label="GitLab CI" name="gitlab" />
    </el-tabs>

    <div class="ci-controls">
      <el-radio-group v-model="ciLanguage" size="small" class="ci-langs">
        <el-radio-button v-for="lang in ciLanguages" :key="lang" :value="lang">
          {{ t(`system.ciLang_${lang}`) }}
        </el-radio-button>
      </el-radio-group>
      <el-button size="small" text :icon="'CopyDocument'" @click="copy(ciSnippet)">
        {{ t('common.copy') }}
      </el-button>
    </div>

    <div ref="snippetWrap" class="snippet-wrap">
      <Transition
        name="fz-swap"
        mode="out-in"
        @before-leave="onSnippetBeforeLeave"
        @enter="onSnippetEnter"
        @after-enter="onSnippetAfterEnter"
      >
        <pre :key="`${ciPlatform}-${ciLanguage}`" class="mono snippet">{{ ciSnippet }}</pre>
      </Transition>
    </div>
  </section>
</template>

<style scoped>
.panel {
  padding: var(--s-lg);
}

.panel > .section-title {
  margin-bottom: var(--s-sm);
}

.panel > .section-title:has(+ .sub) {
  margin-bottom: var(--s-xs);
}

.sub {
  font-size: 12.5px;
  margin: 0 0 14px;
  line-height: 1.6;
}

.panel > .sub:last-child {
  margin-bottom: 0;
}

.ci-tabs {
  margin-bottom: 4px;
}

.ci-tabs :deep(.el-tabs__header) {
  margin-bottom: 12px;
}

.ci-langs {
  flex-wrap: wrap;
}

.ci-langs :deep(.el-radio-button__inner) {
  width: 72px;
  padding-left: 0;
  padding-right: 0;
  text-align: center;
}

.ci-steps {
  margin: 0 0 14px;
  padding-left: 20px;
  font-size: 12px;
  line-height: 1.8;
  color: var(--text-muted);
}

.ci-steps li::marker {
  color: var(--text-soft);
}

.ci-controls {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 10px;
  margin-bottom: 12px;
}

.ci-controls .el-button {
  margin-left: auto;
}

.snippet-wrap {
  overflow: hidden;
  margin-bottom: 10px;
  transition: height 0.22s cubic-bezier(0.4, 0, 0.2, 1);
}

.snippet {
  margin: 0;
  padding: 13px;
  background: var(--bg);
  border: 1px solid var(--border);
  border-radius: var(--r-md);
  font-size: 12px;
  line-height: 1.6;
  overflow-x: auto;
}
</style>
