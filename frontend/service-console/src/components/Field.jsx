import { useId } from 'react'
import { Box, OutlinedInput, Typography } from '@mui/material'
import { tokens } from 'src/theme/tokens'

const singleLineSx = { height: 44, fontSize: 15, '& input': { px: '12px' } }
const multilineSx = { p: '10px 12px', fontSize: 14 }

// 表單欄位：標籤在輸入框上方
export const Field = ({ label, error, helperText, labelSx, sx, ...inputProps }) => {
  const id = useId()
  const helperId = helperText ? `${id}-helper` : undefined

  return (
    <Box sx={{ display: 'flex', flexDirection: 'column', gap: '6px', ...sx }}>
      <Typography component="label" htmlFor={id} sx={{ fontSize: 14, fontWeight: 500, ...labelSx }}>{label}</Typography>
      <OutlinedInput id={id} aria-describedby={helperId} error={Boolean(error)} sx={inputProps.multiline ? multilineSx : singleLineSx} {...inputProps} />
      {helperText && <Typography id={helperId} sx={{ fontSize: 12, color: error ? tokens.danger : tokens.textMuted }}>{helperText}</Typography>}
    </Box>
  )
}
