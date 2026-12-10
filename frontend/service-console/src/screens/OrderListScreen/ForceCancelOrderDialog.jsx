import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useDispatch } from 'react-redux'
import {
  Button, Dialog, DialogActions, DialogContent, DialogContentText, DialogTitle,
} from '@mui/material'
import { Field } from 'src/components/Field'
import { ordersApi } from 'src/apis/orders'
import { apiErrorMessage, isHandledGlobally } from 'src/apis/errors'
import { pushNotification } from 'console-web/slices/notificationSlice'
import { isOrderCancelReason, ORDER_CANCEL_REASON_MAX_LENGTH } from 'src/utils/validators'

// 不論成敗皆由 onDone 關閉並重新載入：失敗多半代表訂單狀態已改變
export const ForceCancelOrderDialog = ({ order, onClose, onDone }) => {
  const { t } = useTranslation()
  const dispatch = useDispatch()
  const [reason, setReason] = useState('')
  const [busy, setBusy] = useState(false)

  const notify = (type, message) => dispatch(pushNotification({ type, message }))

  const submit = async (event) => {
    event.preventDefault()
    if (busy || !isOrderCancelReason(reason)) return
    setBusy(true)
    try {
      await ordersApi.forceCancel(order.id, reason.trim())
      notify('success', t('order.forceCancel.done', { orderNo: order.orderNo }))
    } catch (requestError) {
      if (!isHandledGlobally(requestError)) notify('error', apiErrorMessage(requestError, t('common.loadFailed')))
    }
    onDone()
  }

  return (
    <Dialog open onClose={busy ? undefined : onClose} fullWidth maxWidth="xs" slotProps={{ paper: { component: 'form', noValidate: true, onSubmit: submit } }}>
      <DialogTitle>{t('order.forceCancel.title', { orderNo: order.orderNo })}</DialogTitle>
      <DialogContent sx={{ display: 'flex', flexDirection: 'column', gap: '14px' }}>
        <DialogContentText>{t(`order.forceCancel.body.${order.side}`)}</DialogContentText>
        <Field
          label={t('order.forceCancel.reason')}
          helperText={t('order.forceCancel.reasonHint', { max: ORDER_CANCEL_REASON_MAX_LENGTH })}
          value={reason}
          onChange={(e) => setReason(e.target.value)}
          error={reason !== '' && !isOrderCancelReason(reason)}
          required
          multiline
          minRows={2}
          autoFocus
        />
      </DialogContent>
      <DialogActions>
        <Button color="inherit" disabled={busy} onClick={onClose}>{t('common.cancel')}</Button>
        <Button variant="contained" color="error" type="submit" disabled={busy || !isOrderCancelReason(reason)}>
          {t('order.forceCancel.confirm')}
        </Button>
      </DialogActions>
    </Dialog>
  )
}
