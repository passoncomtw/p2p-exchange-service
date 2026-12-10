import { useTranslation } from 'react-i18next'
import { DataTable } from 'console-web/components/DataTable'
import { StatusChip } from 'src/components/StatusChip'
import { CHAIN_DEPOSIT_STATUS_TONE, FIAT_DEPOSIT_STATUS_TONE } from 'src/constants/status'
import { EMPTY, formatDateTime, formatTwd, formatUsdt } from 'src/utils/format'

const userLabel = (d) => `${d.username} (#${d.userId})`

export const CryptoDepositTable = ({ rows, loading, error }) => {
  const { t } = useTranslation()

  const columns = [
    { key: 'orderNo', label: t('wallet.column.depositNo'), mono: true },
    { key: 'username', label: t('wallet.column.user'), render: userLabel },
    { key: 'depositAddress', label: t('wallet.column.depositAddress'), mono: true, render: (d) => d.depositAddress ?? EMPTY },
    { key: 'amount', label: t('wallet.column.amount'), align: 'right', mono: true, render: (d) => formatUsdt(d.amount) },
    { key: 'txHash', label: t('wallet.column.txHash'), mono: true },
    { key: 'createdAt', label: t('wallet.column.createdAt'), mono: true, render: (d) => formatDateTime(d.createdAt) },
    { key: 'confirmedAt', label: t('wallet.column.creditedAt'), mono: true, render: (d) => formatDateTime(d.confirmedAt) },
    {
      key: 'status',
      label: t('wallet.column.status'),
      render: (d) => <StatusChip tone={CHAIN_DEPOSIT_STATUS_TONE[d.status]} label={t(`wallet.chainDepositStatus.${d.status}`, { defaultValue: d.status })} />,
    },
  ]

  return <DataTable columns={columns} rows={rows} loading={loading} error={error} emptyText={t('wallet.depositEmpty')} />
}

export const FiatDepositTable = ({ rows, loading, error }) => {
  const { t } = useTranslation()

  const columns = [
    { key: 'merchantTradeNo', label: t('wallet.column.tradeNo'), mono: true },
    { key: 'username', label: t('wallet.column.user'), render: userLabel },
    { key: 'amount', label: t('wallet.column.orderTwd'), align: 'right', mono: true, render: (d) => formatTwd(d.amount) },
    { key: 'paidAmount', label: t('wallet.column.paidTwd'), align: 'right', mono: true, render: (d) => formatTwd(d.paidAmount) },
    { key: 'exchangeRate', label: t('wallet.column.rate'), align: 'right', mono: true, render: (d) => formatTwd(d.exchangeRate) },
    { key: 'lockedUsdt', label: t('wallet.column.lockedUsdt'), align: 'right', mono: true, render: (d) => formatUsdt(d.lockedUsdt) },
    { key: 'creditedUsdt', label: t('wallet.column.creditedUsdt'), align: 'right', mono: true, render: (d) => formatUsdt(d.creditedUsdt) },
    { key: 'ecpayOrderNo', label: t('wallet.column.ecpayNo'), mono: true, render: (d) => d.ecpayOrderNo ?? EMPTY },
    { key: 'createdAt', label: t('wallet.column.createdAt'), mono: true, render: (d) => formatDateTime(d.createdAt) },
    { key: 'expiresAt', label: t('wallet.column.expiresAt'), mono: true, render: (d) => formatDateTime(d.expiresAt) },
    { key: 'paidAt', label: t('wallet.column.paidAt'), mono: true, render: (d) => formatDateTime(d.paidAt) },
    {
      key: 'status',
      label: t('wallet.column.status'),
      render: (d) => <StatusChip tone={FIAT_DEPOSIT_STATUS_TONE[d.status]} label={t(`wallet.fiatDepositStatus.${d.status}`, { defaultValue: d.status })} />,
    },
  ]

  return <DataTable columns={columns} rows={rows} loading={loading} error={error} emptyText={t('wallet.depositEmpty')} />
}
