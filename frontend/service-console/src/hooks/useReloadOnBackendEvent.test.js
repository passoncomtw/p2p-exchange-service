import { renderHook } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { BACKEND_EVENT } from 'src/constants/events'
import { useBackendWebSocket } from 'src/hooks/useBackendWebSocket'
import { useReloadOnBackendEvent } from './useReloadOnBackendEvent'

vi.mock('src/hooks/useBackendWebSocket', () => ({ useBackendWebSocket: vi.fn() }))

describe('useReloadOnBackendEvent', () => {
  beforeEach(() => vi.mocked(useBackendWebSocket).mockClear())

  it('只有指定類型的事件會重新查詢', () => {
    const reload = vi.fn()
    renderHook(() => useReloadOnBackendEvent(BACKEND_EVENT.kycReviewChanged, reload))
    const [onMessage] = vi.mocked(useBackendWebSocket).mock.calls.at(-1)

    onMessage({ type: BACKEND_EVENT.cryptoWithdrawalChanged })
    expect(reload).not.toHaveBeenCalled()

    onMessage({ type: BACKEND_EVENT.kycReviewChanged })
    expect(reload).toHaveBeenCalledTimes(1)
  })
})
