import { useCallback, useEffect, useState } from 'react'
import { useDispatch, useSelector } from 'react-redux'
import { Link, Outlet, useLocation } from 'react-router'
import { useTranslation } from 'react-i18next'
import { Box, Menu, MenuItem } from '@mui/material'
import Sidebar from 'src/layout/Sidebar'
import { PAGES } from 'src/layout/navItems'
import { MenuIcon } from 'src/components/Icons'
import { signOut } from 'src/slices/authSlice'
import { ordersApi } from 'src/apis/orders'
import { useRequest } from 'console-web/hooks/useRequest'
import { useOrderPush } from 'src/hooks/useOrderPush'
import { tokens } from 'src/theme/tokens'
import { pendingReleaseCount } from 'src/utils/records'

const PAGE_GUTTER = 'clamp(16px, 3vw, 40px)'

const itemSx = { minHeight: 44, px: '12px', py: 0, borderRadius: '8px', fontSize: 15 }
const separatorSx = { height: '1px', flexShrink: 0, bgcolor: tokens.bgSubtle, my: '6px' }

const AccountMenu = () => {
  const dispatch = useDispatch()
  const { t } = useTranslation()
  const { name, email } = useSelector((state) => state.auth)
  const [anchorEl, setAnchorEl] = useState(null)
  const close = () => setAnchorEl(null)

  return (
    <>
      <Box
        component="button"
        type="button"
        aria-label={t('header.openMenu')}
        aria-haspopup="menu"
        aria-expanded={Boolean(anchorEl)}
        onClick={(e) => setAnchorEl(e.currentTarget)}
        sx={{ width: 44, height: 44, p: 0, border: 0, borderRadius: '10px', display: 'flex', alignItems: 'center', justifyContent: 'center', cursor: 'pointer', color: tokens.textPrimary, bgcolor: anchorEl ? tokens.bgSubtle : 'transparent' }}
      >
        <MenuIcon />
      </Box>
      <Menu
        anchorEl={anchorEl}
        open={Boolean(anchorEl)}
        onClose={close}
        slotProps={{
          paper: { sx: { width: 220, mt: '8px', border: `1px solid ${tokens.borderDefault}`, borderRadius: '12px', boxShadow: '0 12px 32px rgba(21, 25, 30, 0.14)' } },
          list: { 'aria-label': t('header.accountMenu'), sx: { p: '6px' } },
        }}
        transformOrigin={{ horizontal: 'right', vertical: 'top' }}
        anchorOrigin={{ horizontal: 'right', vertical: 'bottom' }}
      >
        <Box component="li" role="presentation" sx={{ p: '10px 12px 12px', mb: '6px', display: 'flex', flexDirection: 'column', gap: '2px', borderBottom: `1px solid ${tokens.bgSubtle}` }}>
          <Box component="span" sx={{ fontSize: 14, fontWeight: 600 }}>{name}</Box>
          <Box component="span" sx={{ fontSize: 12, color: tokens.textMuted, wordBreak: 'break-all' }}>{email}</Box>
        </Box>
        <MenuItem component={Link} to="/profile" onClick={close} sx={itemSx}>{t('header.me')}</MenuItem>
        <Box component="li" aria-hidden sx={separatorSx} />
        <MenuItem onClick={() => { close(); dispatch(signOut()) }} sx={{ ...itemSx, color: tokens.danger }}>
          {t('header.logout')}
        </MenuItem>
      </Menu>
    </>
  )
}

const Header = ({ page }) => {
  const { t } = useTranslation()

  return (
    <Box
      component="header"
      sx={{
        boxSizing: 'content-box',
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
        <Box component="h1" sx={{ m: 0, fontSize: 20, fontWeight: 700 }}>
          {page && t(`pages.${page.id}.title`)}
        </Box>
        <Box component="span" sx={{ display: 'inline-flex', alignItems: 'center', height: 22, px: '8px', borderRadius: '6px', bgcolor: tokens.warningBg, color: tokens.warning, fontSize: 12, fontWeight: 600 }}>
          {t('header.demoBadge')}
        </Box>
      </Box>
      <AccountMenu />
    </Box>
  )
}

const MainLayout = () => {
  const { t } = useTranslation()
  const { pathname } = useLocation()
  const page = PAGES.find((item) => item.path === pathname)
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

  const pendingRelease = pendingReleaseCount(summary.data?.statusCounts)

  return (
    <Box sx={{ display: 'flex', flexWrap: 'wrap', alignItems: 'stretch', minHeight: '100vh' }}>
      <Sidebar pendingRelease={pendingRelease} />
      <Box sx={{ flex: '999 1 560px', minWidth: 0, display: 'flex', flexDirection: 'column' }}>
        <Header page={page} />
        <Box component="main" sx={{ p: `20px ${PAGE_GUTTER} 48px`, display: 'flex', flexDirection: 'column', gap: '24px' }}>
          {page && <Box component="p" sx={{ m: 0, fontSize: 14, color: tokens.textMuted }}>{t(`pages.${page.id}.subtitle`)}</Box>}
          <Outlet context={{ summary, orderVersion }} />
        </Box>
      </Box>
    </Box>
  )
}

export default MainLayout
