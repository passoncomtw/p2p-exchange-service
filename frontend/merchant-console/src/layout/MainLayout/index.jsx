import { useCallback, useEffect, useState } from 'react'
import { useDispatch, useSelector } from 'react-redux'
import { Link, Outlet, useLocation } from 'react-router'
import { useTranslation } from 'react-i18next'
import { Box, Chip, Divider, IconButton, Menu, MenuItem, Typography } from '@mui/material'
import { Menu as MenuIcon } from '@mui/icons-material'
import Sidebar from 'src/layout/Sidebar'
import { PAGES } from 'src/layout/navItems'
import { signOut } from 'src/slices/authSlice'
import { ordersApi } from 'src/apis/orders'
import { useRequest } from 'console-web/hooks/useRequest'
import { useOrderPush } from 'src/hooks/useOrderPush'
import { changeLanguage, SUPPORTED_LANGS } from 'src/i18n'
import { tokens, radius } from 'src/theme/tokens'

const PAGE_GUTTER = 'clamp(16px, 3vw, 40px)'

const AccountMenu = () => {
  const dispatch = useDispatch()
  const { t, i18n } = useTranslation()
  const { name, email } = useSelector((state) => state.auth)
  const [anchorEl, setAnchorEl] = useState(null)
  const close = () => setAnchorEl(null)

  return (
    <>
      <IconButton
        aria-label={t('header.openMenu')}
        aria-haspopup="menu"
        aria-expanded={Boolean(anchorEl)}
        onClick={(e) => setAnchorEl(e.currentTarget)}
        sx={{ width: 44, height: 44, borderRadius: `${radius.md}px`, color: tokens.textPrimary, bgcolor: anchorEl ? tokens.bgSubtle : 'transparent' }}
      >
        <MenuIcon />
      </IconButton>
      <Menu
        anchorEl={anchorEl}
        open={Boolean(anchorEl)}
        onClose={close}
        slotProps={{ paper: { sx: { width: 220, mt: '8px', px: '6px', borderRadius: '12px' } } }}
        transformOrigin={{ horizontal: 'right', vertical: 'top' }}
        anchorOrigin={{ horizontal: 'right', vertical: 'bottom' }}
      >
        <Box sx={{ p: '4px 12px 12px' }}>
          <Typography sx={{ fontSize: 14, fontWeight: 600 }}>{name}</Typography>
          <Typography sx={{ fontSize: 12, color: tokens.textMuted, wordBreak: 'break-all' }}>{email}</Typography>
        </Box>
        <Divider />
        <MenuItem component={Link} to="/profile" onClick={close}>{t('header.me')}</MenuItem>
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
  return <Typography sx={{ fontSize: 14, color: tokens.textMuted }}>{t(`pages.${current.id}.subtitle`)}</Typography>
}

const MainLayout = () => {
  const { pathname } = useLocation()
  const token = useSelector((state) => state.auth.token)
  const fetchSummary = useCallback((config) => ordersApi.summary(config), [])
  const summary = useRequest(fetchSummary)
  const { reload, refresh } = summary
  // 每次訂單事件加一，各畫面據此背景重讀自己顯示中的訂單資料
  const [orderVersion, setOrderVersion] = useState(0)

  // 訂單狀態改變時由後端推播（不輪詢）
  const onOrderChange = useCallback(() => {
    refresh()
    setOrderVersion((version) => version + 1)
  }, [refresh])
  useOrderPush(token, onOrderChange)

  // 切換頁面時重新查詢彙總，側欄待放行數與掛單額度才不會過期
  useEffect(() => {
    reload()
  }, [pathname, reload])

  const pendingRelease = summary.data?.statusCounts.paid ?? 0

  return (
    <Box sx={{ display: 'flex', flexWrap: 'wrap', alignItems: 'stretch', minHeight: '100vh' }}>
      <Sidebar pendingRelease={pendingRelease} />
      <Box sx={{ flex: '999 1 560px', minWidth: 0, display: 'flex', flexDirection: 'column' }}>
        <Header />
        <Box component="main" sx={{ p: `20px ${PAGE_GUTTER} 48px`, display: 'flex', flexDirection: 'column', gap: '24px' }}>
          <PageSubtitle />
          <Outlet context={{ summary, orderVersion }} />
        </Box>
      </Box>
    </Box>
  )
}

export default MainLayout
