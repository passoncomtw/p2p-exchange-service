import { createAppUser, getLatestOrder, passKyc } from '../shared/api/app.js'
import { depositToMember, loginAdmin } from '../shared/api/backoffice.js'
import { createSellListing, releaseOrder } from '../shared/api/merchant.js'
import { createAppPassword, createPhone, formatUsdt, maskPhone } from '../shared/data.js'
import { toMaestroPattern } from '../shared/maestro.js'

// 前置資料以 API 建立，被測的操作走 App 畫面；每個案例使用新會員，互不影響

const DEPOSIT_USDT = '123.45'
// 掛單單價 32.5，650 元可得 20 USDT
const ORDER_FIAT = '650'
const ORDER_USDT = '20.00'

const credentials = ({ phone, password }) => ({ PHONE: phone, PASSWORD: password })
const expectedAvailable = (amount) => ({ EXPECTED_AVAILABLE: toMaestroPattern(formatUsdt(amount)) })

const createBuyer = async (adminToken) => {
  const user = await createAppUser()
  await passKyc(adminToken, user)
  return user
}

const placeOrder = async (runFlow) => {
  const adminToken = await loginAdmin()
  const [user, listing] = await Promise.all([createBuyer(adminToken), createSellListing(adminToken)])
  await runFlow('flows/order/place-order.yaml', {
    ...credentials(user),
    LISTING_ID: listing.id,
    ORDER_FIAT,
    EXPECTED_USDT: toMaestroPattern(ORDER_USDT),
  })
  return { user, merchant: listing.merchant }
}

export const SCENARIOS = [
  {
    id: 'register-login-logout',
    group: 'smoke',
    name: '註冊、登入與登出',
    run: (runFlow) => {
      const phone = createPhone()
      return runFlow('flows/auth/register-login-logout.yaml', {
        ...credentials({ phone, password: createAppPassword() }),
        PHONE_MASKED: toMaestroPattern(maskPhone(phone)),
      })
    },
  },
  {
    id: 'wallet-balance',
    group: 'smoke',
    name: '登入後查看錢包餘額',
    run: async (runFlow) => {
      const user = await createAppUser()
      await depositToMember(await loginAdmin(), user.id, { amount: DEPOSIT_USDT })
      await runFlow('flows/wallet/login-and-check-balance.yaml', {
        ...credentials(user),
        ...expectedAvailable(DEPOSIT_USDT),
      })
    },
  },
  {
    id: 'login-wrong-password',
    group: 'regression',
    name: '登入密碼錯誤顯示訊息',
    run: async (runFlow) => {
      const { phone } = await createAppUser()
      await runFlow('flows/auth/login-wrong-password.yaml', { PHONE: phone, WRONG_PASSWORD: createAppPassword() })
    },
  },
  {
    id: 'restart-keeps-login',
    group: 'regression',
    name: '重開 App 後保持登入，餘額更新',
    run: async (runFlow) => {
      const user = await createAppUser()
      await runFlow('flows/wallet/login-and-check-balance.yaml', { ...credentials(user), ...expectedAvailable('0') })
      await depositToMember(await loginAdmin(), user.id, { amount: DEPOSIT_USDT })
      await runFlow('flows/wallet/restart-and-check-balance.yaml', expectedAvailable(DEPOSIT_USDT))
    },
  },
  {
    id: 'switch-tabs',
    group: 'regression',
    name: '底部分頁切換',
    run: async (runFlow) => runFlow('flows/navigation/switch-tabs.yaml', credentials(await createAppUser())),
  },
  {
    id: 'cancel-order',
    group: 'regression',
    name: '從市場下單、查看訂單、取消訂單',
    run: async (runFlow) => {
      const { user } = await placeOrder(runFlow)
      await runFlow('flows/order/cancel-order.yaml')
      const { status } = await getLatestOrder(user.token)
      if (status !== 'cancelled') throw new Error(`App 顯示已取消，但後端訂單狀態為 ${status}`)
    },
  },
  {
    id: 'completed-order-balance',
    group: 'regression',
    name: '訂單完成後餘額正確',
    run: async (runFlow) => {
      const { user, merchant } = await placeOrder(runFlow)
      const order = await getLatestOrder(user.token)
      await releaseOrder(merchant.token, order.id)
      await runFlow('flows/order/check-completed-order.yaml', {
        EXPECTED_RECEIVED: toMaestroPattern(`+${ORDER_USDT} USDT`),
        ...expectedAvailable(ORDER_USDT),
      })
    },
  },
]
