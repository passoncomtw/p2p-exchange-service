import { useTranslation } from 'react-i18next'
import { Box, Button, Typography } from '@mui/material'
import { DataTable } from 'src/components/DataTable'
import { StatusChip } from 'src/components/StatusChip'
import { WITHDRAWAL_STATUS_TONE } from 'src/constants/status'
import { formatUsdt } from 'src/utils/format'
import { tokens } from 'src/theme/tokens'

export const WithdrawalTable = ({ rows, loading, onReview }) => {
  const { t } = useTranslation()

  const columns = [
    { key: 'id', label: t('wallet.column.withdrawalNo'), mono: true },
    { key: 'owner', label: t('wallet.column.applicant') },
    { key: 'address', label: t('wallet.column.address'), mono: true },
    { key: 'amount', label: t('wallet.column.amount'), align: 'right', mono: true, render: (w) => formatUsdt(w.amount) },
    { key: 'time', label: t('wallet.column.requestedAt'), mono: true },
    {
      key: 'status',
      label: t('wallet.column.status'),
      render: (w) => <StatusChip tone={WITHDRAWAL_STATUS_TONE[w.status]} label={t(`wallet.withdrawalStatus.${w.status}`)} />,
    },
    {
      key: 'action',
      label: t('common.action'),
      align: 'right',
      render: (w) => w.status === 'review' && (
        <Box sx={{ display: 'flex', justifyContent: 'flex-end', gap: '8px' }}>
          <Button variant="contained" size="small" onClick={() => onReview(w, true)}>{t('wallet.approve')}</Button>
          <Button variant="outlined" color="error" size="small" onClick={() => onReview(w, false)}>{t('wallet.reject')}</Button>
        </Box>
      ),
    },
  ]

  return (
    <>
      <DataTable columns={columns} rows={rows} loading={loading} />
      <Typography sx={{ fontSize: 13, color: tokens.textMuted }}>{t('wallet.withdrawalHint')}</Typography>
    </>
  )
}
