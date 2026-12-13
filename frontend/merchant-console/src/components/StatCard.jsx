import { Box } from '@mui/material'
import { cardSx } from 'src/components/DataTable'
import { tokens } from 'src/theme/tokens'
import { monoSx } from 'src/theme/sx'

export const StatCard = ({ label, value, dark }) => (
  <Box sx={{ ...cardSx, p: '20px', display: 'flex', flexDirection: 'column', gap: '6px', ...(dark && { bgcolor: tokens.textPrimary, color: tokens.bgCard, borderColor: tokens.textPrimary }) }}>
    <Box component="span" sx={{ fontSize: 13, color: dark ? tokens.sidebarTagline : tokens.textMuted }}>{label}</Box>
    <Box component="span" sx={{ fontSize: 28, fontWeight: 600, wordBreak: 'break-all', ...monoSx }}>{value}</Box>
  </Box>
)
