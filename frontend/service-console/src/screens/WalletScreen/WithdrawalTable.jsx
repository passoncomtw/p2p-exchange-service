import { useTranslation } from 'react-i18next'
import { Box, Button, Typography } from '@mui/material'
import { DataTable } from 'console-web/components/DataTable'
import { StatusChip } from 'src/components/StatusChip'
import { WITHDRAWAL_STATUS_TONE } from 'src/constants/status'
import { EMPTY, formatDateTime, formatUsdt } from 'src/utils/format'
import { tokens } from 'src/theme/tokens'
import { canReviewWithdrawal } from './review'

export const WithdrawalTable = ({ rows, loading, error, canOperate, busyId, onApprove, onReject }) => {
  const { t } = useTranslation()

  const columns = [
    { key: 'orderNo', label: t('wallet.column.withdrawalNo'), mono: true },
    { key: 'username', label: t('wallet.column.applicant'), render: (w) => `${w.username} (#${w.userId})` },
    { key: 'toAddress', label: t('wallet.column.address'), mono: true },
    { key: 'amount', label: t('wallet.column.amount'), align: 'right', mono: true, render: (w) => formatUsdt(w.amount) },
    { key: 'fee', label: t('wallet.column.fee'), align: 'right', mono: true, render: (w) => formatUsdt(w.fee) },
    { key: 'receiveAmount', label: t('wallet.column.receive'), align: 'right', mono: true, render: (w) => formatUsdt(w.receiveAmount) },
    { key: 'createdAt', label: t('wallet.column.requestedAt'), mono: true, render: (w) => formatDateTime(w.createdAt) },
    {
      key: 'status',
      label: t('wallet.column.status'),
      render: (w) => (
        <Box sx={{ display: 'flex', flexDirection: 'column', gap: '4px' }}>
          <StatusChip tone={WITHDRAWAL_STATUS_TONE[w.status]} label={t(`wallet.withdrawalStatus.${w.status}`, { defaultValue: w.status })} />
          {w.approvalMode && <Box sx={{ fontSize: 12, color: tokens.textMuted }}>{t(`wallet.approvalMode.${w.approvalMode}`, { defaultValue: w.approvalMode })}</Box>}
          {w.rejectReason && <Box sx={{ fontSize: 12, color: tokens.textMuted, wordBreak: 'break-word' }}>{w.rejectReason}</Box>}
        </Box>
      ),
    },
    {
      key: 'reviewer',
      label: t('wallet.column.reviewer'),
      render: (w) => (w.reviewedAt ? `${w.reviewerName || EMPTY}・${formatDateTime(w.reviewedAt)}` : EMPTY),
    },
    {
      key: 'action',
      label: t('common.action'),
      align: 'right',
      render: (w) => canOperate && canReviewWithdrawal(w) && (
        <Box sx={{ display: 'flex', justifyContent: 'flex-end', gap: '8px' }}>
          <Button variant="contained" size="small" disabled={busyId === w.id} onClick={() => onApprove(w)}>{t('wallet.approve')}</Button>
          <Button variant="outlined" color="error" size="small" disabled={busyId === w.id} onClick={() => onReject(w)}>{t('wallet.reject')}</Button>
        </Box>
      ),
    },
  ]

  return (
    <>
      <DataTable columns={columns} rows={rows} loading={loading} error={error} emptyText={t('wallet.withdrawalEmpty')} />
      <Typography sx={{ fontSize: 13, color: tokens.textMuted }}>{t('wallet.withdrawalHint')}</Typography>
    </>
  )
}
