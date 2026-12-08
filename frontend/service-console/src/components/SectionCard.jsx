import { Paper, Typography } from '@mui/material'

export const SectionCard = ({ title, children, sx }) => (
  <Paper variant="outlined" sx={{ p: '20px 24px', display: 'flex', flexDirection: 'column', gap: '16px', ...sx }}>
    {title && <Typography component="h2" sx={{ fontSize: 17, fontWeight: 600 }}>{title}</Typography>}
    {children}
  </Paper>
)
