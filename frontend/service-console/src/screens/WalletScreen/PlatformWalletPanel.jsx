import { useTranslation } from 'react-i18next'
import { Alert, Box, Skeleton, Typography } from '@mui/material'
import { platformApi } from 'src/apis/platform'
import { useRequest } from 'console-web/hooks/useRequest'
import { SectionCard } from 'console-web/components/SectionCard'
import { InfoPanel } from 'src/components/Drawer'
import { formatUsdt } from 'src/utils/format'
import { fontFamily, tokens } from 'src/theme/tokens'

const Mono = ({ children }) => <Box component="span" sx={{ fontFamily: fontFamily.mono, wordBreak: 'break-all' }}>{children}</Box>

const Section = ({ title, items }) => (
  <SectionCard sx={{ p: '20px', display: 'flex', flexDirection: 'column', gap: '12px' }}>
    <Typography component="h3" sx={{ fontSize: 15, fontWeight: 500 }}>{title}</Typography>
    <InfoPanel items={items} />
  </SectionCard>
)

// 平台熱錢包鏈上餘額與使用者虛擬餘額總和，供財務核對
export const PlatformWalletPanel = () => {
  const { t } = useTranslation()
  const { data, error } = useRequest(platformApi.walletInfo)

  if (error) return <Alert severity="error">{t('common.loadFailed')}</Alert>
  if (!data) return <Skeleton variant="rounded" height={240} />

  const { tron, ecpay } = data
  const enabledText = (enabled) => t(enabled ? 'wallet.platform.enabled' : 'wallet.platform.disabled')

  return (
    <>
      <Section
        title={t('wallet.platform.tron')}
        items={[
          { label: t('wallet.platform.status'), value: enabledText(tron.enabled) },
          { label: t('wallet.platform.network'), value: tron.network },
          { label: t('wallet.platform.onChainBalance'), value: <Mono>{formatUsdt(tron.onChainBalance)}</Mono> },
          { label: t('wallet.platform.virtualBalance'), value: <Mono>{formatUsdt(tron.platformVirtualBalance)}</Mono> },
          { label: t('wallet.platform.hotWallet'), value: <Mono>{tron.hotWalletAddress}</Mono> },
          { label: t('wallet.platform.contract'), value: <Mono>{tron.usdtContractAddress}</Mono> },
          { label: t('wallet.platform.confirmations'), value: tron.confirmationBlocks },
        ]}
      />
      <Typography sx={{ fontSize: 13, color: tokens.textSecondary, lineHeight: 1.6 }}>{t('wallet.platform.balanceHint')}</Typography>
      <Section
        title={t('wallet.platform.ecpay')}
        items={[
          { label: t('wallet.platform.status'), value: enabledText(ecpay.enabled) },
          { label: t('wallet.platform.merchantId'), value: <Mono>{ecpay.merchantId}</Mono> },
          { label: t('wallet.platform.baseUrl'), value: <Mono>{ecpay.baseUrl}</Mono> },
        ]}
      />
    </>
  )
}
