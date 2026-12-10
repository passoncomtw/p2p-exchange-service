import { findPasswordFormError } from 'console-web/utils/password'

const form = (next, overrides = {}) => ({ current: 'current-pass', next, confirm: next, ...overrides })

describe('utils/password findPasswordFormError', () => {
  it.each([
    [form('new-pass-1', { current: '' }), 'currentRequired'],
    [form('short12'), 'tooShort'],
    [form('a'.repeat(73)), 'tooLong'],
    [form('密碼'.repeat(13)), 'tooLong'],
    [form('current-pass'), 'unchanged'],
    [form('new-pass-1', { confirm: 'new-pass-2' }), 'mismatch'],
  ])('%o 回 %s', (values, expected) => {
    expect(findPasswordFormError(values)).toBe(expected)
  })

  it.each(['new-pass', 'a'.repeat(72), '八個中文字元密碼'])('%s 通過', (next) => {
    expect(findPasswordFormError(form(next))).toBeNull()
  })
})
