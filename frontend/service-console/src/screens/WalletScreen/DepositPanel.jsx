import { useCallback, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { depositsApi } from 'src/apis/deposits'
import { useRequest } from 'console-web/hooks/useRequest'
import { FilterTabs } from 'src/components/FilterTabs'
import { Pager } from 'src/components/Pager'
import { CryptoDepositTable, FiatDepositTable } from './DepositTables'
import { DEPOSIT_KINDS, PAGE_SIZE } from './review'

const LIST_BY_KIND = { crypto: depositsApi.listCrypto, fiat: depositsApi.listFiat }

// 充值列表（唯讀）：鏈上與信用卡由不同端點提供，以充值方式切換，各自分頁
export const DepositPanel = () => {
  const { t } = useTranslation()
  const [kind, setKind] = useState('crypto')
  const [page, setPage] = useState(1)

  const fetchDeposits = useCallback(
    () => LIST_BY_KIND[kind]({ status: 'all', limit: PAGE_SIZE, offset: (page - 1) * PAGE_SIZE }),
    [kind, page],
  )
  const deposits = useRequest(fetchDeposits)
  const total = deposits.data?.total ?? 0
  const Table = kind === 'crypto' ? CryptoDepositTable : FiatDepositTable

  const changeKind = (next) => {
    setKind(next)
    setPage(1)
  }

  return (
    <>
      <FilterTabs
        label={t('wallet.depositKindLabel')}
        value={kind}
        onChange={changeKind}
        options={DEPOSIT_KINDS.map((value) => ({ value, label: t(`wallet.depositKind.${value}`) }))}
      />
      <Table rows={deposits.data?.list} loading={deposits.loading} error={deposits.error} />
      <Pager page={page} hasNext={page * PAGE_SIZE < total} onChange={setPage} summary={t('wallet.summary', { total, page })} />
    </>
  )
}
