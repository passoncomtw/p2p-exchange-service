import { NavLink } from 'react-router'
import { useSelector } from 'react-redux'
import { useTranslation } from 'react-i18next'
import { Box, Typography } from '@mui/material'
import { NAV_ITEMS } from 'src/layout/navItems'
import { selectRole } from 'src/hooks/usePermission'
import { canView } from 'src/utils/permissions'
import { tokens, radius } from 'src/theme/tokens'

const navLinkSx = {
  minHeight: 44,
  px: '12px',
  borderRadius: `${radius.sm}px`,
  display: 'flex',
  alignItems: 'center',
  fontSize: 15,
  textDecoration: 'none',
  color: tokens.sidebarText,
  '&:hover': { bgcolor: tokens.sidebarHover },
  '&.active': { bgcolor: tokens.sidebarActive, color: tokens.sidebarTextActive, fontWeight: 500 },
}

const Sidebar = () => {
  const { t } = useTranslation()
  const role = useSelector(selectRole)
  const visibleItems = NAV_ITEMS.filter((item) => canView(role, item.module))

  return (
    <Box
      component="aside"
      sx={{
        flex: '1 1 220px',
        bgcolor: tokens.sidebarBg,
        color: tokens.sidebarTextActive,
        p: '24px 14px',
        display: 'flex',
        flexDirection: 'column',
        gap: '24px',
      }}
    >
      <Box sx={{ px: '10px' }}>
        <Typography sx={{ fontSize: 12, color: tokens.sidebarText, letterSpacing: '0.08em' }}>
          {t('sidebar.tagline')}
        </Typography>
        <Typography sx={{ fontSize: 18, fontWeight: 700 }}>{t('sidebar.brand')}</Typography>
      </Box>
      <Box component="nav" aria-label={t('sidebar.brand')} sx={{ display: 'flex', flexDirection: 'column', gap: '4px' }}>
        {visibleItems.map((item) => (
          <Box key={item.path} component={NavLink} to={item.path} end={item.path === '/'} sx={navLinkSx}>
            {t(`sidebar.menu.${item.id}`)}
          </Box>
        ))}
      </Box>
    </Box>
  )
}

export default Sidebar
