import { describe, expect, test } from 'vitest';
import { formatTwd, formatUsdt, isPositive, maxOrderTwd, minOrderTwd, twdToUsdt } from './decimal';

describe('decimal', () => {
  test.each([
    { value: '0', positive: false },
    { value: '-1', positive: false },
    { value: '0.000000000000000001', positive: true },
    { value: '0.0000000000000000001', positive: false },
  ])('V07 isPositive 捨去小於 18 位的部分：$value', ({ value, positive }) => {
    expect(isPositive(value)).toBe(positive);
  });

  test.each([
    { value: '0.009', text: '0.00' },
    { value: '999999999999.999', text: '999,999,999,999.99' },
    { value: '', text: '0.00' },
    { value: 'abc', text: '0.00' },
    { value: '.5', text: '0.00' },
  ])('V08 formatUsdt 捨去到 2 位，無效字串顯示 0.00：「$value」', ({ value, text }) => {
    expect(formatUsdt(value)).toBe(text);
  });

  test('V09 formatUsdt 的微小負數顯示 -0.00', () => {
    expect(formatUsdt('-0.001')).toBe('-0.00');
  });

  test.each([
    { value: '0', text: '0' },
    { value: '100', text: '100' },
    { value: '1000.50', text: '1,000.5' },
    { value: '0.001', text: '0' },
  ])('V10 formatTwd 移除多餘的 0：$value', ({ value, text }) => {
    expect(formatTwd(value)).toBe(text);
  });

  test.each([
    { price: '0', usdt: '0' },
    { price: '-1', usdt: '0' },
    { price: '32.5', usdt: '3.076923076923076923' },
  ])('V11 twdToUsdt 100 元、單價 $price', ({ price, usdt }) => {
    expect(twdToUsdt('100', price)).toBe(usdt);
  });

  test.each([
    { label: '受剩餘數量限制', remaining: '10', max: '5000', expected: 325 },
    { label: '沒有剩餘數量', remaining: '0', max: '5000', expected: 0 },
    { label: '受單筆上限限制並捨去小數', remaining: '1000', max: '5000.9', expected: 5000 },
  ])('V12 maxOrderTwd $label', ({ remaining, max, expected }) => {
    expect(maxOrderTwd(remaining, '32.5', max)).toBe(expected);
  });

  test.each([
    { min: '0', expected: 0 },
    { min: '100', expected: 100 },
    { min: '100.01', expected: 101 },
  ])('V12 minOrderTwd 無條件進位：$min', ({ min, expected }) => {
    expect(minOrderTwd(min)).toBe(expected);
  });
});
