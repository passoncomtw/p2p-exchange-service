import { Box, Dialog } from '@mui/material'
import { tokens } from 'src/theme/tokens'

export const Modal = ({ title, label, onClose, children, maxWidth = 440, gap = '14px' }) => (
  <Dialog
    open
    onClose={onClose}
    aria-label={label ?? title}
    slotProps={{
      backdrop: { sx: { bgcolor: tokens.backdrop } },
      paper: { sx: { width: 'calc(100% - 32px)', maxWidth, m: '16px', p: '24px', display: 'flex', flexDirection: 'column', gap, borderRadius: '16px', boxShadow: 'none' } },
    }}
  >
    <Box component="h2" sx={{ m: 0, fontSize: 20, fontWeight: 700 }}>{title}</Box>
    {children}
  </Dialog>
)

export const ModalActions = ({ children }) => (
  <Box sx={{ display: 'flex', flexWrap: 'wrap', justifyContent: 'flex-end', gap: '10px' }}>{children}</Box>
)
