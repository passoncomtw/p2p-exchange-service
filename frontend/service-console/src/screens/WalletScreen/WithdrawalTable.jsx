import { useTranslation } from 'react-i18next'
import { Box, Button, Typography } from '@mui/material'
import { DataTable } from 'console-web/components/DataTable'
import { StatusChip } from 'src/components/StatusChip'
import { MutedText, SecondaryText, SmallText, StrongText } from 'src/components/CellText'
import { formatDateTime, formatUsdt } from 'src/utils/format'
import { tokens, fontFamily } from 'src/theme/tokens'
import { canReviewWithdrawal, withdrawalStatusView } from './review'

const HEAD_LENGTH = 6
const TAIL_LENGTH = 4

const shorten = (address) =>
  address.length > HEAD_LENGTH + TAIL_LENGTH ? `${address.slice(0, HEAD_LENGTH)}…${address.slice(-TAIL_LENGTH)}` : address

// threshold: 自動通過門檻的顯示文字
export const WithdrawalTable = ({ rows, loading, error, canOperate, busyId, threshold, onApprove, onReject }) => {
  const { t } = useTranslation()

  const columns = [
    { key: 'orderNo', label: t('wallet.column.withdrawalNo'), mono: true, render: (w) => <SmallText>{w.orderNo}</SmallText> },
    { key: 'username', label: t('wallet.column.applicant') },
    {
      key: 'toAddress',
      label: t('wallet.column.address'),
      mono: true,
      render: (w) => <Box component="span" title={w.toAddress} sx={{ fontFamily: fontFamily.mono }}><SecondaryText>{shorten(w.toAddress)}</SecondaryText></Box>,
    },
    { key: 'amount', label: t('wallet.column.amount'), align: 'right', mono: true, render: (w) => <StrongText>{formatUsdt(w.amount)}</StrongText> },
    { key: 'fee', label: t('wallet.column.fee'), align: 'right', mono: true, render: (w) => <SecondaryText>{formatUsdt(w.fee)}</SecondaryText> },
    { key: 'networkFee', label: t('wallet.column.networkFee'), align: 'right', mono: true, render: (w) => <SecondaryText>{formatUsdt(w.networkFee)}</SecondaryText> },
    { key: 'receiveAmount', label: t('wallet.column.receiveAmount'), align: 'right', mono: true, render: (w) => formatUsdt(w.receiveAmount) },
    { key: 'createdAt', label: t('wallet.column.requestedAt'), mono: true, render: (w) => <MutedText>{formatDateTime(w.createdAt)}</MutedText> },
    {
      key: 'status',
      label: t('wallet.column.status'),
      render: (w) => {
        const { labelKey, tone } = withdrawalStatusView(w)
        return <StatusChip tone={tone} label={t(`wallet.withdrawalStatus.${labelKey}`, { defaultValue: labelKey })} />
      },
    },
    {
      key: 'action',
      label: t('common.action'),
      align: 'right',
      render: (w) => canOperate && canReviewWithdrawal(w) && (
        <Box sx={{ display: 'flex', justifyContent: 'flex-end', gap: '8px' }}>
          <Button variant="contained" size="small" sx={{ px: '14px' }} disabled={busyId === w.id} onClick={() => onApprove(w)}>{t('wallet.approve')}</Button>
          <Button variant="outlined" color="error" size="small" disabled={busyId === w.id} onClick={() => onReject(w)}>{t('wallet.reject')}</Button>
        </Box>
      ),
    },
  ]

  return (
    <>
      <DataTable columns={columns} rows={rows} loading={loading} error={error} emptyText={t('wallet.withdrawalEmpty')} minWidth={1180} />
      <Typography sx={{ fontSize: 13, color: tokens.textMuted, lineHeight: 1.6 }}>{t('wallet.withdrawalHint', { threshold })}</Typography>
    </>
  )
}
