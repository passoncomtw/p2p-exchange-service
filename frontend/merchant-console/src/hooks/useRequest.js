import { useState, useEffect, useCallback, useRef } from 'react'

// fetcher 需以 useCallback 或模組層函式提供；相依改變時自動重新查詢
export function useRequest(fetcher) {
  const [state, setState] = useState({ data: null, loading: true, error: false })
  const latestRef = useRef(0)

  const reload = useCallback(async () => {
    latestRef.current += 1
    const requestNo = latestRef.current
    setState((prev) => ({ ...prev, loading: true }))
    try {
      const data = await fetcher()
      if (requestNo === latestRef.current) setState({ data, loading: false, error: false })
    } catch {
      if (requestNo === latestRef.current) setState({ data: null, loading: false, error: true })
    }
  }, [fetcher])

  useEffect(() => {
    reload()
  }, [reload])

  return { ...state, reload }
}
