// 按需注册项目实际用到的 Element Plus 组件、指令、图标与对应样式
import type { App } from 'vue'
import {
  ElBadge,
  ElButton,
  ElCheckbox,
  ElColorPicker,
  ElConfigProvider,
  ElDialog,
  ElDrawer,
  ElDropdown,
  ElDropdownItem,
  ElDropdownMenu,
  ElEmpty,
  ElForm,
  ElFormItem,
  ElIcon,
  ElInput,
  ElInputNumber,
  ElLoading,
  ElOption,
  ElPagination,
  ElRadioButton,
  ElRadioGroup,
  ElResult,
  ElSelect,
  ElSwitch,
  ElTabPane,
  ElTable,
  ElTableColumn,
  ElTabs,
  ElTag,
  ElTooltip,
} from 'element-plus'
import {
  ArrowLeft,
  Check,
  Close,
  CopyDocument,
  Delete,
  Edit,
  Folder,
  Link,
  Monitor,
  Moon,
  MoreFilled,
  Odometer,
  Plus,
  Refresh,
  Search,
  SetUp,
  Setting,
  Sunny,
} from '@element-plus/icons-vue'

import 'element-plus/es/components/badge/style/css'
import 'element-plus/es/components/button/style/css'
import 'element-plus/es/components/checkbox/style/css'
import 'element-plus/es/components/color-picker/style/css'
import 'element-plus/es/components/config-provider/style/css'
import 'element-plus/es/components/dialog/style/css'
import 'element-plus/es/components/drawer/style/css'
import 'element-plus/es/components/dropdown/style/css'
import 'element-plus/es/components/dropdown-item/style/css'
import 'element-plus/es/components/dropdown-menu/style/css'
import 'element-plus/es/components/empty/style/css'
import 'element-plus/es/components/form/style/css'
import 'element-plus/es/components/form-item/style/css'
import 'element-plus/es/components/icon/style/css'
import 'element-plus/es/components/input/style/css'
import 'element-plus/es/components/input-number/style/css'
import 'element-plus/es/components/loading/style/css'
import 'element-plus/es/components/message/style/css'
import 'element-plus/es/components/message-box/style/css'
import 'element-plus/es/components/option/style/css'
import 'element-plus/es/components/pagination/style/css'
import 'element-plus/es/components/radio-button/style/css'
import 'element-plus/es/components/radio-group/style/css'
import 'element-plus/es/components/result/style/css'
import 'element-plus/es/components/select/style/css'
import 'element-plus/es/components/switch/style/css'
import 'element-plus/es/components/tab-pane/style/css'
import 'element-plus/es/components/table/style/css'
import 'element-plus/es/components/table-column/style/css'
import 'element-plus/es/components/tabs/style/css'
import 'element-plus/es/components/tag/style/css'
import 'element-plus/es/components/tooltip/style/css'

const COMPONENTS = [
  ElBadge,
  ElButton,
  ElCheckbox,
  ElColorPicker,
  ElConfigProvider,
  ElDialog,
  ElDrawer,
  ElDropdown,
  ElDropdownItem,
  ElDropdownMenu,
  ElEmpty,
  ElForm,
  ElFormItem,
  ElIcon,
  ElInput,
  ElInputNumber,
  ElOption,
  ElPagination,
  ElRadioButton,
  ElRadioGroup,
  ElResult,
  ElSelect,
  ElSwitch,
  ElTabPane,
  ElTable,
  ElTableColumn,
  ElTabs,
  ElTag,
  ElTooltip,
]

const ICONS = {
  ArrowLeft,
  Check,
  Close,
  CopyDocument,
  Delete,
  Edit,
  Folder,
  Link,
  Monitor,
  Moon,
  MoreFilled,
  Odometer,
  Plus,
  Refresh,
  Search,
  SetUp,
  Setting,
  Sunny,
}

/** 向 Vue 应用实例按需注册已使用的 Element Plus 组件、loading 指令与图标 */
export function installElementPlus(app: App): void {
  for (const component of COMPONENTS) {
    app.use(component)
    // 部分子组件（如 ElRadioGroup、ElRadioButton）的 install 为空操作，需显式按名注册
    if (component.name && !app.component(component.name)) {
      app.component(component.name, component)
    }
  }
  app.use(ElLoading)

  for (const [name, icon] of Object.entries(ICONS)) {
    app.component(name, icon)
  }
}
