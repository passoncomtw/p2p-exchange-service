import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useDispatch } from 'react-redux'
import { Button, Dialog, DialogActions, DialogContent, DialogContentText, DialogTitle } from '@mui/material'
import { listingsApi } from 'src/apis/listings'
import { apiErrorMessage, isHandledGlobally } from 'src/apis/errors'
import { pushNotification } from 'console-web/slices/notificationSlice'
import { formatUsdt } from 'src/utils/format'

export const ForceCancelDialog = ({ listing, onClose }) => {
  const { t } = useTranslation()
  const dispatch = useDispatch()
  const [busy, setBusy] = useState(false)

  const notify = (type, message) => dispatch(pushNotification({ type, message }))

  // 後端錯誤（例如已下架）顯示後端訊息；401/403 由全域處理
  const confirm = async () => {
    setBusy(true)
    try {
      await listingsApi.forceCancel(listing.id)
      notify('success', t('listing.confirm.done', { id: listing.id }))
    } catch (requestError) {
      if (!isHandledGlobally(requestError)) notify('error', apiErrorMessage(requestError, t('common.loadFailed')))
    } finally {
      onClose()
    }
  }

  return (
    <Dialog open onClose={busy ? undefined : onClose} fullWidth maxWidth="xs">
      <DialogTitle>{t('listing.confirm.title', { id: listing.id })}</DialogTitle>
      <DialogContent>
        <DialogContentText>
          {t(`listing.confirm.body.${listing.type === 'buy' ? 'buy' : 'sell'}`, { owner: listing.ownerName, amount: formatUsdt(listing.remainingAmount) })}
        </DialogContentText>
      </DialogContent>
      <DialogActions>
        <Button color="inherit" disabled={busy} onClick={onClose}>{t('common.cancel')}</Button>
        <Button variant="contained" color="error" disabled={busy} onClick={confirm}>{t('listing.takeDown')}</Button>
      </DialogActions>
    </Dialog>
  )
}
