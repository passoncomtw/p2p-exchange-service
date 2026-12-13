import { useState, useEffect, useCallback, useRef } from 'react'

// fetcher 需以 useCallback 或模組層函式提供；相依改變時自動重新查詢
export function useRequest(fetcher) {
  const [state, setState] = useState({ data: null, loading: true, error: false })
  const latestRef = useRef(0)
  const reloadingRef = useRef(false)
  const refreshingRef = useRef(false)
  // 查詢進行中又要求背景更新時記下，待進行中的查詢結束後補跑一次（進行中的查詢可能早於資料異動送出）
  const pendingRefreshRef = useRef(false)
  const refreshRef = useRef(null)

  const runPendingRefresh = useCallback(() => {
    if (!pendingRefreshRef.current || reloadingRef.current || refreshingRef.current) return
    pendingRefreshRef.current = false
    refreshRef.current?.()
  }, [])

  const reload = useCallback(async () => {
    latestRef.current += 1
    const requestNo = latestRef.current
    reloadingRef.current = true
    setState((prev) => ({ ...prev, loading: true }))
    try {
      const data = await fetcher()
      if (requestNo === latestRef.current) setState({ data, loading: false, error: false })
    } catch {
      if (requestNo === latestRef.current) setState({ data: null, loading: false, error: true })
    }
    if (requestNo === latestRef.current) {
      reloadingRef.current = false
      runPendingRefresh()
    }
  }, [fetcher, runPendingRefresh])

  // 背景更新：不進入 loading，失敗時保留現有資料；fetcher 收到 { silent: true }。
  // 前景查詢或上一次背景更新尚未完成時不重複送出，改為結束後補跑一次
  const refresh = useCallback(async () => {
    if (reloadingRef.current || refreshingRef.current) {
      pendingRefreshRef.current = true
      return
    }
    refreshingRef.current = true
    latestRef.current += 1
    const requestNo = latestRef.current
    try {
      const data = await fetcher({ silent: true })
      if (requestNo === latestRef.current) setState({ data, loading: false, error: false })
    } catch {
      // 下一次背景更新或前景查詢會再試
    } finally {
      refreshingRef.current = false
      runPendingRefresh()
    }
  }, [fetcher, runPendingRefresh])

  useEffect(() => {
    refreshRef.current = refresh
  }, [refresh])

  useEffect(() => {
    reload()
  }, [reload])

  return { ...state, reload, refresh }
}
