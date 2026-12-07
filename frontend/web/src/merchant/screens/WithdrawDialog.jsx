import { useState } from 'react'
import { Box, Button, Typography } from '@mui/material'
import { tokens } from 'src/theme/tokens'
import { merchantApi } from 'src/merchant/apis/merchant'
import { useSubmit } from 'src/merchant/hooks/useSubmit'
import { ConfirmDialog, CurrencyPicker, Field, Modal, ModalActions, PrimaryButton, SecondaryButton } from 'src/merchant/components/ui'
import { formatUnits, parseAmount, toUnits, truncateUnits } from 'src/merchant/utils/money'

const ADDRESS_PATTERN = /^T[1-9A-HJ-NP-Za-km-z]{33}$/
const MIN_AMOUNT = toUnits('10')
// TRC20 USDT 鏈上位數
const CHAIN_DECIMALS = 6

const withdrawError = (address, amount, available) => {
  if (address && !ADDRESS_PATTERN.test(address)) return '地址格式不正確（TRC20 地址為 T 開頭、34 碼）'
  if (!amount) return ''
  const units = parseAmount(amount)
  if (units === null || units <= 0n) return '請輸入有效數量'
  if ((amount.split('.')[1]?.length ?? 0) > CHAIN_DECIMALS) return `數量最多 ${CHAIN_DECIMALS} 位小數`
  if (units < MIN_AMOUNT) return '最低提幣數量為 10 USDT'
  if (units > available) return '超過可用餘額；掛單鎖定的額度需先下架解除鎖定'
  return ''
}

export const WithdrawDialog = ({ available, onClose, onDone }) => {
  const [address, setAddress] = useState('')
  const [amount, setAmount] = useState('')
  const [confirming, setConfirming] = useState(false)
  const { busy, submit } = useSubmit()
  const error = withdrawError(address, amount, available)
  const valid = Boolean(address && amount && !error)

  const withdraw = async () => {
    await submit(() => merchantApi.withdraw({ toAddress: address, amount }), '提幣申請已送出')
    onDone()
  }

  return (
    <Modal title="提幣" onClose={onClose}>
      <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
        <Typography sx={{ fontSize: 14, fontWeight: 500 }}>幣別</Typography>
        <CurrencyPicker />
      </Box>
      <Field id="mw-addr" label="提幣地址（TRC20）" placeholder="T 開頭、34 碼" value={address} onChange={(e) => setAddress(e.target.value.trim())} />
      <Field
        id="mw-amt"
        label="數量（USDT）"
        inputProps={{ inputMode: 'decimal' }}
        value={amount}
        onChange={(e) => setAmount(e.target.value.trim())}
        endAdornment={
          <Button sx={{ flexShrink: 0, bgcolor: tokens.primaryBg }} onClick={() => setAmount(truncateUnits(available, 2))}>全部可用</Button>
        }
      />
      <Box sx={{ display: 'flex', justifyContent: 'space-between', gap: '12px', fontSize: 13, color: tokens.textSecondary }}>
        <span>可用 {formatUnits(available)}（掛單鎖定不可提）</span>
        <span>最低 10 USDT；送出後由系統廣播上鏈</span>
      </Box>
      {error && <Typography role="alert" sx={{ fontSize: 13, color: tokens.danger }}>{error}</Typography>}
      <ModalActions>
        <SecondaryButton onClick={onClose}>取消</SecondaryButton>
        <PrimaryButton disabled={!valid || busy} onClick={() => setConfirming(true)}>送出提幣申請</PrimaryButton>
      </ModalActions>
      {confirming && (
        <ConfirmDialog
          title="確認提幣"
          items={[['提幣地址', address], ['數量', `${amount} USDT`]]}
          warning="請逐字核對地址。鏈上轉帳完成後無法撤回。"
          confirmLabel="確認提幣"
          busy={busy}
          onConfirm={withdraw}
          onClose={() => setConfirming(false)}
        />
      )}
    </Modal>
  )
}
