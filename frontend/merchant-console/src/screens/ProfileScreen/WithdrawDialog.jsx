import { useCallback, useRef, useState } from 'react'
import { Alert, Box, Button, Typography } from '@mui/material'
import { useTranslation } from 'react-i18next'
import { tokens } from 'src/theme/tokens'
import { walletApi } from 'src/apis/wallet'
import { useRequest } from 'console-web/hooks/useRequest'
import { SUBMIT_RESULT, useSubmit } from 'src/hooks/useSubmit'
import { PrimaryButton, SecondaryButton } from 'src/components/Buttons'
import { ConfirmDialog } from 'src/components/ConfirmDialog'
import { CurrencySelect } from 'src/components/CurrencySelect'
import { Field } from 'src/components/Field'
import { Modal, ModalActions } from 'src/components/Modal'
import { SummaryList } from 'src/components/SummaryList'
import { formatUnits, parseAmount, toUnits, truncateUnits } from 'src/utils/money'
import { isTotpCode } from 'src/utils/totp'

const ADDRESS_PATTERN = /^T[1-9A-HJ-NP-Za-km-z]{33}$/
// TRC20 USDT 鏈上位數；超過的零頭一律拒絕
const CHAIN_DECIMALS = 6
const HTTP_CONFLICT = 409

// 回傳 [i18n key, 參數]，無錯誤時回傳 null
const withdrawError = (address, amount, available, fee, min) => {
  if (address && !ADDRESS_PATTERN.test(address)) return ['address']
  if (!amount) return null
  const units = parseAmount(amount)
  if (units === null || units <= 0n) return ['amount']
  if ((amount.split('.')[1]?.length ?? 0) > CHAIN_DECIMALS) return ['decimals', { count: CHAIN_DECIMALS }]
  if (units < min || units <= fee) return ['minimum', { min: formatUnits(min) }]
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
  const info = useRequest(useCallback(() => walletApi.withdrawInfo(), []))
  const feeChanged = useRef(false)
  const [feeNotice, setFeeNotice] = useState(false)

  const fee = info.data ? toUnits(info.data.fee) : null
  const min = info.data ? toUnits(info.data.minAmount) : null
  const error = fee === null ? null : withdrawError(address, amount, available, fee, min)
  const valid = Boolean(fee !== null && address && amount && !error)
  const receive = valid ? parseAmount(amount) - fee : null

  // 驗證碼錯誤、鎖定或餘額不足時後端明確拒絕且未建立申請：留在確認視窗重新輸入驗證碼；
  // 手續費已變更（409）時回到輸入畫面並重新取費，使用者確認新費用後才能再送出（驗證碼已使用，需重新輸入）；
  // 成功或無法確認結果時關閉並重新整理紀錄，避免重複送出
  const withdraw = async () => {
    feeChanged.current = false
    setFeeNotice(false)
    const result = await submit(async () => {
      try {
        await walletApi.withdraw({ toAddress: address, amount, expectedFee: info.data.fee, totpCode })
      } catch (e) {
        feeChanged.current = e.response?.status === HTTP_CONFLICT
        throw e
      }
    }, t('profile.withdraw.done'))
    if (result === SUBMIT_RESULT.rejected) {
      setTotpCode('')
      if (feeChanged.current) {
        setConfirming(false)
        setFeeNotice(true)
        info.reload()
      }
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
        {min !== null && <span>{t('profile.withdraw.minimumHint', { min: formatUnits(min) })}</span>}
      </Box>
      {error && <Typography role="alert" sx={{ fontSize: 13, color: tokens.danger }}>{t(`profile.withdraw.error.${error[0]}`, error[1])}</Typography>}
      {feeNotice && <Alert severity="warning">{t('profile.withdraw.feeChanged')}</Alert>}
      {info.error && <Alert severity="error">{t('profile.withdraw.infoFailed')}</Alert>}
      {info.loading && !info.data && <Typography sx={{ fontSize: 13, color: tokens.textMuted }}>{t('profile.withdraw.infoLoading')}</Typography>}
      {fee !== null && (
        <SummaryList
          items={[
            [t('profile.withdraw.feeLabel'), `${formatUnits(fee)} USDT`],
            [t('profile.withdraw.receiveLabel'), receive === null ? '—' : `${truncateUnits(receive, CHAIN_DECIMALS)} USDT`],
          ]}
        />
      )}
      <Typography sx={{ fontSize: 12, lineHeight: 1.6, color: tokens.textMuted }}>{t('profile.withdraw.reviewNote')}</Typography>
      <ModalActions>
        <SecondaryButton onClick={onClose}>{t('common.cancel')}</SecondaryButton>
        <PrimaryButton disabled={!valid || busy} onClick={() => setConfirming(true)}>{t('profile.withdraw.submit')}</PrimaryButton>
      </ModalActions>
      {confirming && (
        <ConfirmDialog
          title={t('profile.withdraw.confirmTitle')}
          items={[
            [t('profile.withdraw.address'), address],
            [t('profile.withdraw.amount'), `${amount} USDT`],
            [t('profile.withdraw.fee'), `${info.data.fee} USDT`],
            [t('profile.withdraw.receive'), `${truncateUnits(receive, CHAIN_DECIMALS)} USDT`],
          ]}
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
