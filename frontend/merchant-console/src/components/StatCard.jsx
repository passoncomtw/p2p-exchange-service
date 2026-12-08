import { Paper, Typography } from '@mui/material'
import { tokens, radius } from 'src/theme/tokens'
import { monoSx } from 'src/theme/sx'

export const StatCard = ({ label, value, note, dark }) => (
  <Paper
    variant="outlined"
    sx={{ p: '20px', display: 'flex', flexDirection: 'column', gap: '6px', borderRadius: `${radius.lg}px`, ...(dark && { bgcolor: tokens.textPrimary, color: tokens.bgCard, borderColor: tokens.textPrimary }) }}
  >
    <Typography sx={{ fontSize: 13, color: dark ? tokens.sidebarTagline : tokens.textMuted }}>{label}</Typography>
    <Typography sx={{ fontSize: 28, fontWeight: 600, wordBreak: 'break-all', ...monoSx }}>{value}</Typography>
    {note && <Typography sx={{ fontSize: 12, color: tokens.textMuted }}>{note}</Typography>}
  </Paper>
)
