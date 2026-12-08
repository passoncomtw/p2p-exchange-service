import { useTranslation } from 'react-i18next'
import { useSelector } from 'react-redux'
import { Box, Skeleton } from '@mui/material'
import { meApi } from 'src/apis/mock/me'
import { useRequest } from 'src/hooks/useRequest'
import { InfoGrid } from 'src/components/InfoGrid'
import { MockNotice } from 'src/components/MockNotice'
import { PageStack } from 'src/components/PageStack'
import { SectionCard } from 'src/components/SectionCard'
import { StatusChip } from 'src/components/StatusChip'
import { ADMIN_ROLE_TONE } from 'src/constants/status'
import { tokens, fontFamily } from 'src/theme/tokens'
import { PasswordForm } from './PasswordForm'

const MeScreen = () => {
  const { t } = useTranslation()
  const username = useSelector((state) => state.auth.username)
  const { data } = useRequest(meApi.profile)

  if (!data) return <Skeleton variant="rounded" height={160} />

  return (
    <PageStack>
      <MockNotice messageKey="me.mockNotice" />
      <SectionCard>
        <InfoGrid
          items={[
            { label: t('admin.column.account'), value: username },
            { label: t('admin.column.name'), value: data.name },
            { label: t('admin.column.role'), value: <StatusChip tone={ADMIN_ROLE_TONE[data.role]} label={t(`admin.role.${data.role}`)} /> },
            { label: t('admin.column.twoFactor'), value: t(data.twoFactor ? 'admin.bound' : 'admin.unbound') },
          ]}
        />
      </SectionCard>
      <SectionCard title={t('me.password.title')}>
        <PasswordForm />
      </SectionCard>
      <SectionCard title={t('me.recentLogins')}>
        {data.logins.map((login) => (
          <Box key={login.time} sx={{ display: 'flex', justifyContent: 'space-between', gap: '12px', py: '8px', borderBottom: `1px solid ${tokens.bgSubtle}`, fontSize: 14 }}>
            <Box component="span" sx={{ fontFamily: fontFamily.mono }}>{login.time}</Box>
            <Box component="span" sx={{ color: tokens.textSecondary }}>{login.device}</Box>
          </Box>
        ))}
      </SectionCard>
    </PageStack>
  )
}

export default MeScreen
