import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import {
  Alert, Button, Dialog, DialogActions, DialogContent, DialogContentText, DialogTitle,
} from '@mui/material'
import { Field } from 'src/components/Field'
import { membersApi } from 'src/apis/members'
import { apiErrorMessage, isHandledGlobally } from 'src/apis/errors'
import { isSuspendReason, SUSPEND_REASON_MAX_LENGTH } from 'src/utils/validators'

// 暫停下單：原因必填且會顯示給使用者；成功後由 onDone 通知列表重新查詢
export const SuspendOrderingDialog = ({ member, onClose, onDone }) => {
  const { t } = useTranslation()
  const [reason, setReason] = useState('')
  const [error, setError] = useState(null)
  const [submitting, setSubmitting] = useState(false)

  const submit = async (event) => {
    event.preventDefault()
    if (!isSuspendReason(reason)) {
      setError(t('member.error.reasonInvalid', { max: SUSPEND_REASON_MAX_LENGTH }))
      return
    }
    setSubmitting(true)
    try {
      await membersApi.suspendOrdering(member.id, reason.trim())
      onDone()
    } catch (requestError) {
      setSubmitting(false)
      if (isHandledGlobally(requestError)) return
      setError(apiErrorMessage(requestError, t('common.loadFailed')))
    }
  }

  return (
    <Dialog open onClose={onClose} fullWidth maxWidth="xs" slotProps={{ paper: { component: 'form', noValidate: true, onSubmit: submit } }}>
      <DialogTitle>{t('member.confirm.suspend.title')}</DialogTitle>
      <DialogContent sx={{ display: 'flex', flexDirection: 'column', gap: '14px' }}>
        <DialogContentText>{t('member.confirm.suspend.body', { username: member.username })}</DialogContentText>
        <Field
          label={t('member.reason')}
          helperText={t('member.reasonHint', { max: SUSPEND_REASON_MAX_LENGTH })}
          value={reason}
          onChange={(e) => { setReason(e.target.value); setError(null) }}
          multiline
          minRows={2}
          autoFocus
        />
        {error && <Alert severity="error">{error}</Alert>}
      </DialogContent>
      <DialogActions>
        <Button color="inherit" onClick={onClose}>{t('common.cancel')}</Button>
        <Button variant="contained" color="error" type="submit" disabled={submitting}>{t('member.suspend')}</Button>
      </DialogActions>
    </Dialog>
  )
}
