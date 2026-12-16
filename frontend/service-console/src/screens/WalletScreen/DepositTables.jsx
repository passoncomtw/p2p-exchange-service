import { useTranslation } from 'react-i18next'
import { Button } from '@mui/material'
import { DataTable } from 'console-web/components/DataTable'
import { StatusChip } from 'src/components/StatusChip'
import { MutedText, SecondaryText, StrongText } from 'src/components/CellText'
import { CHAIN_DEPOSIT_STATUS_TONE, FIAT_DEPOSIT_STATUS_TONE } from 'src/constants/status'
import { EMPTY, formatDateTime, formatPrice, formatTwd, formatUsdt } from 'src/utils/format'

const STATUS_BY_METHOD = {
  chain: { tones: CHAIN_DEPOSIT_STATUS_TONE, labels: 'wallet.chainDepositStatus' },
  card: { tones: FIAT_DEPOSIT_STATUS_TONE, labels: 'wallet.fiatDepositStatus' },
}

export const DepositTable = ({ rows, loading, error, onCancelFiat }) => {
  const { t } = useTranslation()

  const columns = [
    { key: 'createdAt', label: t('wallet.column.time'), mono: true, render: (d) => <MutedText>{formatDateTime(d.createdAt)}</MutedText> },
    { key: 'username', label: t('wallet.column.wallet') },
    { key: 'method', label: t('wallet.column.method'), render: (d) => <SecondaryText>{t(`wallet.method.${d.method}`)}</SecondaryText> },
    { key: 'usdt', label: t('wallet.column.amount'), align: 'right', mono: true, render: (d) => <StrongText>{formatUsdt(d.usdt)}</StrongText> },
    { key: 'txHash', label: t('wallet.column.txHash'), mono: true, render: (d) => <SecondaryText>{d.txHash ?? EMPTY}</SecondaryText> },
    { key: 'twd', label: t('wallet.column.orderTwd'), align: 'right', mono: true, render: (d) => formatTwd(d.twd) },
    { key: 'paidTwd', label: t('wallet.column.paidTwd'), align: 'right', mono: true, render: (d) => formatTwd(d.paidTwd) },
    { key: 'rate', label: t('wallet.column.rate'), align: 'right', mono: true, render: (d) => formatPrice(d.rate) },
    { key: 'ecpayOrderNo', label: t('wallet.column.ecpayNo'), mono: true, render: (d) => <SecondaryText>{d.ecpayOrderNo ?? EMPTY}</SecondaryText> },
    {
      key: 'status',
      label: t('wallet.column.status'),
      render: (d) => {
        const { tones, labels } = STATUS_BY_METHOD[d.method]
        return <StatusChip tone={tones[d.status]} label={t(`${labels}.${d.status}`, { defaultValue: d.status })} />
      },
    },
    {
      key: 'action',
      label: '',
      render: (d) => {
        if (d.method !== 'card' || (d.status !== 'waiting_payment' && d.status !== 'awaiting_result')) return null
        return (
          <Button size="small" variant="outlined" color="error" onClick={() => onCancelFiat?.(d)}>
            {t('wallet.cancelFiatDeposit')}
          </Button>
        )
      },
    },
  ]

  return <DataTable columns={columns} rows={rows} rowKey="key" loading={loading} error={error} emptyText={t('wallet.depositEmpty')} minWidth={1280} />
}
