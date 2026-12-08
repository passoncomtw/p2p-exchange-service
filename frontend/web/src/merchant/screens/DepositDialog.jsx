import { useCallback } from 'react'
import { Alert, Box, Typography } from '@mui/material'
import { useRequest } from 'src/hooks/useRequest'
import { tokens } from 'src/theme/tokens'
import { merchantApi } from 'src/merchant/apis/merchant'
import { CurrencyPicker, Modal, ModalActions, SecondaryButton } from 'src/merchant/components/ui'
import { EMPTY } from 'src/merchant/utils/money'
import { monoSx } from 'src/merchant/theme'

const Value = ({ label, value }) => (
  <Box sx={{ p: '12px 14px', bgcolor: tokens.bgPage, borderRadius: '10px' }}>
    <Typography sx={{ fontSize: 12, color: tokens.textMuted }}>{label}</Typography>
    <Typography sx={{ fontSize: 14, wordBreak: 'break-all', ...monoSx }}>{value ?? EMPTY}</Typography>
  </Box>
)

export const DepositDialog = ({ onClose }) => {
  const info = useRequest(useCallback(() => merchantApi.depositInfo(), []))

  return (
    <Modal title="充值" onClose={onClose}>
      <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
        <Typography sx={{ fontSize: 14, fontWeight: 500 }}>幣別</Typography>
        <CurrencyPicker />
      </Box>
      <Box role="img" aria-label="充值地址 QR Code" sx={{ alignSelf: 'center', width: 168, height: 168, flexShrink: 0, border: `1.5px dashed ${tokens.textDisabled}`, borderRadius: '12px', display: 'flex', alignItems: 'center', justifyContent: 'center', fontSize: 13, color: tokens.textMuted }}>
        QR Code 尚未提供
      </Box>
      {info.error && <Alert severity="error">無法取得充值資訊，充值功能可能尚未開放。</Alert>}
      <Value label={`TRC20 充值地址${info.data ? `（${info.data.network}）` : ''}`} value={info.data?.address} />
      <Value label="Memo（轉帳時必須填寫）" value={info.data?.memo} />
      <Box component="ul" sx={{ m: 0, pl: '18px', fontSize: 13, lineHeight: 1.7, color: tokens.textSecondary }}>
        <li>只支援 TRC20 網路的 USDT，其他幣種或網路無法找回</li>
        <li>未帶 Memo 的轉帳無法自動入帳</li>
        <li>鏈上確認後自動計入可用餘額</li>
      </Box>
      <ModalActions>
        <SecondaryButton onClick={onClose}>關閉</SecondaryButton>
      </ModalActions>
    </Modal>
  )
}
