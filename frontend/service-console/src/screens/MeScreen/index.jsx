import { useEffect } from 'react'
import { useDispatch } from 'react-redux'
import { useTranslation } from 'react-i18next'
import { Alert, Box, Skeleton, Typography } from '@mui/material'
import { meApi } from 'src/apis/me'
import { useRequest } from 'console-web/hooks/useRequest'
import { PageStack } from 'console-web/components/PageStack'
import { SectionCard } from 'console-web/components/SectionCard'
import { StatusChip } from 'src/components/StatusChip'
import { ADMIN_ROLE_TONE } from 'src/constants/status'
import { profileLoaded } from 'src/slices/authSlice'
import { tokens, fontFamily } from 'src/theme/tokens'
import { EMPTY, formatDateTime } from 'src/utils/format'
import { PasswordForm } from './PasswordForm'

const LoginRow = ({ login }) => {
  const { t } = useTranslation()
  return (
    <Box sx={{ display: 'flex', flexWrap: 'wrap', justifyContent: 'space-between', gap: '12px', py: '8px', borderBottom: `1px solid ${tokens.bgSubtle}`, fontSize: 14 }}>
      <Box component="span" sx={{ fontFamily: fontFamily.mono }}>{formatDateTime(login.time)}</Box>
      <StatusChip tone={login.success ? 'success' : 'danger'} label={t(login.success ? 'me.loginSuccess' : 'me.loginFailed')} />
      <Box component="span" sx={{ color: tokens.textSecondary, minWidth: 0, wordBreak: 'break-all' }}>
        {[login.ip, login.userAgent].filter(Boolean).join(' · ') || EMPTY}
      </Box>
    </Box>
  )
}

const ProfileGrid = ({ items }) => (
  <Box sx={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(min(200px, 100%), 1fr))', gap: '16px 24px' }}>
    {items.map(({ label, value }) => (
      <Box key={label} sx={{ minWidth: 0 }}>
        <Typography sx={{ fontSize: 12, color: tokens.textMuted }}>{label}</Typography>
        <Box sx={{ fontSize: 14, wordBreak: 'break-all' }}>{value}</Box>
      </Box>
    ))}
  </Box>
)

const MeScreen = () => {
  const { t } = useTranslation()
  const dispatch = useDispatch()
  const { data, error } = useRequest(meApi.profile)

  // 同步最新角色到全域狀態，選單與權限隨之更新
  useEffect(() => {
    if (data) dispatch(profileLoaded(data))
  }, [data, dispatch])

  if (error) return <Alert severity="error">{t('common.loadFailed')}</Alert>
  if (!data) return <Skeleton variant="rounded" height={160} />

  return (
    <PageStack>
      <SectionCard>
        <ProfileGrid
          items={[
            { label: t('admin.column.account'), value: data.username },
            { label: t('admin.column.name'), value: data.name || EMPTY },
            { label: t('admin.column.role'), value: <StatusChip tone={ADMIN_ROLE_TONE[data.role] ?? 'neutral'} label={t(`admin.role.${data.role}`, data.role)} /> },
          ]}
        />
      </SectionCard>
      <SectionCard title={t('me.password.title')}>
        <PasswordForm />
      </SectionCard>
      <SectionCard title={t('me.recentLogins')}>
        {data.recentLogins.length === 0 && <Box sx={{ color: tokens.textMuted, fontSize: 14 }}>{t('common.empty')}</Box>}
        {data.recentLogins.map((login, index) => <LoginRow key={`${login.time}-${index}`} login={login} />)}
      </SectionCard>
    </PageStack>
  )
}

export default MeScreen
