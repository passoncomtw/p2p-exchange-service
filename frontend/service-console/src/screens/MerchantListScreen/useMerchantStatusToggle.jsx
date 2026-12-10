import { useState } from 'react'
import { useDispatch } from 'react-redux'
import { useTranslation } from 'react-i18next'
import { Alert, Button, Dialog, DialogActions, DialogContent, DialogContentText, DialogTitle } from '@mui/material'
import { merchantsApi } from 'src/apis/merchants'
import { apiErrorMessage, isHandledGlobally } from 'src/apis/errors'
import { pushNotification } from 'console-web/slices/notificationSlice'

export const SUSPENDED = 'suspended'

const ACTIONS = {
  suspend: { request: merchantsApi.suspend, successKey: 'merchant.notice.suspended', danger: true },
  resume: { request: merchantsApi.resume, successKey: 'merchant.notice.resumed' },
}

// 依設計稿，待啟用的商家不提供停權
export const canToggleStatus = (merchant) => merchant.status !== 'pending'

export const toggleActionOf = (merchant) => (merchant.status === SUSPENDED ? 'resume' : 'suspend')

// 停權的確認內容使用開啟視窗當下重新取得的訂單數
const ConfirmDialog = ({ pending, busy, onCancel, onConfirm }) => {
  const { t } = useTranslation()
  if (!pending) return null
  const { action, merchant, stats } = pending
  const params = { name: merchant.name, active: stats?.activeListings, matched: stats?.matchedOrders, paid: stats?.paidOrders }
  return (
    <Dialog open onClose={busy ? undefined : onCancel} fullWidth maxWidth="sm">
      <DialogTitle>{t(`merchant.confirm.${action}.title`)}</DialogTitle>
      <DialogContent sx={{ display: 'flex', flexDirection: 'column', gap: '12px' }}>
        <DialogContentText>{t(`merchant.confirm.${action}.body`, params)}</DialogContentText>
        {action === 'suspend' && (
          <Alert severity={stats.matchedOrders + stats.paidOrders > 0 ? 'warning' : 'info'}>{t('merchant.confirm.suspend.orders', params)}</Alert>
        )}
      </DialogContent>
      <DialogActions>
        <Button color="inherit" disabled={busy} onClick={onCancel}>{t('common.cancel')}</Button>
        <Button variant="contained" color={ACTIONS[action].danger ? 'error' : 'primary'} disabled={busy} onClick={onConfirm}>
          {t(`merchant.action.${action}`)}
        </Button>
      </DialogActions>
    </Dialog>
  )
}

// 商家停權與解除停權：列表與詳情共用同一套確認流程
export const useMerchantStatusToggle = (onDone) => {
  const { t } = useTranslation()
  const dispatch = useDispatch()
  const [pending, setPending] = useState(null)
  const [busy, setBusy] = useState(false)

  const notify = (type, message) => dispatch(pushNotification({ type, message }))
  const notifyError = (requestError) => {
    if (!isHandledGlobally(requestError)) notify('error', apiErrorMessage(requestError, t('common.loadFailed')))
  }

  const ask = async (merchant) => {
    const action = toggleActionOf(merchant)
    if (action === 'resume') {
      setPending({ action, merchant })
      return
    }
    setBusy(true)
    try {
      const fresh = await merchantsApi.detail(merchant.id)
      setPending({ action, merchant: fresh, stats: fresh.stats })
    } catch (requestError) {
      notifyError(requestError)
    } finally {
      setBusy(false)
    }
  }

  const confirm = async () => {
    const { action, merchant } = pending
    const { request, successKey } = ACTIONS[action]
    setBusy(true)
    try {
      await request(merchant.id)
      notify('success', t(successKey, { name: merchant.name }))
    } catch (requestError) {
      notifyError(requestError)
    } finally {
      setBusy(false)
      setPending(null)
      onDone()
    }
  }

  const dialog = <ConfirmDialog pending={pending} busy={busy} onCancel={() => setPending(null)} onConfirm={confirm} />

  return { busy, ask, dialog }
}
