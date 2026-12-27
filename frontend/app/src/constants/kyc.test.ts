import { expect, test } from 'vitest';
import { isValidIdNumber } from './kyc';

test.each([
  { label: '有效', id: 'A123456789', valid: true },
  { label: '小寫', id: 'a123456789', valid: true },
  { label: '檢查碼錯誤', id: 'A123456788', valid: false },
  { label: '第二碼為 3', id: 'A323456789', valid: false },
  { label: '空字串', id: '', valid: false },
])('V13 身分證字號：$label', ({ id, valid }) => {
  expect(isValidIdNumber(id)).toBe(valid);
});
