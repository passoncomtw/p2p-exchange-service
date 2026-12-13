import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Button, Dialog, DialogActions, DialogContent, DialogContentText, DialogTitle } from '@mui/material'
import { Field } from 'src/components/Field'
import { isResolveNote, RESOLVE_NOTE_MAX_LENGTH } from './resolve'

export const ResolveAnomalyDialog = ({ anomaly, busy, onCancel, onSubmit }) => {
  const { t } = useTranslation()
  const [note, setNote] = useState('')
  const valid = isResolveNote(note)

  const submit = (event) => {
    event.preventDefault()
    if (busy || !valid) return
    onSubmit(note.trim())
  }

  return (
    <Dialog open onClose={busy ? undefined : onCancel} fullWidth maxWidth="xs" slotProps={{ paper: { component: 'form', noValidate: true, onSubmit: submit } }}>
      <DialogTitle>{t('anomaly.resolveDialog.title', { tradeNo: anomaly.merchantTradeNo })}</DialogTitle>
      <DialogContent sx={{ display: 'flex', flexDirection: 'column', gap: '14px' }}>
        <DialogContentText>{t('anomaly.resolveDialog.body')}</DialogContentText>
        <Field
          label={t('anomaly.resolveDialog.note')}
          helperText={t('anomaly.resolveDialog.noteHint', { max: RESOLVE_NOTE_MAX_LENGTH })}
          value={note}
          onChange={(e) => setNote(e.target.value)}
          error={note !== '' && !valid}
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
