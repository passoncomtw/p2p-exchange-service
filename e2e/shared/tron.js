import { createHash, randomBytes } from 'crypto'

const BASE58 = '123456789ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz'
const ADDRESS_PREFIX = 0x41

const sha256 = (data) => createHash('sha256').update(data).digest()

/** 產生檢查碼正確的隨機 Tron 地址；沒有對應的私鑰，只能用於不會廣播的提幣 */
export const createTronAddress = () => {
  const payload = Buffer.concat([Buffer.from([ADDRESS_PREFIX]), randomBytes(20)])
  const checksum = sha256(sha256(payload)).subarray(0, 4)
  let value = BigInt(`0x${Buffer.concat([payload, checksum]).toString('hex')}`)
  let address = ''
  while (value > 0n) {
    address = BASE58[Number(value % 58n)] + address
    value /= 58n
  }
  return address
}
