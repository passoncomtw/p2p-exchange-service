import { Box, Typography } from '@mui/material'
import { tokens, radius } from 'src/theme/tokens'

export const InfoGrid = ({ items, sx }) => (
  <Box
    sx={{
      p: '14px 16px',
      bgcolor: tokens.bgPage,
      borderRadius: `${radius.md}px`,
      display: 'grid',
      gridTemplateColumns: 'repeat(auto-fit, minmax(min(180px, 100%), 1fr))',
      gap: '12px',
      ...sx,
    }}
  >
    {items.map(({ label, value }) => (
      <Box key={label} sx={{ minWidth: 0 }}>
        <Typography sx={{ fontSize: 12, color: tokens.textMuted }}>{label}</Typography>
        <Box sx={{ fontSize: 14, wordBreak: 'break-all' }}>{value}</Box>
      </Box>
    ))}
  </Box>
)
