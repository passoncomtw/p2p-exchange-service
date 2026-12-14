import { useCallback } from 'react'
import { merchantsApi } from 'src/apis/merchants'
import { useRequest } from 'console-web/hooks/useRequest'

// 列表端點沒有掛單與鎖定統計，只為目前這一頁的商家逐筆查詳情；查不到的列顯示佔位符號
export const useMerchantStats = (merchants) => {
  const ids = merchants.map((m) => m.id).join(',')
  const fetchStats = useCallback(async () => {
    const targets = ids ? ids.split(',').map(Number) : []
    const details = await Promise.allSettled(targets.map((id) => merchantsApi.detail(id)))
    return Object.fromEntries(targets.map((id, index) => [id, details[index].value?.stats]))
  }, [ids])
  return useRequest(fetchStats)
}
