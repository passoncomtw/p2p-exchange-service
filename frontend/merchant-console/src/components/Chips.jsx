import { useTranslation } from 'react-i18next'
import { Box } from '@mui/material'
import { tokens } from 'src/theme/tokens'

const TONES = {
  success: [tokens.successBg, tokens.success],
  warning: [tokens.warningBg, tokens.warning],
  danger: [tokens.dangerBg, tokens.danger],
  info: [tokens.primaryBg, tokens.primary],
  overdue: [tokens.overdueBg, tokens.overdue],
  neutral: [tokens.bgSubtle, tokens.textSecondary],
  sell: [tokens.sellBg, tokens.sellText],
  buy: [tokens.buyBg, tokens.buyText],
}

export const StatusChip = ({ tone, label }) => {
  const [bgcolor, color] = TONES[tone] ?? TONES.neutral
  return (
    <Box component="span" sx={{ display: 'inline-flex', alignItems: 'center', height: 24, px: '9px', borderRadius: '6px', fontSize: 12, fontWeight: 500, whiteSpace: 'nowrap', bgcolor, color }}>
      {label}
    </Box>
  )
}

// 掛單與訂單的類型（以商戶角度的賣幣、買幣）
export const TypeChip = ({ type }) => {
  const { t } = useTranslation()
  return <StatusChip tone={type} label={t(`common.type.${type}`)} />
}
