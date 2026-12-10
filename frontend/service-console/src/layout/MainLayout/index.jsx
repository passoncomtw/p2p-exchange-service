import { useState } from 'react'
import { useDispatch, useSelector } from 'react-redux'
import { Link, Outlet, useLocation } from 'react-router'
import { useTranslation } from 'react-i18next'
import { Box, Chip, Divider, IconButton, Menu, MenuItem, Typography } from '@mui/material'
import { Menu as MenuIcon } from '@mui/icons-material'
import Sidebar from 'src/layout/Sidebar'
import { PAGES } from 'src/layout/navItems'
import { signOut } from 'src/slices/authSlice'
import { selectRole } from 'src/hooks/usePermission'
import { StatusChip } from 'src/components/StatusChip'
import { ADMIN_ROLE_TONE } from 'src/constants/status'
import { tokens, radius } from 'src/theme/tokens'

const PAGE_GUTTER = 'clamp(16px, 3vw, 40px)'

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
        sx={{ width: 44, height: 44, borderRadius: `${radius.md}px`, color: tokens.textPrimary }}
      >
        <MenuIcon />
      </IconButton>
      <Menu
        anchorEl={anchorEl}
        open={Boolean(anchorEl)}
        onClose={close}
        slotProps={{ paper: { sx: { width: 230 } } }}
        transformOrigin={{ horizontal: 'right', vertical: 'top' }}
        anchorOrigin={{ horizontal: 'right', vertical: 'bottom' }}
      >
        <Box sx={{ px: '16px', pt: '8px', pb: '10px', display: 'flex', flexDirection: 'column', gap: '4px' }}>
          <Typography sx={{ fontSize: 14, fontWeight: 600 }}>{name || username}</Typography>
          <Typography sx={{ fontSize: 12, color: tokens.textMuted }}>
            {role ? t('header.account', { username, role: t(`admin.role.${role}`) }) : username}
          </Typography>
        </Box>
        <Divider />
        <MenuItem component={Link} to="/me" onClick={close}>{t('header.me')}</MenuItem>
        <Divider />
        <MenuItem onClick={() => { close(); dispatch(signOut()) }} sx={{ color: tokens.danger }}>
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
        <Chip label={t('header.demoBadge')} size="small" sx={{ bgcolor: tokens.warningBg, color: tokens.warning }} />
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
  return <Typography sx={{ fontSize: 14, color: tokens.textMuted, mb: '16px' }}>{t(`pages.${current.id}.subtitle`)}</Typography>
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
