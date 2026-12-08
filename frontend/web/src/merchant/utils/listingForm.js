import { parseAmount, toUnits } from './money'

// 設計稿規定的單筆最低下限；後端未檢查
const MIN_ORDER_FLOOR = toUnits('500')

export const listingTermsError = ({ price, min, max }) => {
  const priceUnits = parseAmount(price)
  const minUnits = parseAmount(min)
  const maxUnits = parseAmount(max)
  if (priceUnits === null || priceUnits <= 0n) return '請輸入有效單價'
  if (minUnits === null || maxUnits === null || minUnits <= 0n || minUnits > maxUnits) return '單筆最低須小於或等於單筆最高'
  if (minUnits < MIN_ORDER_FLOOR) return '單筆最低不得低於平台下限 NT$ 500'
  return ''
}
