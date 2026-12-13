import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Button, Dialog, DialogActions, DialogContent, DialogContentText, DialogTitle } from '@mui/material'
import { Field } from 'src/components/Field'
import { isValidWithdrawalRejectReason, REJECT_REASON_MAX_LENGTH } from './review'

// USDT 下發與法幣提領共用；送出由呼叫端處理（含失敗後重新載入），busy 期間停用按鈕避免重複送出
export const RejectWithdrawalDialog = ({ title, body, busy, onCancel, onSubmit }) => {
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
      <DialogTitle>{title}</DialogTitle>
      <DialogContent sx={{ display: 'flex', flexDirection: 'column', gap: '14px' }}>
        <DialogContentText>{body}</DialogContentText>
        <Field
          label={t('wallet.rejectDialog.reason')}
          helperText={t('wallet.rejectDialog.reasonHint', { max: REJECT_REASON_MAX_LENGTH })}
          value={reason}
          onChange={(e) => setReason(e.target.value)}
          error={reason !== '' && !valid}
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
