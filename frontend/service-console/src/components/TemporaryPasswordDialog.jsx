import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Alert, Box, Button, Dialog, DialogActions, DialogContent, DialogTitle, Typography } from '@mui/material'
import { tokens, fontFamily, radius } from 'src/theme/tokens'

// 臨時密碼只存在這個對話框的 props，關閉後不保留在任何狀態或儲存空間
export const TemporaryPasswordDialog = ({ username, temporaryPassword, onClose }) => {
  const { t } = useTranslation()
  const [copied, setCopied] = useState(false)

  const copy = async () => {
    await navigator.clipboard.writeText(temporaryPassword)
    setCopied(true)
  }

  return (
    <Dialog open onClose={onClose} fullWidth maxWidth="xs">
      <DialogTitle>{t('admin.temporaryPassword.title')}</DialogTitle>
      <DialogContent sx={{ display: 'flex', flexDirection: 'column', gap: '12px' }}>
        <Typography sx={{ fontSize: 14 }}>{t('admin.temporaryPassword.account', { username })}</Typography>
        <Box data-testid="temporary-password" sx={{ p: '12px 14px', bgcolor: tokens.bgPage, borderRadius: `${radius.md}px`, fontFamily: fontFamily.mono, fontSize: 18, letterSpacing: '0.04em', wordBreak: 'break-all' }}>
          {temporaryPassword}
        </Box>
        <Alert severity="warning">{t('admin.temporaryPassword.once')}</Alert>
      </DialogContent>
      <DialogActions>
        <Button color="inherit" onClick={copy}>{t(copied ? 'admin.temporaryPassword.copied' : 'admin.temporaryPassword.copy')}</Button>
        <Button variant="contained" onClick={onClose}>{t('admin.temporaryPassword.done')}</Button>
      </DialogActions>
    </Dialog>
  )
}
