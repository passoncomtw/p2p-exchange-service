// 對外網址的入口：把請求原樣轉給後端，並記錄綠界回調，供測試重送同一份通知
// 用法：node ecpay/callback-proxy.js（8889 -> 8888）
import { appendFile, mkdir } from 'fs/promises'
import http from 'http'
import path from 'path'
import { CALLBACK_LOG } from './callback-log.js'

const LISTEN_PORT = 8889
const BACKEND = { host: '127.0.0.1', port: 8888 }
const CALLBACK_PREFIX = '/webhook/ecpay/'

const readBody = async (stream) => {
  const chunks = []
  for await (const chunk of stream) chunks.push(chunk)
  return Buffer.concat(chunks)
}

await mkdir(path.dirname(CALLBACK_LOG), { recursive: true })

http.createServer(async (req, res) => {
  const body = await readBody(req)
  const upstream = http.request({ ...BACKEND, method: req.method, path: req.url, headers: req.headers }, async (reply) => {
    const replyBody = await readBody(reply)
    if (req.url.startsWith(CALLBACK_PREFIX)) {
      await appendFile(CALLBACK_LOG, `${JSON.stringify({ path: req.url, body: body.toString(), reply: replyBody.toString() })}\n`)
    }
    res.writeHead(reply.statusCode, reply.headers)
    res.end(replyBody)
  })
  upstream.on('error', () => res.writeHead(502).end())
  upstream.end(body)
}).listen(LISTEN_PORT, '127.0.0.1')
