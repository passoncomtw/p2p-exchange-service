import { randomInt } from 'crypto'

// 每次執行產生不重複的測試資料，避免和既有資料或平行執行的測試互相干擾

const digits = (length) => Array.from({ length }, () => randomInt(10)).join('')

export const createRunId = () => `${Date.now().toString(36)}${digits(4)}`

// 台灣手機格式：09 開頭 10 碼
export const createPhone = () => `09${digits(8)}`

// 符合 App 註冊規則：至少 8 碼，含英文與數字
export const createAppPassword = () => `E2e${digits(6)}`

export const createMerchant = (runId = createRunId()) => ({
  name: `E2E 商戶 ${runId}`,
  legalEntity: `E2E 測試有限公司 ${runId}`,
  taxId: digits(8),
  contactName: 'E2E 聯絡人',
  contactPhone: createPhone(),
  loginEmail: `e2e-${runId}@example.com`,
})

export const createConsolePassword = () => `E2e-merchant-${digits(6)}`

export const createBankAccount = () => ({
  bankName: 'E2E 測試銀行',
  accountName: 'E2E 測試戶名',
  accountNumber: digits(12),
})

// 1x1 PNG，實名審核只檢查檔案格式
const SAMPLE_PHOTO =
  'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg=='

// 檢查碼正確的虛構身分證字號（A 開頭：加權值 1×1 + 0×9 = 1）
export const createIdNumber = () => {
  const body = `1${digits(7)}`
  const sum = [...body].reduce((total, digit, index) => total + Number(digit) * (8 - index), 1)
  return `A${body}${(10 - (sum % 10)) % 10}`
}

export const createKycSubmission = () => ({
  name: 'E2E 測試',
  idNumber: createIdNumber(),
  frontPhoto: SAMPLE_PHOTO,
  backPhoto: SAMPLE_PHOTO,
})

// 與 App 的 maskPhone 相同：0912345678 顯示為 0912***678
export const maskPhone = (phone) => `${phone.slice(0, 4)}***${phone.slice(-3)}`

// 與 App 的 formatUsdt 相同：千分位、小數無條件捨去到 2 位
export const formatUsdt = (value) => {
  const [integer, fraction = ''] = String(value).split('.')
  const grouped = BigInt(integer).toLocaleString('en-US')
  return `${grouped}.${fraction.padEnd(2, '0').slice(0, 2)}`
}
