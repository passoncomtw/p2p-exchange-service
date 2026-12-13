import { Box } from '@mui/material'
import { tokens } from 'src/theme/tokens'

const baseSx = {
  display: 'inline-flex',
  alignItems: 'center',
  justifyContent: 'center',
  minHeight: 44,
  px: '18px',
  py: 0,
  border: 0,
  borderRadius: '10px',
  fontFamily: 'inherit',
  fontSize: 15,
  fontWeight: 400,
  lineHeight: 'normal',
  textDecoration: 'none',
  cursor: 'pointer',
  '&:disabled': { cursor: 'not-allowed' },
}

const VARIANTS = {
  primary: { bgcolor: tokens.primary, color: tokens.bgCard, fontWeight: 500, '&:disabled': { cursor: 'not-allowed', bgcolor: tokens.primaryDisabled } },
  secondary: { bgcolor: tokens.bgCard, color: tokens.textPrimary, border: `1px solid ${tokens.borderStrong}` },
  danger: { bgcolor: tokens.bgCard, color: tokens.danger, border: `1px solid ${tokens.dangerBorder}` },
  text: { bgcolor: 'transparent', color: tokens.primary },
}

const button = (variant) => ({ sx, ...props }) => (
  <Box component="button" type="button" sx={{ ...baseSx, ...VARIANTS[variant], ...sx }} {...props} />
)

export const PrimaryButton = button('primary')
export const SecondaryButton = button('secondary')
export const DangerButton = button('danger')
export const TextButton = button('text')

// 表格列內的小按鈕
export const rowButtonSx = { minHeight: 38, px: '12px', borderRadius: '8px', fontSize: 13 }
