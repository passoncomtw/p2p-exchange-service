import { useCallback, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { depositsApi } from 'src/apis/deposits'
import { useRequest } from 'console-web/hooks/useRequest'
import { FilterTabs } from 'src/components/FilterTabs'
import { Pager } from 'src/components/Pager'
import { CryptoDepositTable, FiatDepositTable } from './DepositTables'
import { DEPOSIT_KINDS, DEPOSIT_STATUS_FILTERS, PAGE_SIZE } from './review'

const LIST_BY_KIND = { crypto: depositsApi.listCrypto, fiat: depositsApi.listFiat }
const STATUS_LABEL_KEY = { crypto: 'chainDepositStatus', fiat: 'fiatDepositStatus' }

// 充值列表：鏈上與信用卡兩個子分頁，各自依狀態篩選並分頁（唯讀）
export const DepositPanel = () => {
  const { t } = useTranslation()
  const [kind, setKind] = useState('crypto')
  const [status, setStatus] = useState('all')
  const [page, setPage] = useState(1)

  const fetchDeposits = useCallback(
    () => LIST_BY_KIND[kind]({ status, limit: PAGE_SIZE, offset: (page - 1) * PAGE_SIZE }),
    [kind, status, page],
  )
  const deposits = useRequest(fetchDeposits)
  const total = deposits.data?.total ?? 0
  const Table = kind === 'crypto' ? CryptoDepositTable : FiatDepositTable

  const changeKind = (next) => {
    setKind(next)
    setStatus('all')
    setPage(1)
  }
  const changeStatus = (next) => {
    setStatus(next)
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
      <FilterTabs
        label={t('wallet.depositStatusLabel')}
        value={status}
        onChange={changeStatus}
        options={DEPOSIT_STATUS_FILTERS[kind].map((value) => ({
          value,
          label: value === 'all' ? t('common.all') : t(`wallet.${STATUS_LABEL_KEY[kind]}.${value}`),
        }))}
      />
      <Table rows={deposits.data?.list} loading={deposits.loading} error={deposits.error} />
      <Pager page={page} hasNext={page * PAGE_SIZE < total} onChange={setPage} summary={t('wallet.summary', { total, page })} />
    </>
  )
}
