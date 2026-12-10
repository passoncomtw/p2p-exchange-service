import { useTranslation } from 'react-i18next'
import { Box, Button, Typography } from '@mui/material'
import { DataTable } from 'console-web/components/DataTable'
import { StatusChip } from 'src/components/StatusChip'
import { WITHDRAWAL_STATUS_TONE } from 'src/constants/status'
import { formatDateTime, formatUsdt } from 'src/utils/format'
import { tokens } from 'src/theme/tokens'
import { CopyableAddress } from './CopyableAddress'
import { canReviewWithdrawal } from './review'

const compactSx = { fontSize: 13 }
// 單號與申請方長度不固定，允許換行，讓操作按鈕在 1280 寬的畫面內不被切掉
const orderNoSx = { ...compactSx, width: '11ch', whiteSpace: 'normal', wordBreak: 'break-all' }
const applicantSx = { minWidth: 96, whiteSpace: 'normal', wordBreak: 'break-word' }
const tableSx = { '& .MuiTableCell-root': { px: '12px' } }

export const WithdrawalTable = ({ rows, loading, error, canOperate, busyId, onApprove, onReject }) => {
  const { t } = useTranslation()

  const columns = [
    { key: 'orderNo', label: t('wallet.column.withdrawalNo'), mono: true, render: (w) => <Box sx={orderNoSx}>{w.orderNo}</Box> },
    { key: 'username', label: t('wallet.column.applicant'), render: (w) => <Box sx={applicantSx}>{`${w.username} (#${w.userId})`}</Box> },
    { key: 'toAddress', label: t('wallet.column.address'), render: (w) => <Box sx={compactSx}><CopyableAddress address={w.toAddress} /></Box> },
    { key: 'amount', label: t('wallet.column.amount'), align: 'right', mono: true, render: (w) => formatUsdt(w.amount) },
    { key: 'createdAt', label: t('wallet.column.requestedAt'), mono: true, render: (w) => <Box sx={compactSx}>{formatDateTime(w.createdAt)}</Box> },
    {
      key: 'status',
      label: t('wallet.column.status'),
      render: (w) => (
        <Box sx={{ display: 'flex', flexDirection: 'column', alignItems: 'flex-start', gap: '4px' }}>
          <StatusChip tone={WITHDRAWAL_STATUS_TONE[w.status]} label={t(`wallet.withdrawalStatus.${w.status}`, { defaultValue: w.status })} />
          {w.approvalMode && <Box sx={{ fontSize: 12, color: tokens.textMuted }}>{t(`wallet.approvalMode.${w.approvalMode}`, { defaultValue: w.approvalMode })}</Box>}
          {w.rejectReason && <Box sx={{ fontSize: 12, color: tokens.textMuted, whiteSpace: 'normal', maxWidth: 180, wordBreak: 'break-word' }}>{w.rejectReason}</Box>}
        </Box>
      ),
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
      <Box sx={tableSx}>
        <DataTable columns={columns} rows={rows} loading={loading} error={error} emptyText={t('wallet.withdrawalEmpty')} minWidth={920} />
      </Box>
      <Typography sx={{ fontSize: 13, color: tokens.textMuted }}>{t('wallet.withdrawalHint')}</Typography>
    </>
  )
}
