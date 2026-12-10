import { useCallback, useState } from 'react'
import { Alert, Box, Typography } from '@mui/material'
import { QRCodeSVG } from 'qrcode.react'
import { useTranslation } from 'react-i18next'
import { useRequest } from 'console-web/hooks/useRequest'
import { tokens } from 'src/theme/tokens'
import { walletApi } from 'src/apis/wallet'
import { SecondaryButton } from 'src/components/Buttons'
import { CurrencySelect } from 'src/components/CurrencySelect'
import { Modal, ModalActions } from 'src/components/Modal'
import { StatusChip } from 'src/components/StatusChip'
import { DEPOSIT_STATUS_TONE } from 'src/constants/status'
import { EMPTY, formatUsdt } from 'src/utils/money'
import { formatTime } from 'src/utils/records'
import { monoSx } from 'src/theme/sx'

const RECENT_COUNT = 5

const Value = ({ label, value, copyLabel, copiedLabel }) => {
  const { t } = useTranslation()
  const [copied, setCopied] = useState(false)
  const copy = async () => {
    try {
      await navigator.clipboard.writeText(value)
      setCopied(true)
    } catch {
      window.alert(t('profile.deposit.copyFailed'))
    }
  }
  return (
    <Box sx={{ p: '12px 14px', bgcolor: tokens.bgPage, borderRadius: '10px', display: 'flex', flexDirection: 'column', gap: '4px' }}>
      <Typography sx={{ fontSize: 12, color: tokens.textMuted }}>{label}</Typography>
      <Typography sx={{ fontSize: 14, wordBreak: 'break-all', ...monoSx }}>{value ?? EMPTY}</Typography>
      {value && <SecondaryButton sx={{ alignSelf: 'flex-start', mt: '4px' }} onClick={copy}>{copied ? copiedLabel : copyLabel}</SecondaryButton>}
    </Box>
  )
}

const QR_SIZE = 168

const AddressQrCode = ({ address }) => {
  const { t } = useTranslation()
  return (
    <Box sx={{ display: 'flex', justifyContent: 'center', p: '12px', bgcolor: tokens.bgCard, borderRadius: '10px' }}>
      <QRCodeSVG value={address} size={QR_SIZE} role="img" aria-label={t('profile.deposit.qrCode')} />
    </Box>
  )
}

const RecentDeposits = ({ deposits }) => {
  const { t } = useTranslation()
  return (
    <Box component="section" sx={{ display: 'flex', flexDirection: 'column', gap: '8px' }}>
      <Typography component="h3" sx={{ fontSize: 14, fontWeight: 600 }}>{t('profile.deposit.recentTitle')}</Typography>
      {deposits.length === 0 && <Typography sx={{ fontSize: 13, color: tokens.textMuted }}>{t('profile.deposit.recentEmpty')}</Typography>}
      {deposits.slice(0, RECENT_COUNT).map((d) => (
        <Box key={d.id} sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: '12px', fontSize: 13 }}>
          <Box>
            <Box sx={monoSx}>+{formatUsdt(d.amount)} USDT</Box>
            <Box sx={{ color: tokens.textMuted, ...monoSx }}>{formatTime(d.createdAt)}</Box>
          </Box>
          <StatusChip tone={DEPOSIT_STATUS_TONE[d.status]} label={t(`profile.record.status.deposit.${d.status}`, { defaultValue: d.status })} />
        </Box>
      ))}
    </Box>
  )
}

export const DepositDialog = ({ onClose }) => {
  const { t } = useTranslation()
  const info = useRequest(useCallback(() => walletApi.depositInfo(), []))
  const deposits = useRequest(useCallback(() => walletApi.deposits(), []))
  // 只有後端明確回覆不需 Memo 才隱藏；欄位缺漏時漏填 Memo 會無法入帳
  const memoRequired = info.data ? info.data.memoRequired !== false : false
  const addressLabel = memoRequired ? t('profile.deposit.address') : t('profile.deposit.addressDedicated')

  return (
    <Modal title={t('profile.wallet.deposit')} onClose={onClose}>
      <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
        <Typography sx={{ fontSize: 14, fontWeight: 500 }}>{t('common.currency')}</Typography>
        <CurrencySelect />
      </Box>
      {info.error && <Alert severity="error">{t('profile.deposit.loadFailed')}</Alert>}
      {info.data?.address && <AddressQrCode address={info.data.address} />}
      <Value
        label={info.data ? t('profile.deposit.addressWithNetwork', { label: addressLabel, network: info.data.network }) : t('profile.deposit.address')}
        value={info.data?.address}
        copyLabel={t('profile.deposit.copyAddress')}
        copiedLabel={t('profile.deposit.copiedAddress')}
      />
      {memoRequired && (
        <Value label={t('profile.deposit.memo')} value={info.data.memo} copyLabel={t('profile.deposit.copyMemo')} copiedLabel={t('profile.deposit.copiedMemo')} />
      )}
      <Box component="ul" sx={{ m: 0, pl: '18px', fontSize: 13, lineHeight: 1.7, color: tokens.textSecondary }}>
        <li>{t('profile.deposit.noteNetwork')}</li>
        {memoRequired && <li>{t('profile.deposit.noteMemo')}</li>}
        <li>{t('profile.deposit.noteCredit')}</li>
      </Box>
      {deposits.data && <RecentDeposits deposits={deposits.data} />}
      <ModalActions>
        <SecondaryButton onClick={onClose}>{t('common.close')}</SecondaryButton>
      </ModalActions>
    </Modal>
  )
}
