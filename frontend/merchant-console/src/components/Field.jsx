import { Box } from '@mui/material'
import { tokens } from 'src/theme/tokens'
import { monoSx } from 'src/theme/sx'

export const labelSx = { fontSize: 14, fontWeight: 500 }

export const inputSx = {
  boxSizing: 'content-box',
  height: 46,
  px: '12px',
  py: 0,
  minWidth: 0,
  border: `1px solid ${tokens.borderStrong}`,
  borderRadius: '10px',
  bgcolor: tokens.bgCard,
  fontSize: 16,
  ...monoSx,
}

export const TextInput = ({ sx, ...props }) => <Box component="input" autoComplete="off" sx={{ ...inputSx, ...sx }} {...props} />

export const Field = ({ id, label, hint, ...props }) => (
  <Box sx={{ display: 'flex', flexDirection: 'column', gap: '6px', minWidth: 0 }}>
    <Box component="label" htmlFor={id} sx={labelSx}>{label}</Box>
    <TextInput id={id} {...props} />
    {hint && <Box component="span" sx={{ fontSize: 12, color: tokens.textMuted }}>{hint}</Box>}
  </Box>
)
