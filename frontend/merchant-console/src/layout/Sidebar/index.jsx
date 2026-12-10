import { useSelector } from 'react-redux'
import { NavLink } from 'react-router'
import { useTranslation } from 'react-i18next'
import { Box, Typography } from '@mui/material'
import { NAV_ITEMS } from 'src/layout/navItems'
import { tokens, radius } from 'src/theme/tokens'
import { monoSx } from 'src/theme/sx'

const navLinkSx = {
  minHeight: 44,
  px: '12px',
  borderRadius: `${radius.sm}px`,
  display: 'flex',
  alignItems: 'center',
  justifyContent: 'space-between',
  fontSize: 15,
  textDecoration: 'none',
  color: tokens.sidebarText,
  '&:hover': { bgcolor: tokens.sidebarHover },
  '&.active': { bgcolor: tokens.sidebarActive, color: tokens.sidebarTextActive, fontWeight: 500 },
}

const badgeSx = {
  minWidth: 22,
  height: 22,
  px: '6px',
  borderRadius: '11px',
  bgcolor: tokens.badge,
  color: tokens.textPrimary,
  fontSize: 12,
  fontWeight: 600,
  display: 'inline-flex',
  alignItems: 'center',
  justifyContent: 'center',
  ...monoSx,
}

const Sidebar = ({ pendingRelease }) => {
  const { t } = useTranslation()
  const merchantName = useSelector((state) => state.auth.name)

  return (
    <Box
      component="aside"
      sx={{
        flex: '1 1 220px',
        maxWidth: '100%',
        bgcolor: tokens.sidebarBg,
        color: tokens.sidebarTextActive,
        p: '24px 14px',
        display: 'flex',
        flexDirection: 'column',
        gap: '24px',
      }}
    >
      <Box sx={{ px: '10px', display: 'flex', flexDirection: 'column', gap: '4px' }}>
        <Typography sx={{ fontSize: 12, color: tokens.sidebarTagline, letterSpacing: '0.08em' }}>
          {t('sidebar.tagline')}
        </Typography>
        <Typography sx={{ fontSize: 18, fontWeight: 700 }}>{merchantName}</Typography>
      </Box>
      <Box component="nav" aria-label={t('sidebar.navLabel')} sx={{ display: 'flex', flexDirection: 'column', gap: '4px' }}>
        {NAV_ITEMS.map((item) => (
          <Box key={item.path} component={NavLink} to={item.path} end={item.path === '/'} sx={navLinkSx}>
            <span>{t(`sidebar.menu.${item.id}`)}</span>
            {item.id === 'orders' && pendingRelease > 0 && (
              <Box component="span" sx={badgeSx}>{pendingRelease}</Box>
            )}
          </Box>
        ))}
      </Box>
    </Box>
  )
}

export default Sidebar
