import { Box, Button, OutlinedInput, Typography } from '@mui/material'
import { tokens } from 'src/theme/tokens'

// 營運後台與商家後台共用的登入版面
export const AuthCard = ({ background, eyebrow, title, description, onSubmit, children }) => (
  <Box sx={{ minHeight: '100vh', display: 'flex', alignItems: 'center', justifyContent: 'center', p: '24px 16px', bgcolor: background }}>
    <Box
      component="form"
      noValidate
      onSubmit={onSubmit}
      sx={{ width: '100%', maxWidth: 420, bgcolor: tokens.bgCard, borderRadius: '16px', p: '32px 28px', display: 'flex', flexDirection: 'column', gap: '18px' }}
    >
      <Box sx={{ display: 'flex', flexDirection: 'column', gap: '6px' }}>
        <Typography component="span" sx={{ fontSize: 12, letterSpacing: '0.08em', color: tokens.textMuted }}>{eyebrow}</Typography>
        <Typography component="h1" sx={{ fontSize: 24, fontWeight: 700 }}>{title}</Typography>
        <Typography sx={{ fontSize: 14, lineHeight: 1.6, color: tokens.textSecondary }}>{description}</Typography>
      </Box>
      {children}
    </Box>
  </Box>
)

export const AuthField = ({ id, label, ...props }) => (
  <Box sx={{ display: 'flex', flexDirection: 'column', gap: '6px' }}>
    <Typography component="label" htmlFor={id} sx={{ fontSize: 14, fontWeight: 500 }}>{label}</Typography>
    <OutlinedInput id={id} sx={{ height: 46, fontSize: 16, '& input': { px: '12px' } }} {...props} />
  </Box>
)

export const AuthError = ({ children }) =>
  children ? <Typography role="alert" sx={{ fontSize: 13, color: tokens.danger }}>{children}</Typography> : null

export const AuthSubmit = (props) => (
  <Button type="submit" variant="contained" fullWidth sx={{ minHeight: 50, borderRadius: '12px', fontSize: 16, fontWeight: 500 }} {...props} />
)

export const AuthNote = ({ children }) => (
  <Typography sx={{ fontSize: 12, lineHeight: 1.6, color: tokens.textMuted }}>{children}</Typography>
)
