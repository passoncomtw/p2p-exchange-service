import { useCallback } from 'react'
import { Alert, Box } from '@mui/material'
import { QRCodeSVG } from 'qrcode.react'
import { useTranslation } from 'react-i18next'
import { useRequest } from 'console-web/hooks/useRequest'
import { walletApi } from 'src/apis/wallet'
import { SecondaryButton } from 'src/components/Buttons'
import { CurrencySelect } from 'src/components/CurrencySelect'
import { labelSx } from 'src/components/Field'
import { Modal, ModalActions } from 'src/components/Modal'
import { tokens } from 'src/theme/tokens'
import { monoSx } from 'src/theme/sx'
import { EMPTY } from 'src/utils/money'

const QR_SIZE = 168

const Value = ({ label, value }) => (
  <Box sx={{ display: 'flex', flexDirection: 'column', gap: '4px', p: '12px 14px', bgcolor: tokens.bgPage, borderRadius: '10px' }}>
    <Box component="span" sx={{ fontSize: 12, color: tokens.textMuted }}>{label}</Box>
    <Box component="span" sx={{ fontSize: 14, wordBreak: 'break-all', ...monoSx }}>{value ?? EMPTY}</Box>
  </Box>
)

export const DepositDialog = ({ onClose }) => {
  const { t } = useTranslation()
  const info = useRequest(useCallback(() => walletApi.depositInfo(), []))
  // 設計稿為專屬地址；後端回覆共用地址時仍須顯示 Memo，漏填無法入帳
  const memoRequired = info.data ? info.data.memoRequired !== false : false

  return (
    <Modal title={t('profile.wallet.deposit')} gap="16px" onClose={onClose}>
      <Box sx={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: '12px' }}>
        <Box component="span" sx={labelSx}>{t('common.currency')}</Box>
        <CurrencySelect />
      </Box>
      {info.error && <Alert severity="error">{t('profile.deposit.loadFailed')}</Alert>}
      {info.data?.address && (
        <Box sx={{ alignSelf: 'center', width: QR_SIZE, height: QR_SIZE }}>
          <QRCodeSVG value={info.data.address} size={QR_SIZE} role="img" aria-label={t('profile.deposit.qrCode')} />
        </Box>
      )}
      <Value label={t('profile.deposit.address')} value={info.data?.address} />
      {memoRequired && <Value label={t('profile.deposit.memo')} value={info.data.memo} />}
      <Box component="ul" sx={{ m: 0, pl: '18px', fontSize: 13, lineHeight: 1.7, color: tokens.textSecondary }}>
        <li>{t('profile.deposit.noteNetwork')}</li>
        {memoRequired && <li>{t('profile.deposit.noteMemo')}</li>}
        <li>{t('profile.deposit.noteCredit')}</li>
      </Box>
      <ModalActions>
        <SecondaryButton onClick={onClose}>{t('common.close')}</SecondaryButton>
      </ModalActions>
    </Modal>
  )
}
