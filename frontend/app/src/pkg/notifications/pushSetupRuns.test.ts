import { expect, test } from 'vitest';
import {
  beginPushSetupRun,
  invalidatePushSetupRuns,
  isLatestPushSetupRun,
  isPushSetupRunInvalidated,
} from './pushSetupRuns';

test('P01 作廢後該輪失效，但仍是最新一輪', () => {
  const run = beginPushSetupRun();
  expect(isPushSetupRunInvalidated(run)).toBe(false);

  invalidatePushSetupRuns();

  expect(isPushSetupRunInvalidated(run)).toBe(true);
  expect(isLatestPushSetupRun(run)).toBe(true);
});

test('P02 作廢後開始的新一輪有效，前一輪仍失效', () => {
  const first = beginPushSetupRun();
  invalidatePushSetupRuns();

  const second = beginPushSetupRun();

  expect(isPushSetupRunInvalidated(second)).toBe(false);
  expect(isLatestPushSetupRun(second)).toBe(true);
  expect(isPushSetupRunInvalidated(first)).toBe(true);
  expect(isLatestPushSetupRun(first)).toBe(false);
});

test.each([
  { label: '沒有進行中的輪次', invalidations: 1 },
  { label: '連續作廢兩次', invalidations: 2 },
])('P03 $label時作廢不拋錯，之後新的一輪有效', ({ invalidations }) => {
  for (let i = 0; i < invalidations; i += 1) invalidatePushSetupRuns();

  expect(isPushSetupRunInvalidated(beginPushSetupRun())).toBe(false);
});
