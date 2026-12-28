import { readFile } from 'fs/promises'
import path from 'path'
import { fileURLToPath } from 'url'

export const CALLBACK_LOG = path.join(path.dirname(fileURLToPath(import.meta.url)), 'output', 'callbacks.jsonl')

/** 該筆交易收到的綠界回調，依收到順序 */
export const findCallbacks = async (merchantTradeNo) => {
  const content = await readFile(CALLBACK_LOG, 'utf8').catch(() => '')
  return content
    .split('\n')
    .filter(Boolean)
    .map((line) => JSON.parse(line))
    .filter(({ body }) => new URLSearchParams(body).get('MerchantTradeNo') === merchantTradeNo)
}
