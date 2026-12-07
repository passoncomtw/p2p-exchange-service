import { Chip } from '@mui/material'
import { tokens } from 'src/theme/tokens'

const TONES = {
  success: { bgcolor: tokens.successBg, color: tokens.success },
  warning: { bgcolor: tokens.warningBg, color: tokens.warning },
  danger: { bgcolor: tokens.dangerBg, color: tokens.danger },
  info: { bgcolor: tokens.primaryBg, color: tokens.primary },
  overdue: { bgcolor: tokens.overdueBg, color: tokens.overdue },
  neutral: { bgcolor: tokens.bgSubtle, color: tokens.textSecondary },
}

export const StatusChip = ({ tone, label }) => (
  <Chip label={label} size="small" sx={{ ...(TONES[tone] ?? TONES.neutral), width: 'fit-content' }} />
)
