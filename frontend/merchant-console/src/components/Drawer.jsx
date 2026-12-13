import { useTranslation } from 'react-i18next'
import { Box, Drawer as MuiDrawer } from '@mui/material'
import { CloseIcon } from 'src/components/Icons'
import { tokens } from 'src/theme/tokens'

export const Drawer = ({ label, heading, headingAlign = 'center', width = 480, onClose, children }) => {
  const { t } = useTranslation()

  return (
    <MuiDrawer
      anchor="right"
      open
      onClose={onClose}
      slotProps={{
        backdrop: { sx: { bgcolor: tokens.backdrop } },
        paper: { role: 'dialog', 'aria-label': label, sx: { width: '100%', maxWidth: width, p: '24px', gap: '18px', boxShadow: 'none' } },
      }}
    >
      <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: headingAlign, gap: '12px' }}>
        {heading}
        <Box
          component="button"
          type="button"
          aria-label={t('common.close')}
          onClick={onClose}
          sx={{ width: 44, height: 44, flexShrink: 0, p: 0, border: 0, bgcolor: 'transparent', color: tokens.textPrimary, display: 'flex', alignItems: 'center', justifyContent: 'center', cursor: 'pointer' }}
        >
          <CloseIcon />
        </Box>
      </Box>
      {children}
    </MuiDrawer>
  )
}
