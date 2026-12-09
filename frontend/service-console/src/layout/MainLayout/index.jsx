import { useState } from 'react'
import { useDispatch, useSelector } from 'react-redux'
import { Link, Outlet, useLocation } from 'react-router'
import { useTranslation } from 'react-i18next'
import { Box, Chip, Divider, IconButton, Menu, MenuItem, Typography } from '@mui/material'
import { Menu as MenuIcon } from '@mui/icons-material'
import Sidebar from 'src/layout/Sidebar'
import { PAGES } from 'src/layout/navItems'
import { signOut } from 'src/slices/authSlice'
import { changeLanguage, SUPPORTED_LANGS } from 'src/i18n'
import { tokens, radius } from 'src/theme/tokens'

const PAGE_GUTTER = 'clamp(16px, 3vw, 40px)'

const AccountMenu = () => {
  const dispatch = useDispatch()
  const { t, i18n } = useTranslation()
  const username = useSelector((state) => state.auth.username)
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
        <Typography sx={{ px: '16px', py: '8px', fontSize: 14, fontWeight: 600 }}>{username}</Typography>
        <Divider />
        <MenuItem component={Link} to="/me" onClick={close}>{t('header.me')}</MenuItem>
        <Divider />
        {SUPPORTED_LANGS.map((lang) => (
          <MenuItem
            key={lang.code}
            selected={lang.code === i18n.language}
            onClick={() => { close(); changeLanguage(lang.code) }}
          >
            {lang.label}
          </MenuItem>
        ))}
        <Divider />
        <MenuItem onClick={() => { close(); dispatch(signOut()) }} sx={{ color: tokens.danger }}>
          {t('header.logout')}
        </MenuItem>
      </Menu>
    </>
  )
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
      <AccountMenu />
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
