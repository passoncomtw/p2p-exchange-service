import { Box, OutlinedInput, Typography } from '@mui/material'
import { tokens } from 'src/theme/tokens'
import { monoSx } from 'src/theme/sx'

export const Field = ({ id, label, hint, ...props }) => (
  <Box sx={{ display: 'flex', flexDirection: 'column', gap: '6px', minWidth: 0 }}>
    <Typography component="label" htmlFor={id} sx={{ fontSize: 14, fontWeight: 500 }}>{label}</Typography>
    <OutlinedInput id={id} autoComplete="off" sx={{ height: 46, bgcolor: tokens.bgCard, ...monoSx }} {...props} />
    {hint && <Typography sx={{ fontSize: 12, color: tokens.textMuted }}>{hint}</Typography>}
  </Box>
)
