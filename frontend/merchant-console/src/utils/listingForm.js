import { parseAmount, toUnits } from './money'

// 需求規定的單筆最低下限；系統設定另訂的上下限由後端檢查並回傳原因
const MIN_ORDER_FLOOR = toUnits('500')

// 回傳 i18n key，無錯誤時回傳空字串
export const listingTermsError = ({ price, min, max }) => {
  const priceUnits = parseAmount(price)
  const minUnits = parseAmount(min)
  const maxUnits = parseAmount(max)
  if (priceUnits === null || priceUnits <= 0n) return 'listing.error.price'
  if (minUnits === null || maxUnits === null || minUnits <= 0n || minUnits > maxUnits) return 'listing.error.range'
  if (minUnits < MIN_ORDER_FLOOR) return 'listing.error.floor'
  return ''
}
