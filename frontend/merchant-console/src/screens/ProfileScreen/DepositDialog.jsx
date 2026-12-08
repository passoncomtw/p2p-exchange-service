import { useCallback } from 'react'
import { Alert, Box, Typography } from '@mui/material'
import { useTranslation } from 'react-i18next'
import { useRequest } from 'src/hooks/useRequest'
import { tokens } from 'src/theme/tokens'
import { walletApi } from 'src/apis/wallet'
import { SecondaryButton } from 'src/components/Buttons'
import { CurrencySelect } from 'src/components/CurrencySelect'
import { Modal, ModalActions } from 'src/components/Modal'
import { EMPTY } from 'src/utils/money'
import { monoSx } from 'src/theme/sx'

const Value = ({ label, value }) => (
  <Box sx={{ p: '12px 14px', bgcolor: tokens.bgPage, borderRadius: '10px' }}>
    <Typography sx={{ fontSize: 12, color: tokens.textMuted }}>{label}</Typography>
    <Typography sx={{ fontSize: 14, wordBreak: 'break-all', ...monoSx }}>{value ?? EMPTY}</Typography>
  </Box>
)

export const DepositDialog = ({ onClose }) => {
  const { t } = useTranslation()
  const info = useRequest(useCallback(() => walletApi.depositInfo(), []))

  return (
    <Modal title={t('profile.wallet.deposit')} onClose={onClose}>
      <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
        <Typography sx={{ fontSize: 14, fontWeight: 500 }}>{t('common.currency')}</Typography>
        <CurrencySelect />
      </Box>
      <Box role="img" aria-label={t('profile.deposit.qrLabel')} sx={{ alignSelf: 'center', width: 168, height: 168, flexShrink: 0, border: `1.5px dashed ${tokens.textDisabled}`, borderRadius: '12px', display: 'flex', alignItems: 'center', justifyContent: 'center', fontSize: 13, color: tokens.textMuted }}>
        {t('profile.deposit.qrUnavailable')}
      </Box>
      {info.error && <Alert severity="error">{t('profile.deposit.loadFailed')}</Alert>}
      <Value label={info.data ? t('profile.deposit.addressWithNetwork', { network: info.data.network }) : t('profile.deposit.address')} value={info.data?.address} />
      <Value label={t('profile.deposit.memo')} value={info.data?.memo} />
      <Box component="ul" sx={{ m: 0, pl: '18px', fontSize: 13, lineHeight: 1.7, color: tokens.textSecondary }}>
        <li>{t('profile.deposit.noteNetwork')}</li>
        <li>{t('profile.deposit.noteMemo')}</li>
        <li>{t('profile.deposit.noteCredit')}</li>
      </Box>
      <ModalActions>
        <SecondaryButton onClick={onClose}>{t('common.close')}</SecondaryButton>
      </ModalActions>
    </Modal>
  )
}
