import { describe, expect, it } from 'vitest'
import { isSuspendReason, SUSPEND_REASON_MAX_LENGTH } from './validators'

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
