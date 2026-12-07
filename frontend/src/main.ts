import { createApp } from 'vue'
import { createPinia } from 'pinia'

// 顺序不能换：tokens → Element Plus 组件样式 → 自己的覆盖，靠级联让 main.css 不用 !important 也能改库样式
import '@/styles/tokens.css'
import { installElementPlus } from '@/plugins/elementPlus'
import '@/styles/main.css'

import App from './App.vue'
import router from './router'
import { i18n } from './locales'
import { installCardWaves } from './composables/useCardWave'
import { installSodaFill } from './composables/useSodaFill'
import { reveal } from './directives/reveal'

const app = createApp(App)

app.use(createPinia())
app.use(i18n)
app.use(router)
installElementPlus(app)

// 卡片海浪：指针进入 .card 时从指针处涌出三层灰浪 + 一层卡底色，见 useCardWave.ts
installCardWaves()

// 主按钮的碳酸汽水填充，液面推进、气泡翻涌、离开时退潮，见 useSodaFill.ts
installSodaFill()

// 滚动渐现：元素首次进入视口时淡入到位
app.directive('reveal', reveal)

app.mount('#app')
