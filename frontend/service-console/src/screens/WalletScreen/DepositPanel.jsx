import { useState } from 'react'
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

// 充值列表（唯讀）
export const DepositPanel = () => {
  const [page, setPage] = useState(1)
  const deposits = useRequest(fetchDeposits)
  const { rows, hasNext } = paginate(deposits.data ?? [], page, PAGE_SIZE)

  return (
    <>
      <DepositTable rows={rows} loading={deposits.loading} error={deposits.error} />
      <Pager page={page} hasNext={hasNext} onChange={setPage} />
    </>
  )
}
