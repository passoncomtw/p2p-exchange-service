import { useState } from 'react'
import { Box, Button, Typography } from '@mui/material'
import { useTranslation } from 'react-i18next'
import { tokens } from 'src/theme/tokens'
import { walletApi } from 'src/apis/wallet'
import { SUBMIT_RESULT, useSubmit } from 'src/hooks/useSubmit'
import { PrimaryButton, SecondaryButton } from 'src/components/Buttons'
import { ConfirmDialog } from 'src/components/ConfirmDialog'
import { CurrencySelect } from 'src/components/CurrencySelect'
import { Field } from 'src/components/Field'
import { Modal, ModalActions } from 'src/components/Modal'
import { formatUnits, parseAmount, toUnits, truncateUnits } from 'src/utils/money'
import { isTotpCode } from 'src/utils/totp'

const ADDRESS_PATTERN = /^T[1-9A-HJ-NP-Za-km-z]{33}$/
const MIN_AMOUNT = toUnits('10')
// TRC20 USDT 鏈上位數
const CHAIN_DECIMALS = 6

// 回傳 [i18n key, 參數]，無錯誤時回傳 null
const withdrawError = (address, amount, available) => {
  if (address && !ADDRESS_PATTERN.test(address)) return ['address']
  if (!amount) return null
  const units = parseAmount(amount)
  if (units === null || units <= 0n) return ['amount']
  if ((amount.split('.')[1]?.length ?? 0) > CHAIN_DECIMALS) return ['decimals', { count: CHAIN_DECIMALS }]
  if (units < MIN_AMOUNT) return ['minimum']
  if (units > available) return ['overAvailable']
  return null
}

export const WithdrawDialog = ({ available, onClose, onDone }) => {
  const { t } = useTranslation()
  const [address, setAddress] = useState('')
  const [amount, setAmount] = useState('')
  const [confirming, setConfirming] = useState(false)
  const [totpCode, setTotpCode] = useState('')
  const { busy, submit } = useSubmit()
  const error = withdrawError(address, amount, available)
  const valid = Boolean(address && amount && !error)

  // 驗證碼錯誤、鎖定或餘額不足時後端明確拒絕且未建立申請：留在確認視窗重新輸入驗證碼；
  // 成功或無法確認結果時關閉並重新整理紀錄，避免重複送出
  const withdraw = async () => {
    const result = await submit(() => walletApi.withdraw({ toAddress: address, amount, totpCode }), t('profile.withdraw.done'))
    if (result === SUBMIT_RESULT.rejected) {
      setTotpCode('')
      return
    }
    if (result !== SUBMIT_RESULT.ignored) onDone()
  }

  const closeConfirm = () => {
    setConfirming(false)
    setTotpCode('')
  }

  return (
    <Modal title={t('profile.wallet.withdraw')} onClose={onClose}>
      <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
        <Typography sx={{ fontSize: 14, fontWeight: 500 }}>{t('common.currency')}</Typography>
        <CurrencySelect />
      </Box>
      <Field id="mw-addr" label={t('profile.withdraw.addressLabel')} placeholder={t('profile.withdraw.addressPlaceholder')} value={address} onChange={(e) => setAddress(e.target.value.trim())} />
      <Field
        id="mw-amt"
        label={t('profile.withdraw.amountLabel')}
        inputProps={{ inputMode: 'decimal' }}
        value={amount}
        onChange={(e) => setAmount(e.target.value.trim())}
        endAdornment={
          <Button sx={{ flexShrink: 0, bgcolor: tokens.primaryBg }} onClick={() => setAmount(truncateUnits(available, 2))}>{t('profile.withdraw.all')}</Button>
        }
      />
      <Box sx={{ display: 'flex', justifyContent: 'space-between', gap: '12px', fontSize: 13, color: tokens.textSecondary }}>
        <span>{t('profile.withdraw.availableHint', { amount: formatUnits(available) })}</span>
        <span>{t('profile.withdraw.minimumHint')}</span>
      </Box>
      {error && <Typography role="alert" sx={{ fontSize: 13, color: tokens.danger }}>{t(`profile.withdraw.error.${error[0]}`, error[1])}</Typography>}
      <ModalActions>
        <SecondaryButton onClick={onClose}>{t('common.cancel')}</SecondaryButton>
        <PrimaryButton disabled={!valid || busy} onClick={() => setConfirming(true)}>{t('profile.withdraw.submit')}</PrimaryButton>
      </ModalActions>
      {confirming && (
        <ConfirmDialog
          title={t('profile.withdraw.confirmTitle')}
          items={[[t('profile.withdraw.address'), address], [t('profile.withdraw.amount'), `${amount} USDT`]]}
          warning={t('profile.withdraw.warning')}
          confirmLabel={t('profile.withdraw.confirm')}
          busy={busy}
          confirmDisabled={!isTotpCode(totpCode)}
          onConfirm={withdraw}
          onClose={closeConfirm}
        >
          <Field
            id="mw-totp"
            label={t('profile.withdraw.totpLabel')}
            placeholder={t('profile.withdraw.totpPlaceholder')}
            inputProps={{ inputMode: 'numeric', maxLength: 6, autoComplete: 'one-time-code' }}
            value={totpCode}
            onChange={(e) => setTotpCode(e.target.value.trim())}
          />
        </ConfirmDialog>
      )}
    </Modal>
  )
}
