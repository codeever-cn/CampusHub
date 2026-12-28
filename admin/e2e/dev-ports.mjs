// 三个开发服务同时启动后运行。仅检查登录页和未登录响应，不写入演示库。
import assert from 'node:assert/strict'
import { chromium } from 'playwright-core'

const browser = await chromium.launch({ channel: process.env.CAMPUSHUB_E2E_BROWSER || 'chrome' })
try {
  const apps = [
    [5173, '欢迎回来', '登录', '/api/v2/login'],
    [5174, '管理员登录', '登录管理端', '/api/v2/admin/login']
  ]
  await Promise.all(apps.map(async ([port, heading, submit, loginPath]) => {
    const origin = 'http://127.0.0.1:' + port
    const page = await browser.newPage()
    await page.goto(origin, { timeout: 20000 })
    await page.getByText(heading, { exact: true }).first().waitFor({ timeout: 15000 })
    const result = await page.evaluate(async () => {
      const response = await fetch('/api/v2/me', { headers: { 'Content-Type': 'application/json' } })
      const body = await response.json().catch(() => null)
      return [response.status, body?.code]
    })
    assert.deepEqual(result, [401, 'invalid_session'], origin + ' 的接口转发异常，请检查 8080 上的 Go 服务')
    // 拦截表单提交，验证页面本身也使用当前端口，无需真实账号。
    await page.route('**/api/v2/**', route => route.fulfill({ status: 401, json: {} }))
    const inputs = page.locator('input:visible')
    await inputs.nth(0).fill('demo')
    await inputs.nth(1).fill('demo')
    const [request] = await Promise.all([
      page.waitForRequest(req => req.method() === 'POST', { timeout: 5000 }),
      page.getByText(submit, { exact: true }).first().click()
    ])
    assert.equal(request.url(), origin + loginPath)
    console.log(origin, heading, '页面、登录地址及接口转发通过')
  }))
} finally {
  await browser.close()
}
