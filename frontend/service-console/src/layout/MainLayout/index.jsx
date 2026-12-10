import { useState } from 'react'
import { useDispatch, useSelector } from 'react-redux'
import { Link, Outlet, useLocation } from 'react-router'
import { useTranslation } from 'react-i18next'
import { Box, Chip, Divider, IconButton, Menu, MenuItem, Typography } from '@mui/material'
import Sidebar from 'src/layout/Sidebar'
import { PAGES } from 'src/layout/navItems'
import { signOut } from 'src/slices/authSlice'
import { selectRole } from 'src/hooks/usePermission'
import { StatusChip } from 'src/components/StatusChip'
import { ADMIN_ROLE_TONE } from 'src/constants/status'
import { tokens, radius } from 'src/theme/tokens'

const PAGE_GUTTER = 'clamp(16px, 3vw, 40px)'

const menuPaperSx = {
  width: 230,
  mt: '8px',
  p: '6px',
  border: `1px solid ${tokens.borderDefault}`,
  borderRadius: '12px',
  boxShadow: '0 12px 32px rgba(15, 33, 64, 0.16)',
}
const menuItemSx = { minHeight: { xs: 44, sm: 44 }, px: '12px', borderRadius: `${radius.sm}px`, fontSize: 15 }
const menuDividerSx = { '&.MuiDivider-root': { my: '6px' } }

const MenuIcon = () => (
  <svg aria-hidden="true" width="22" height="22" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round">
    <path d="M4 6h16M4 12h16M4 18h16" />
  </svg>
)

const AccountMenu = () => {
  const dispatch = useDispatch()
  const { t } = useTranslation()
  const { username, name, role } = useSelector((state) => state.auth)
  const [anchorEl, setAnchorEl] = useState(null)
  const close = () => setAnchorEl(null)

  return (
    <>
      <IconButton
        aria-label={t('header.openMenu')}
        aria-haspopup="menu"
        aria-expanded={Boolean(anchorEl)}
        onClick={(e) => setAnchorEl(e.currentTarget)}
        sx={{
          width: 44, height: 44, borderRadius: `${radius.md}px`, color: tokens.textPrimary, bgcolor: anchorEl ? tokens.bgSubtle : 'transparent',
        }}
      >
        <MenuIcon />
      </IconButton>
      <Menu
        anchorEl={anchorEl}
        open={Boolean(anchorEl)}
        onClose={close}
        slotProps={{ paper: { sx: menuPaperSx }, list: { sx: { p: 0 } } }}
        transformOrigin={{ horizontal: 'right', vertical: 'top' }}
        anchorOrigin={{ horizontal: 'right', vertical: 'bottom' }}
      >
        <Box sx={{ p: '10px 12px 12px', mb: '6px', borderBottom: `1px solid ${tokens.bgSubtle}`, display: 'flex', flexDirection: 'column', gap: '4px' }}>
          <Typography sx={{ fontSize: 14, fontWeight: 600 }}>{name || username}</Typography>
          <Typography sx={{ fontSize: 12, color: tokens.textMuted }}>
            {role ? t('header.account', { username, role: t(`admin.role.${role}`) }) : username}
          </Typography>
        </Box>
        <MenuItem component={Link} to="/me" onClick={close} sx={menuItemSx}>{t('header.me')}</MenuItem>
        <Divider sx={menuDividerSx} />
        <MenuItem onClick={() => { close(); dispatch(signOut()) }} sx={{ ...menuItemSx, color: tokens.danger }}>
          {t('header.logout')}
        </MenuItem>
      </Menu>
    </>
  )
}

const RoleChip = () => {
  const { t } = useTranslation()
  const role = useSelector(selectRole)
  if (!role) return null
  return <StatusChip tone={ADMIN_ROLE_TONE[role]} label={t(`admin.role.${role}`)} />
}

const Header = () => {
  const { t } = useTranslation()
  const { pathname } = useLocation()
  const current = PAGES.find((item) => item.path === pathname)

  return (
    <Box
      component="header"
      sx={{
        minHeight: 64,
        px: PAGE_GUTTER,
        bgcolor: tokens.bgCard,
        borderBottom: `1px solid ${tokens.borderDefault}`,
        display: 'flex',
        alignItems: 'center',
        justifyContent: 'space-between',
        gap: '12px',
      }}
    >
      <Box sx={{ display: 'flex', alignItems: 'center', gap: '10px' }}>
        <Typography component="h1" sx={{ fontSize: 20, fontWeight: 700 }}>
          {current && t(`pages.${current.id}.title`)}
        </Typography>
        <Chip label={t('header.demoBadge')} size="small" sx={{ height: 22, bgcolor: tokens.warningBg, color: tokens.warning, fontWeight: 600, '& .MuiChip-label': { px: '8px' } }} />
      </Box>
      <Box sx={{ display: 'flex', alignItems: 'center', gap: '4px' }}>
        <RoleChip />
        <AccountMenu />
      </Box>
    </Box>
  )
}

const PageSubtitle = () => {
  const { t } = useTranslation()
  const { pathname } = useLocation()
  const current = PAGES.find((item) => item.path === pathname)
  if (!current) return null
  return <Typography sx={{ fontSize: 14, color: tokens.textMuted, mb: '24px' }}>{t(`pages.${current.id}.subtitle`)}</Typography>
}

const MainLayout = () => (
  <Box sx={{ display: 'flex', flexWrap: 'wrap', alignItems: 'stretch', minHeight: '100vh' }}>
    <Sidebar />
    <Box sx={{ flex: '999 1 560px', minWidth: 0, display: 'flex', flexDirection: 'column' }}>
      <Header />
      <Box component="main" sx={{ p: `20px ${PAGE_GUTTER} 48px` }}>
        <PageSubtitle />
        <Outlet />
      </Box>
    </Box>
  </Box>
)

export default MainLayout
