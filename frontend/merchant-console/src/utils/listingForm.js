import { parseAmount, toUnits } from './money'

// 設計稿規定的單筆最低下限；後端未檢查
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
