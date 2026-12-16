import serviceConsoleZhTW from '../../frontend/service-console/src/i18n/locales/zh-TW.js'
import merchantConsoleZhTW from '../../frontend/merchant-console/src/i18n/locales/zh-TW.js'

// 直接讀取後台的翻譯檔，文案調整時測試的選擇器自動跟上
const createTranslator = (resources) => (key, params = {}) => {
  const value = key.split('.').reduce((node, part) => node?.[part], resources)
  if (typeof value !== 'string') throw new Error(`找不到翻譯 key：${key}`)
  return value.replace(/\{\{(\w+)\}\}/g, (_, name) => String(params[name] ?? ''))
}

export const serviceT = createTranslator(serviceConsoleZhTW)
export const merchantT = createTranslator(merchantConsoleZhTW)
