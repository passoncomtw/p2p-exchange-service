import { describe, expect, it } from 'vitest'
import { isSuspendReason, SUSPEND_REASON_MAX_LENGTH, toSettingsPayload, validateSettings } from './validators'

describe('isSuspendReason', () => {
  it('去除前後空白後須至少 1 字', () => {
    expect(isSuspendReason('')).toBe(false)
    expect(isSuspendReason('  \t ')).toBe(false)
    expect(isSuspendReason(' 交易糾紛 ')).toBe(true)
  })

  it('以字元（非 UTF-16 單位）計算上限', () => {
    expect(isSuspendReason('字'.repeat(SUSPEND_REASON_MAX_LENGTH))).toBe(true)
    expect(isSuspendReason(`  ${'字'.repeat(SUSPEND_REASON_MAX_LENGTH)}  `)).toBe(true)
    expect(isSuspendReason('字'.repeat(SUSPEND_REASON_MAX_LENGTH + 1))).toBe(false)
    // U+20000 在 UTF-16 佔兩個單位，仍算 1 字
    expect(isSuspendReason('\u{20000}'.repeat(SUSPEND_REASON_MAX_LENGTH))).toBe(true)
  })
})

describe('validateSettings', () => {
  const valid = {
    paymentTimeLimitMinutes: '15',
    releaseTimeoutMinutes: '15',
    orderMinFiat: '500',
    orderMaxFiat: '500000',
    maxActiveOrders: '1',
    maxDailyCancellations: '3',
    withdrawFee: '1',
    withdrawNetworkFee: '0.5',
    withdrawAutoApproveThreshold: '100',
    cardDepositMinFiat: '100',
    cardDepositMaxFiat: '50000',
    rateSource: 'binance_fiat_price',
  }

  it('建議值與邊界通過', () => {
    expect(validateSettings(valid)).toEqual({})
    expect(validateSettings({ ...valid, paymentTimeLimitMinutes: '5' })).toEqual({})
    expect(validateSettings({ ...valid, paymentTimeLimitMinutes: '60' })).toEqual({})
    expect(validateSettings({ ...valid, orderMinFiat: '1', orderMaxFiat: '1' })).toEqual({})
    expect(validateSettings({ ...valid, withdrawFee: '0', withdrawNetworkFee: '0', withdrawAutoApproveThreshold: '0.0001' })).toEqual({})
  })

  it('付款時限只接受 5 至 60 的整數', () => {
    expect(validateSettings({ ...valid, paymentTimeLimitMinutes: '4' }).paymentTimeLimitMinutes.rule).toBe('range')
    expect(validateSettings({ ...valid, paymentTimeLimitMinutes: '61' }).paymentTimeLimitMinutes.rule).toBe('range')
    expect(validateSettings({ ...valid, paymentTimeLimitMinutes: '15.5' }).paymentTimeLimitMinutes.rule).toBe('integer')
    expect(validateSettings({ ...valid, paymentTimeLimitMinutes: '' }).paymentTimeLimitMinutes.rule).toBe('required')
  })

  it('金額小數最多 4 位且不可為負', () => {
    expect(validateSettings({ ...valid, withdrawFee: '1.00001' }).withdrawFee.rule).toBe('amount')
    expect(validateSettings({ ...valid, withdrawFee: '-1' }).withdrawFee.rule).toBe('amount')
    expect(validateSettings({ ...valid, orderMinFiat: '0.5' }).orderMinFiat.rule).toBe('range')
  })

  it('上限不可小於下限', () => {
    expect(validateSettings({ ...valid, orderMaxFiat: '499' }).orderMaxFiat.rule).toBe('atLeast')
    expect(validateSettings({ ...valid, cardDepositMaxFiat: '99' }).cardDepositMaxFiat.rule).toBe('atLeast')
  })

  it('匯率來源只接受列舉值', () => {
    expect(validateSettings({ ...valid, rateSource: 'binance_currency' })).toEqual({})
    expect(validateSettings({ ...valid, rateSource: '' }).rateSource.rule).toBe('required')
    expect(validateSettings({ ...valid, rateSource: 'https://example.com' }).rateSource.rule).toBe('required')
  })

  it('送出時次數與分鐘轉為整數、金額維持字串', () => {
    expect(toSettingsPayload({ ...valid, paymentTimeLimitMinutes: ' 20 ' })).toMatchObject({
      paymentTimeLimitMinutes: 20,
      maxActiveOrders: 1,
      orderMinFiat: '500',
      rateSource: 'binance_fiat_price',
    })
  })
})
