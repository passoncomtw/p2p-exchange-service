import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Button, Dialog, DialogActions, DialogContent, DialogContentText, DialogTitle, TextField } from '@mui/material'
import { isValidResolveNote, RESOLVE_NOTE_MAX_LENGTH } from './resolve'

// 送出由呼叫端處理（含失敗後重新載入），busy 期間停用按鈕避免重複送出
export const ResolveAnomalyDialog = ({ anomaly, busy, onCancel, onSubmit }) => {
  const { t } = useTranslation()
  const [note, setNote] = useState('')
  const valid = isValidResolveNote(note)

  const submit = (event) => {
    event.preventDefault()
    if (busy || !valid) return
    onSubmit(note.trim())
  }

  return (
    <Dialog open onClose={busy ? undefined : onCancel} fullWidth maxWidth="xs" slotProps={{ paper: { component: 'form', noValidate: true, onSubmit: submit } }}>
      <DialogTitle>{t('anomaly.resolveDialog.title', { merchantTradeNo: anomaly.merchantTradeNo })}</DialogTitle>
      <DialogContent sx={{ display: 'flex', flexDirection: 'column', gap: '14px' }}>
        <DialogContentText>{t('anomaly.resolveDialog.body')}</DialogContentText>
        <TextField
          label={t('anomaly.resolveDialog.note')}
          helperText={t('anomaly.resolveDialog.noteHint', { max: RESOLVE_NOTE_MAX_LENGTH })}
          value={note}
          onChange={(e) => setNote(e.target.value)}
          error={note !== '' && !valid}
          required
          multiline
          minRows={2}
          autoFocus
        />
      </DialogContent>
      <DialogActions>
        <Button color="inherit" disabled={busy} onClick={onCancel}>{t('common.cancel')}</Button>
        <Button variant="contained" type="submit" disabled={busy || !valid}>{t('anomaly.resolveDialog.confirm')}</Button>
      </DialogActions>
    </Dialog>
  )
}
