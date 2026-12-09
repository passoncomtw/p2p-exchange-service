import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Button, Dialog, DialogActions, DialogContent, DialogContentText, DialogTitle, TextField } from '@mui/material'
import { isValidWithdrawalRejectReason, REJECT_REASON_MAX_LENGTH } from './review'

// 送出由呼叫端處理（含失敗後重新載入）；busy 期間停用按鈕避免重複送出
export const RejectWithdrawalDialog = ({ withdrawal, busy, onCancel, onSubmit }) => {
  const { t } = useTranslation()
  const [reason, setReason] = useState('')
  const valid = isValidWithdrawalRejectReason(reason)

  const submit = (event) => {
    event.preventDefault()
    if (busy || !valid) return
    onSubmit(reason.trim())
  }

  return (
    <Dialog open onClose={busy ? undefined : onCancel} fullWidth maxWidth="xs" slotProps={{ paper: { component: 'form', noValidate: true, onSubmit: submit } }}>
      <DialogTitle>{t('wallet.rejectDialog.title', { orderNo: withdrawal.orderNo })}</DialogTitle>
      <DialogContent sx={{ display: 'flex', flexDirection: 'column', gap: '14px' }}>
        <DialogContentText>{t('wallet.rejectDialog.body')}</DialogContentText>
        <TextField
          label={t('wallet.rejectDialog.reason')}
          helperText={t('wallet.rejectDialog.reasonHint', { max: REJECT_REASON_MAX_LENGTH })}
          value={reason}
          onChange={(e) => setReason(e.target.value)}
          error={reason !== '' && !valid}
          required
          multiline
          minRows={2}
          autoFocus
        />
      </DialogContent>
      <DialogActions>
        <Button color="inherit" disabled={busy} onClick={onCancel}>{t('common.cancel')}</Button>
        <Button variant="contained" color="error" type="submit" disabled={busy || !valid}>{t('wallet.rejectDialog.confirm')}</Button>
      </DialogActions>
    </Dialog>
  )
}
