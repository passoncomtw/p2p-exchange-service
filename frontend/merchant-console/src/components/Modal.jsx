import { Box, Dialog, Typography } from '@mui/material'

export const Modal = ({ title, onClose, children, maxWidth = 440 }) => (
  <Dialog
    open
    onClose={onClose}
    aria-label={typeof title === 'string' ? title : undefined}
    slotProps={{ paper: { sx: { width: '100%', maxWidth, m: '16px', p: '24px', gap: '14px', borderRadius: '16px' } } }}
  >
    <Typography component="h2" sx={{ fontSize: 20, fontWeight: 700 }}>{title}</Typography>
    {children}
  </Dialog>
)

export const ModalActions = ({ children }) => (
  <Box sx={{ display: 'flex', flexWrap: 'wrap', justifyContent: 'flex-end', gap: '10px' }}>{children}</Box>
)
