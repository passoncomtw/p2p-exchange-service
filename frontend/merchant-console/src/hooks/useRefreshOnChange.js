import { useEffect, useRef } from 'react'

// version 改變時以 refresh 背景重讀；掛載時與 refresh 本身更換時不動作
export function useRefreshOnChange(version, refresh) {
  const seen = useRef(version)

  useEffect(() => {
    if (seen.current === version) return
    seen.current = version
    refresh()
  }, [version, refresh])
}
