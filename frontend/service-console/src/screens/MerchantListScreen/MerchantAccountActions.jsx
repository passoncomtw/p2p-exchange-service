import { useState } from 'react'
import { useDispatch } from 'react-redux'
import { useTranslation } from 'react-i18next'
import { Box, Button, Dialog, DialogActions, DialogContent, DialogContentText, DialogTitle } from '@mui/material'
import { merchantsApi } from 'src/apis/merchants'
import { apiErrorMessage, isHandledGlobally } from 'src/apis/errors'
import { pushNotification } from 'console-web/slices/notificationSlice'
import { TemporaryPasswordDialog } from 'src/components/TemporaryPasswordDialog'

// 兩項重設都會讓商家既有登入立即失效並回到待啟用，保留二次確認
const RESETS = {
  resetPassword: { request: merchantsApi.resetPassword },
  resetTotp: { request: merchantsApi.resetTotp, successKey: 'merchant.notice.totpReset' },
}

const ConfirmDialog = ({ action, merchant, onCancel, onConfirm }) => {
  const { t } = useTranslation()
  return (
    <Dialog open onClose={onCancel} fullWidth maxWidth="xs">
      <DialogTitle>{t(`merchant.action.${action}`)}</DialogTitle>
      <DialogContent>
        <DialogContentText>{t(`merchant.confirm.${action}`, { name: merchant.name })}</DialogContentText>
      </DialogContent>
      <DialogActions>
        <Button color="inherit" onClick={onCancel}>{t('common.cancel')}</Button>
        <Button variant="contained" color="error" onClick={onConfirm}>{t(`merchant.action.${action}`)}</Button>
      </DialogActions>
    </Dialog>
  )
}

export const MerchantAccountActions = ({ merchant, onDone }) => {
  const { t } = useTranslation()
  const dispatch = useDispatch()
  const [confirming, setConfirming] = useState(null)
  const [busy, setBusy] = useState(false)
  const [issued, setIssued] = useState(null)

  const run = async () => {
    const action = confirming
    const { request, successKey } = RESETS[action]
    setConfirming(null)
    setBusy(true)
    try {
      const result = await request(merchant.id)
      if (successKey) dispatch(pushNotification({ type: 'success', message: t(successKey, { name: merchant.name }) }))
      if (action === 'resetPassword') setIssued(result)
    } catch (requestError) {
      if (!isHandledGlobally(requestError)) dispatch(pushNotification({ type: 'error', message: apiErrorMessage(requestError, t('common.loadFailed')) }))
    } finally {
      setBusy(false)
      onDone()
    }
  }

  return (
    <>
      <Box sx={{ display: 'flex', gap: '10px' }}>
        {Object.keys(RESETS).map((action) => (
          <Button key={action} fullWidth variant="outlined" color="inherit" disabled={busy} sx={{ minHeight: 42, fontSize: 14 }} onClick={() => setConfirming(action)}>
            {t(`merchant.action.${action}`)}
          </Button>
        ))}
      </Box>
      {confirming && <ConfirmDialog action={confirming} merchant={merchant} onCancel={() => setConfirming(null)} onConfirm={run} />}
      {issued && <TemporaryPasswordDialog username={issued.loginEmail} temporaryPassword={issued.temporaryPassword} onClose={() => setIssued(null)} />}
    </>
  )
}
