import { useTranslation } from 'react-i18next'
import { Button, Dialog, DialogActions, DialogContent, DialogTitle } from '@mui/material'
import { InfoGrid } from 'console-web/components/InfoGrid'
import { formatUsdt } from 'src/utils/format'
import { CopyableAddress } from './CopyableAddress'

// 核可前讓審核者核對完整地址與後端實際扣收的手續費、到帳數量
export const ApproveWithdrawalDialog = ({ withdrawal, busy, onCancel, onConfirm }) => {
  const { t } = useTranslation()

  return (
    <Dialog open onClose={busy ? undefined : onCancel} fullWidth maxWidth="xs">
      <DialogTitle>{t('wallet.approveDialog.title', { orderNo: withdrawal.orderNo })}</DialogTitle>
      <DialogContent sx={{ display: 'flex', flexDirection: 'column', gap: '14px' }}>
        <InfoGrid
          items={[
            { label: t('wallet.column.applicant'), value: `${withdrawal.username} (#${withdrawal.userId})` },
            { label: t('wallet.column.amount'), value: formatUsdt(withdrawal.amount) },
            { label: t('wallet.column.fee'), value: formatUsdt(withdrawal.fee) },
            { label: t('wallet.column.receive'), value: formatUsdt(withdrawal.receiveAmount) },
          ]}
        />
        <InfoGrid items={[{ label: t('wallet.column.address'), value: <CopyableAddress address={withdrawal.toAddress} full /> }]} />
      </DialogContent>
      <DialogActions>
        <Button color="inherit" disabled={busy} onClick={onCancel}>{t('common.cancel')}</Button>
        <Button variant="contained" disabled={busy} onClick={onConfirm}>{t('wallet.approveDialog.confirm')}</Button>
      </DialogActions>
    </Dialog>
  )
}
