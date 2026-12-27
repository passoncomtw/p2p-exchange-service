import { describe, expect, test } from 'vitest';
import { maskPhone, normalizePhone } from './phone';

describe('normalizePhone', () => {
  test.each([
    '0912345678',
    '912345678',
    '886912345678',
    '+886912345678',
    ' 0912 345 678 ',
    '0912\u3000345\u3000678',
    '0912-345-678',
  ])('V01 正規化為 09 開頭：「%s」', (input) => {
    expect(normalizePhone(input)).toBe('0912345678');
  });

  test.each([
    { label: '9 碼', input: '091234567' },
    { label: '11 碼', input: '09123456789' },
    { label: '08 開頭', input: '0812345678' },
    { label: '+886 後多一個 0', input: '+8860912345678' },
    { label: '+ 後缺國碼', input: '+0912345678' },
    { label: '全形數字', input: '０９１２３４５６７８' },
    { label: '含英文', input: '09123A5678' },
    { label: '空字串', input: '' },
  ])('V02 拒絕非手機格式：$label', ({ input }) => {
    expect(normalizePhone(input)).toBeNull();
  });

  test.each(['0212345678', '0912***678'])('拒絕市話與已遮蔽的號碼：%s', (input) => {
    expect(normalizePhone(input)).toBeNull();
  });
});

describe('maskPhone', () => {
  test.each(['0912345678', '0912***678'])('V03 遮蔽中間三碼且不重複遮蔽：%s', (input) => {
    expect(maskPhone(input)).toBe('0912***678');
  });

  test('8 字元的帳號名仍露出頭尾', () => {
    expect(maskPhone('abcdefgh')).toBe('abcd***fgh');
  });

  test.each(['a', 'ab', 'abcdefg'])('V04 短帳號名不露出完整內容：%s（N6）', (account) => {
    expect(maskPhone(account).replace('***', '')).not.toContain(account);
  });
});
