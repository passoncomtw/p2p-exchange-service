import { Box, Typography } from '@mui/material'
import { formatUsdt } from 'src/utils/format'
import { tokens, fontFamily } from 'src/theme/tokens'

const percentOf = (part, whole) => (whole > 0 ? `${(Number(part) / whole) * 100}%` : '0%')

// 已成交（深色）、保留中（橘色）與剩餘（底色）的比例條，下方列出三個數量
export const QuotaBar = ({ sold, reserved, remaining }) => {
  const whole = Number(sold) + Number(reserved) + Number(remaining)
  return (
    <Box sx={{ display: 'flex', flexDirection: 'column', gap: '6px', minWidth: 220 }}>
      <Box aria-hidden="true" sx={{ display: 'flex', height: 8, borderRadius: '4px', overflow: 'hidden', bgcolor: tokens.quotaTrack }}>
        <Box sx={{ width: percentOf(sold, whole), bgcolor: tokens.textPrimary }} />
        <Box sx={{ width: percentOf(reserved, whole), bgcolor: tokens.sidebarBadge }} />
      </Box>
      <Typography sx={{ fontSize: 12, color: tokens.textSecondary, fontFamily: fontFamily.mono }}>
        {`${formatUsdt(sold)} / ${formatUsdt(reserved)} / ${formatUsdt(remaining)}`}
      </Typography>
    </Box>
  )
}
