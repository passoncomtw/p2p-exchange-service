import assert from 'node:assert/strict';
import { test } from 'node:test';
import { maskPhone, normalizePhone } from './phone.ts';

test('maskPhone 遮蔽中間三碼', () => {
  assert.equal(maskPhone('0912345678'), '0912***678');
});

test('maskPhone 對已遮蔽的號碼維持原樣', () => {
  assert.equal(maskPhone('0912***678'), '0912***678');
});

test('normalizePhone 接受 09、+886、886 與含分隔符號的格式', () => {
  assert.equal(normalizePhone('0912345678'), '0912345678');
  assert.equal(normalizePhone('+886912345678'), '0912345678');
  assert.equal(normalizePhone('886912345678'), '0912345678');
  assert.equal(normalizePhone('0912-345-678'), '0912345678');
  assert.equal(normalizePhone(' 0912 345 678 '), '0912345678');
});

test('normalizePhone 拒絕非手機格式', () => {
  assert.equal(normalizePhone('0212345678'), null);
  assert.equal(normalizePhone('091234567'), null);
  assert.equal(normalizePhone('0912***678'), null);
  assert.equal(normalizePhone(''), null);
});
