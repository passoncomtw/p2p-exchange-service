import { useTranslation } from 'react-i18next'
import { DataTable } from 'src/components/DataTable'
import { StatusChip } from 'src/components/StatusChip'
import { DEPOSIT_STATUS_TONE } from 'src/constants/status'
import { formatTwd, formatUsdt, EMPTY } from 'src/utils/format'

export const DepositTable = ({ rows, loading }) => {
  const { t } = useTranslation()

  const columns = [
    { key: 'time', label: t('wallet.column.time'), mono: true },
    { key: 'owner', label: t('wallet.column.wallet') },
    { key: 'method', label: t('wallet.column.method'), render: (d) => t(`wallet.method.${d.method}`) },
    { key: 'usdt', label: t('wallet.column.amount'), align: 'right', mono: true, render: (d) => formatUsdt(d.usdt) },
    { key: 'txHash', label: t('wallet.column.txHash'), mono: true, render: (d) => d.txHash ?? EMPTY },
    { key: 'twd', label: t('wallet.column.orderTwd'), align: 'right', mono: true, render: (d) => formatTwd(d.twd) },
    { key: 'paid', label: t('wallet.column.paidTwd'), align: 'right', mono: true, render: (d) => formatTwd(d.paid) },
    { key: 'rate', label: t('wallet.column.rate'), align: 'right', mono: true, render: (d) => formatTwd(d.rate) },
    { key: 'ecpayNo', label: t('wallet.column.ecpayNo'), mono: true, render: (d) => d.ecpayNo ?? EMPTY },
    {
      key: 'status',
      label: t('wallet.column.status'),
      render: (d) => <StatusChip tone={DEPOSIT_STATUS_TONE[d.status]} label={t(`wallet.depositStatus.${d.status}`)} />,
    },
  ]

  return <DataTable columns={columns} rows={rows} loading={loading} />
}
