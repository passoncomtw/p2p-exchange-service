import { useCallback, useState } from 'react'
import { Alert, Box } from '@mui/material'
import { useTranslation } from 'react-i18next'
import { useRequest } from 'console-web/hooks/useRequest'
import { walletApi } from 'src/apis/wallet'
import { PrimaryButton, SecondaryButton } from 'src/components/Buttons'
import { CurrencySelect } from 'src/components/CurrencySelect'
import { labelSx, TextInput } from 'src/components/Field'
import { Modal, ModalActions } from 'src/components/Modal'
import { SUBMIT_RESULT, useSubmit } from 'src/hooks/useSubmit'
import { tokens } from 'src/theme/tokens'
import { monoSx } from 'src/theme/sx'
import { formatUnits, parseAmount, toUnits, truncateUnits } from 'src/utils/money'
import { isTotpCode } from 'src/utils/totp'

const ADDRESS_PATTERN = /^T[1-9A-HJ-NP-Za-km-z]{33}$/
// TRC20 USDT 鏈上位數；超過的零頭一律拒絕
const CHAIN_DECIMALS = 6
const HTTP_CONFLICT = 409

// 回傳 [i18n key, 參數]，無錯誤時回傳 null；fees 為平台手續費加鏈上網路費
const withdrawError = (address, amount, available, fees, min) => {
  if (address && !ADDRESS_PATTERN.test(address)) return ['address']
  if (!amount) return null
  const units = parseAmount(amount)
  if (units === null || units <= 0n) return ['amount']
  if ((amount.split('.')[1]?.length ?? 0) > CHAIN_DECIMALS) return ['decimals', { count: CHAIN_DECIMALS }]
  if (units < min || units <= fees) return ['minimum', { min: formatUnits(min) }]
  if (units > available) return ['overAvailable']
  return null
}

export const WithdrawDialog = ({ available, onClose, onDone }) => {
  const { t } = useTranslation()
  const [address, setAddress] = useState('')
  const [amount, setAmount] = useState('')
  const [totpCode, setTotpCode] = useState('')
  const [feeNotice, setFeeNotice] = useState(false)
  const { busy, submit } = useSubmit()
  const info = useRequest(useCallback(() => walletApi.withdrawInfo(), []))

  const fee = info.data ? toUnits(info.data.fee) : null
  const networkFee = info.data ? toUnits(info.data.networkFee) : null
  const min = info.data ? toUnits(info.data.minAmount) : null
  const error = fee === null ? null : withdrawError(address, amount, available, fee + networkFee, min)
  const valid = Boolean(fee !== null && address && amount && !error)
  const units = valid ? toUnits(amount) : null
  const canSubmit = valid && isTotpCode(totpCode)

  // 手續費或網路費已變更（409）時重新取費，使用者看到新費用後再送出；
  // 其他拒絕（例如驗證碼錯誤）保留表單；驗證碼一律清空，因為已送出的驗證碼不能重複使用；成功或無法確認結果時關閉並重新整理紀錄，避免重複送出
  const withdraw = async () => {
    let feeChanged = false
    setFeeNotice(false)
    const result = await submit(async () => {
      try {
        await walletApi.withdraw({ toAddress: address, amount, expectedFee: info.data.fee, expectedNetworkFee: info.data.networkFee, totpCode })
      } catch (e) {
        feeChanged = e.response?.status === HTTP_CONFLICT
        throw e
      }
    }, t('profile.withdraw.done'))
    if (result === SUBMIT_RESULT.rejected) {
      setTotpCode('')
      if (feeChanged) {
        setFeeNotice(true)
        info.reload()
      }
      return
    }
    if (result !== SUBMIT_RESULT.ignored) onDone()
  }

  return (
    <Modal title={t('profile.wallet.withdraw')} onClose={busy ? undefined : onClose}>
      <Box sx={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: '12px' }}>
        <Box component="span" sx={labelSx}>{t('common.currency')}</Box>
        <CurrencySelect />
      </Box>
      <Box component="label" htmlFor="mw-addr" sx={labelSx}>{t('profile.withdraw.addressLabel')}</Box>
      <TextInput id="mw-addr" placeholder={t('profile.withdraw.addressPlaceholder')} value={address} onChange={(e) => setAddress(e.target.value.trim())} sx={{ fontSize: 14 }} />
      <Box component="label" htmlFor="mw-amt" sx={labelSx}>{t('profile.withdraw.amountLabel')}</Box>
      <Box sx={{ display: 'flex', gap: '8px' }}>
        <TextInput id="mw-amt" inputMode="decimal" value={amount} onChange={(e) => setAmount(e.target.value.trim())} sx={{ flex: 1 }} />
        <SecondaryButton sx={{ minHeight: 46, px: '14px', border: 0, bgcolor: tokens.primaryBg, color: tokens.primary, fontSize: 14 }} onClick={() => setAmount(truncateUnits(available, 2))}>
          {t('profile.withdraw.all')}
        </SecondaryButton>
      </Box>
      <Box sx={{ display: 'flex', justifyContent: 'space-between', fontSize: 13, color: tokens.textSecondary }}>
        <span>{t('profile.withdraw.available')} <Box component="span" sx={monoSx}>{formatUnits(available)}</Box>{t('profile.withdraw.lockedNote')}</span>
        {fee !== null && <span>{t('profile.withdraw.feeNote', { fee: formatUnits(fee), networkFee: formatUnits(networkFee) })}</span>}
      </Box>
      {units !== null && (
        <Box sx={{ display: 'flex', justifyContent: 'space-between', fontSize: 14 }}>
          <span>{t('profile.withdraw.receive')}</span>
          <Box component="span" sx={{ ...monoSx, fontWeight: 600 }}>{formatUnits(units - fee - networkFee)} USDT</Box>
        </Box>
      )}
      <Box component="label" htmlFor="mw-totp" sx={labelSx}>{t('profile.withdraw.totpLabel')}</Box>
      <TextInput
        id="mw-totp"
        inputMode="numeric"
        autoComplete="one-time-code"
        maxLength={6}
        placeholder={t('profile.withdraw.totpPlaceholder')}
        value={totpCode}
        onChange={(e) => setTotpCode(e.target.value.replace(/\D/g, ''))}
      />
      {error && <Box component="p" role="alert" sx={{ m: 0, fontSize: 13, color: tokens.danger }}>{t(`profile.withdraw.error.${error[0]}`, error[1])}</Box>}
      {feeNotice && <Alert severity="warning">{t('profile.withdraw.feeChanged')}</Alert>}
      {info.error && <Alert severity="error">{t('profile.withdraw.infoFailed')}</Alert>}
      <ModalActions>
        <SecondaryButton disabled={busy} onClick={onClose}>{t('common.cancel')}</SecondaryButton>
        <PrimaryButton disabled={!canSubmit || busy} onClick={withdraw}>{t('profile.withdraw.submit')}</PrimaryButton>
      </ModalActions>
    </Modal>
  )
}
