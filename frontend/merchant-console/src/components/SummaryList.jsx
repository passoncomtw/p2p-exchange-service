import { Box } from '@mui/material'
import { tokens } from 'src/theme/tokens'
import { monoSx } from 'src/theme/sx'

export const SummaryList = ({ items }) => (
  <Box component="dl" sx={{ m: 0, p: '14px 16px', bgcolor: tokens.bgPage, borderRadius: '12px', display: 'flex', flexDirection: 'column', gap: '10px', fontSize: 14 }}>
    {items.map(([label, value]) => (
      <Box key={label} sx={{ display: 'flex', justifyContent: 'space-between', gap: '12px' }}>
        <Box component="dt" sx={{ color: tokens.textMuted }}>{label}</Box>
        <Box component="dd" sx={{ m: 0, textAlign: 'right', wordBreak: 'break-all', ...monoSx }}>{value}</Box>
      </Box>
    ))}
  </Box>
)
