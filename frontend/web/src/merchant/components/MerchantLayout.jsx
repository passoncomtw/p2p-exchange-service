import { useCallback, useEffect, useState } from 'react'
import { useDispatch, useSelector } from 'react-redux'
import { Link, NavLink, Outlet, useLocation } from 'react-router'
import { Box, Chip, Divider, IconButton, Menu, MenuItem, Typography } from '@mui/material'
import { Menu as MenuIcon } from '@mui/icons-material'
import { useRequest } from 'src/hooks/useRequest'
import { tokens, radius } from 'src/theme/tokens'
import { signOut } from 'src/merchant/authSlice'
import { merchantApi } from 'src/merchant/apis/merchant'
import { MERCHANT_NAME } from 'src/merchant/apis/mock/profile'
import { ORDER_STATUS, orderStatus } from 'src/merchant/utils/records'
import { merchantColors, monoSx } from 'src/merchant/theme'

const PAGE_GUTTER = 'clamp(16px, 3vw, 40px)'

const NAV_ITEMS = [
  { path: '/', label: '訂單處理' },
  { path: '/listings', label: '商戶掛單' },
  { path: '/ledger', label: '流水列表' },
]

const PAGES = {
  '/': ['訂單處理', '買家付款後訂單進入待放行；核對收款後放行 USDT。'],
  '/listings': ['商戶掛單', '每筆掛單的總量於建立時鎖定，多位買家可同時下單，總額不超過掛單總量。'],
  '/ledger': ['流水列表', '錢包所有可用與鎖定變動，依時間由新到舊。'],
  '/profile': ['商戶詳情', '商戶資料與錢包。'],
}

const navLinkSx = {
  minHeight: 44,
  px: '12px',
  borderRadius: `${radius.sm}px`,
  display: 'flex',
  alignItems: 'center',
  justifyContent: 'space-between',
  fontSize: 15,
  textDecoration: 'none',
  color: merchantColors.sidebarText,
  '&:hover': { bgcolor: merchantColors.sidebarActive },
  '&.active': { bgcolor: merchantColors.sidebarActive, color: tokens.bgCard, fontWeight: 500 },
}

const Sidebar = ({ pendingRelease }) => (
  <Box component="aside" sx={{ flex: '1 1 220px', maxWidth: '100%', bgcolor: merchantColors.sidebarBg, color: tokens.bgCard, p: '24px 14px', display: 'flex', flexDirection: 'column', gap: '24px' }}>
    <Box sx={{ px: '10px' }}>
      <Typography sx={{ fontSize: 12, color: merchantColors.sidebarTagline, letterSpacing: '0.08em' }}>商家管理後台</Typography>
      <Typography sx={{ fontSize: 18, fontWeight: 700 }}>{MERCHANT_NAME}</Typography>
    </Box>
    <Box component="nav" aria-label="商家選單" sx={{ display: 'flex', flexDirection: 'column', gap: '4px' }}>
      {NAV_ITEMS.map((item) => (
        <Box key={item.path} component={NavLink} to={item.path} end sx={navLinkSx}>
          <span>{item.label}</span>
          {item.path === '/' && pendingRelease > 0 && (
            <Box component="span" sx={{ minWidth: 22, height: 22, px: '6px', borderRadius: '11px', bgcolor: merchantColors.badge, color: tokens.textPrimary, fontSize: 12, fontWeight: 600, display: 'inline-flex', alignItems: 'center', justifyContent: 'center', ...monoSx }}>
              {pendingRelease}
            </Box>
          )}
        </Box>
      ))}
    </Box>
  </Box>
)

const AccountMenu = () => {
  const dispatch = useDispatch()
  const username = useSelector((state) => state.auth.username)
  const [anchorEl, setAnchorEl] = useState(null)
  const close = () => setAnchorEl(null)

  return (
    <>
      <IconButton
        aria-label="開啟選單"
        aria-haspopup="menu"
        aria-expanded={Boolean(anchorEl)}
        onClick={(event) => setAnchorEl(event.currentTarget)}
        sx={{ width: 44, height: 44, borderRadius: `${radius.md}px`, color: tokens.textPrimary, bgcolor: anchorEl ? tokens.bgSubtle : 'transparent' }}
      >
        <MenuIcon />
      </IconButton>
      <Menu
        anchorEl={anchorEl}
        open={Boolean(anchorEl)}
        onClose={close}
        anchorOrigin={{ horizontal: 'right', vertical: 'bottom' }}
        transformOrigin={{ horizontal: 'right', vertical: 'top' }}
        slotProps={{ paper: { sx: { width: 220, mt: '8px', px: '6px', borderRadius: '12px' } } }}
      >
        <Box sx={{ p: '4px 12px 12px' }}>
          <Typography sx={{ fontSize: 14, fontWeight: 600 }}>{MERCHANT_NAME}</Typography>
          <Typography sx={{ fontSize: 12, color: tokens.textMuted, wordBreak: 'break-all' }}>{username}</Typography>
        </Box>
        <Divider />
        <MenuItem component={Link} to="/profile" onClick={close} sx={{ minHeight: 44, borderRadius: `${radius.sm}px` }}>我的</MenuItem>
        <Divider />
        <MenuItem onClick={() => dispatch(signOut())} sx={{ minHeight: 44, borderRadius: `${radius.sm}px`, color: tokens.danger }}>登出</MenuItem>
      </Menu>
    </>
  )
}

const MerchantLayout = () => {
  const { pathname } = useLocation()
  const [title, subtitle] = PAGES[pathname] ?? PAGES['/']

  const fetchOrders = useCallback(() => merchantApi.orders(), [])
  const orders = useRequest(fetchOrders)
  const { reload } = orders

  // 切換頁面時重新查詢訂單，側欄待放行數與掛單額度才不會過期
  useEffect(() => {
    reload()
  }, [pathname, reload])

  const pendingRelease = (orders.data ?? []).filter((order) => ORDER_STATUS[orderStatus(order)]?.tab === 'paid').length

  return (
    <Box sx={{ display: 'flex', flexWrap: 'wrap', alignItems: 'stretch', minHeight: '100vh' }}>
      <Sidebar pendingRelease={pendingRelease} />
      <Box sx={{ flex: '999 1 560px', minWidth: 0, display: 'flex', flexDirection: 'column' }}>
        <Box component="header" sx={{ minHeight: 64, px: PAGE_GUTTER, bgcolor: tokens.bgCard, borderBottom: `1px solid ${tokens.borderDefault}`, display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: '12px' }}>
          <Box sx={{ display: 'flex', alignItems: 'center', gap: '10px' }}>
            <Typography component="h1" sx={{ fontSize: 20, fontWeight: 700 }}>{title}</Typography>
            <Chip label="Demo" size="small" sx={{ height: 22, bgcolor: tokens.warningBg, color: tokens.warning }} />
          </Box>
          <AccountMenu />
        </Box>
        <Box component="main" sx={{ p: `20px ${PAGE_GUTTER} 48px`, display: 'flex', flexDirection: 'column', gap: '24px' }}>
          <Typography sx={{ fontSize: 14, color: tokens.textMuted }}>{subtitle}</Typography>
          <Outlet context={orders} />
        </Box>
      </Box>
    </Box>
  )
}

export default MerchantLayout
