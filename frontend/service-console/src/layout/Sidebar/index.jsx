import { useEffect, useRef } from 'react'
import { NavLink, useLocation } from 'react-router'
import { useSelector } from 'react-redux'
import { useTranslation } from 'react-i18next'
import { Box, Typography } from '@mui/material'
import { NAV_ITEMS } from 'src/layout/navItems'
import { selectRole } from 'src/hooks/usePermission'
import { useBackendWebSocket } from 'src/hooks/useBackendWebSocket'
import { useRequest } from 'console-web/hooks/useRequest'
import { dashboardApi } from 'src/apis/dashboard'
import { canView } from 'src/utils/permissions'
import { tokens, radius, fontFamily } from 'src/theme/tokens'

const navLinkSx = {
  minHeight: 44,
  px: '12px',
  borderRadius: `${radius.sm}px`,
  display: 'flex',
  alignItems: 'center',
  justifyContent: 'space-between',
  fontSize: 15,
  textDecoration: 'none',
  color: tokens.sidebarNavText,
  '&:hover': { bgcolor: tokens.sidebarHover },
  '&.active': { bgcolor: tokens.sidebarActive, color: tokens.sidebarTextActive, fontWeight: 500 },
}

const badgeSx = {
  minWidth: 22,
  height: 22,
  px: '6px',
  boxSizing: 'border-box',
  borderRadius: '11px',
  bgcolor: tokens.sidebarBadge,
  color: tokens.textPrimary,
  fontSize: 12,
  fontWeight: 600,
  fontFamily: fontFamily.mono,
  display: 'inline-flex',
  alignItems: 'center',
  justifyContent: 'center',
}

const fetchBadgeCounts = () => dashboardApi.summary({ silent: true })

// 徽章筆數取自總覽 API；切換頁面或收到後台事件時背景更新，查詢失敗時不顯示徽章
const useBadgeCounts = () => {
  const { pathname } = useLocation()
  const { data, refresh } = useRequest(fetchBadgeCounts)
  const mountedRef = useRef(false)

  useEffect(() => {
    if (!mountedRef.current) {
      mountedRef.current = true
      return
    }
    refresh()
  }, [pathname, refresh])

  useBackendWebSocket(() => refresh())
  return data
}

const NavBadge = ({ count }) => {
  const { t } = useTranslation()
  if (!(count > 0)) return null
  return <Box component="span" aria-label={t('sidebar.badge', { count })} sx={badgeSx}>{count}</Box>
}

const Sidebar = () => {
  const { t } = useTranslation()
  const role = useSelector(selectRole)
  const counts = useBadgeCounts()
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
      <Box sx={{ px: '10px', display: 'flex', flexDirection: 'column', gap: '4px' }}>
        <Typography sx={{ fontSize: 12, color: tokens.sidebarText, letterSpacing: '0.08em' }}>
          {t('sidebar.tagline')}
        </Typography>
        <Typography sx={{ fontSize: 18, fontWeight: 700 }}>{t('sidebar.brand')}</Typography>
      </Box>
      <Box component="nav" aria-label={t('sidebar.navLabel')} sx={{ display: 'flex', flexDirection: 'column', gap: '4px' }}>
        {visibleItems.map((item) => (
          <Box key={item.path} component={NavLink} to={item.path} end={item.path === '/'} sx={navLinkSx}>
            <span>{t(`sidebar.menu.${item.id}`)}</span>
            {item.badge && <NavBadge count={counts?.[item.badge]} />}
          </Box>
        ))}
      </Box>
    </Box>
  )
}

export default Sidebar
