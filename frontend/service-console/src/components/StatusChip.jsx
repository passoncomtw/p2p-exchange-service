import { Chip } from '@mui/material'
import { tokens } from 'src/theme/tokens'

const TONES = {
  success: { bgcolor: tokens.successBg, color: tokens.success },
  warning: { bgcolor: tokens.warningBg, color: tokens.warning },
  danger: { bgcolor: tokens.dangerBg, color: tokens.danger },
  alert: { bgcolor: tokens.alertBg, color: tokens.alert },
  sell: { bgcolor: tokens.sellBg, color: tokens.sell },
  buy: { bgcolor: tokens.buyBg, color: tokens.buy },
  info: { bgcolor: tokens.primaryBg, color: tokens.primary },
  neutral: { bgcolor: tokens.bgSubtle, color: tokens.textSecondary },
  waiting: { bgcolor: tokens.waitingBg, color: tokens.warning },
  incomplete: { bgcolor: tokens.dangerBg, color: tokens.dangerDeep },
}

export const StatusChip = ({ tone, label }) => (
  <Chip label={label} size="small" sx={{ ...(TONES[tone] ?? TONES.neutral), width: 'fit-content' }} />
)
