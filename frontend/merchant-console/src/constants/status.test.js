import 'src/i18n'
import i18n from 'src/i18n'
import { IN_PROGRESS_WITHDRAWALS, WITHDRAWAL_STATUS_TONE } from './status'
import { sumUnits } from 'src/utils/money'

const STATUSES = ['reviewing', 'processing', 'completed', 'rejected', 'failed']

describe('提幣狀態集合', () => {
  it('狀態與 tone 對應完整，且不含舊狀態', () => {
    expect(Object.keys(WITHDRAWAL_STATUS_TONE)).toEqual(STATUSES)
  })

  it.each(['zh-TW', 'zh-CN'])('%s 每個狀態都有翻譯，不顯示英文原值', (lng) => {
    for (const status of STATUSES) {
      const label = i18n.t(`profile.record.status.withdraw.${status}`, { lng, defaultValue: '__missing__' })
      expect(label).not.toBe('__missing__')
      expect(label).not.toBe(status)
    }
  })

  it('處理中提幣金額加總審核中與處理中，不含已完成、駁回與失敗', () => {
    const withdrawals = STATUSES.map((status, index) => ({ status, amount: String(10 ** index) }))
    const withdrawing = sumUnits(withdrawals.filter((w) => IN_PROGRESS_WITHDRAWALS.includes(w.status)).map((w) => w.amount))
    expect(withdrawing).toBe(sumUnits(['1', '10']))
  })
})
