/**
 * 追蹤每一輪推播啟用（setup）。登出時由 logoutSaga 同步作廢進行中的各輪，
 * 不依賴 React 在 isAuthenticated 變為 false 後重新渲染的時機。
 */
let latestRun = 0
let invalidatedThroughRun = 0

/** 開始新一輪推播啟用，回傳該輪序號。 */
export function beginPushSetupRun(): number {
  latestRun += 1
  return latestRun
}

/** 作廢目前為止已開始的各輪；之後才開始的新一輪（重新登入）不受影響。 */
export function invalidatePushSetupRuns(): void {
  invalidatedThroughRun = latestRun
}

export function isPushSetupRunInvalidated(run: number): boolean {
  return run <= invalidatedThroughRun
}

export function isLatestPushSetupRun(run: number): boolean {
  return run === latestRun
}
