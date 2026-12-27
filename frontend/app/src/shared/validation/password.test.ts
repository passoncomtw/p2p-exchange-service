import { expect, test } from 'vitest';
import { isValidPassword } from './password';

test.each([
  { label: '7 碼', password: 'abc1234', valid: false },
  { label: '8 碼', password: 'abcd1234', valid: true },
  { label: '72 bytes', password: `a1${'b'.repeat(70)}`, valid: true },
  { label: '72 bytes（含中文）', password: `a1${'密'.repeat(23)}b`, valid: true },
  { label: '73 bytes（含中文）', password: `a1${'密'.repeat(23)}bb`, valid: false },
  { label: '8 個字元（含 6 個 emoji）', password: `a1${'😀'.repeat(6)}`, valid: true },
  { label: '只有英文', password: 'abcdefgh', valid: false },
  { label: '只有數字', password: '12345678', valid: false },
  { label: '含換行', password: 'abcd\n1234', valid: false },
])('V05 註冊密碼規則：$label', ({ password, valid }) => {
  expect(isValidPassword(password)).toBe(valid);
});

test.each([
  { label: '73 bytes', password: `a1${'b'.repeat(71)}` },
  { label: '5 個字元（含 3 個 emoji）', password: 'a1😀😀😀' },
])('V06 後端會拒絕的密碼由 App 先擋下：$label（N7）', ({ password }) => {
  expect(isValidPassword(password)).toBe(false);
});
