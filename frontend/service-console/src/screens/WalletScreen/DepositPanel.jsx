import { useState, useCallback } from 'react'
import { useTranslation } from 'react-i18next'
import { depositsApi } from 'src/apis/deposits'
import { useRequest } from 'console-web/hooks/useRequest'
import { Pager } from 'src/components/Pager'
import { fetchAll, paginate } from 'src/utils/fetchAll'
import { DepositTable } from './DepositTables'
import { mergeDeposits } from './depositRows'
import { PAGE_SIZE } from './review'

const fetchDeposits = async () => {
  const [crypto, fiat] = await Promise.all([
    fetchAll(depositsApi.listCrypto, { status: 'all' }),
    fetchAll(depositsApi.listFiat, { status: 'all' }),
  ])
  return mergeDeposits(crypto.list, fiat.list)
}

export const DepositPanel = () => {
  const { t } = useTranslation()
  const [page, setPage] = useState(1)
  const deposits = useRequest(fetchDeposits)
  const { rows, hasNext } = paginate(deposits.data ?? [], page, PAGE_SIZE)

  const { reload } = deposits
  const handleCancelFiat = useCallback(async (row) => {
    if (!window.confirm(t('wallet.cancelFiatDepositConfirm'))) return
    try {
      await depositsApi.cancelFiat(row.id)
      reload()
    } catch {
      // 錯誤由 axios interceptor 統一處理
    }
  }, [t, reload])

  return (
    <>
      <DepositTable rows={rows} loading={deposits.loading} error={deposits.error} onCancelFiat={handleCancelFiat} />
      <Pager page={page} hasNext={hasNext} onChange={setPage} />
    </>
  )
}
