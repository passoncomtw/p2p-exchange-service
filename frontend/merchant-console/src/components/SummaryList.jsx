import { Box } from '@mui/material'
import { tokens } from 'src/theme/tokens'
import { monoSx } from 'src/theme/sx'

// items: [{ label, value, mono, bold }]
export const SummaryList = ({ items }) => (
  <Box component="dl" sx={{ m: 0, p: '14px 16px', bgcolor: tokens.bgPage, borderRadius: '12px', display: 'flex', flexDirection: 'column', gap: '10px', fontSize: 14 }}>
    {items.map(({ label, value, mono, bold }) => (
      <Box key={label} sx={{ display: 'flex', justifyContent: 'space-between', gap: '12px' }}>
        <Box component="dt" sx={{ color: tokens.textMuted }}>{label}</Box>
        <Box component="dd" sx={{ m: 0, textAlign: 'right', fontWeight: bold ? 600 : 400, ...(mono && monoSx) }}>{value}</Box>
      </Box>
    ))}
  </Box>
)
