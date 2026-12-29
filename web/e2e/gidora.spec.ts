import { spawn, type ChildProcess } from 'node:child_process'
import { createHash, randomBytes } from 'node:crypto'
import { createServer, type Server } from 'node:http'
import { createServer as createNetServer } from 'node:net'
import { expect, test, type Page } from '@playwright/test'
import { checkPage, open, unique } from './helpers'
import { password } from './setup'

const clientId = 'sophidora-e2e'
const clientSecret = 'sophidora-e2e-secret'
const tokenKey = '0102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f20'

interface FakeIssue {
  key: string
  summary: string
  status: string
  statusCategory: string
  issueType: string
  assignee: string
  allowed: string[]
}

const fakeIssues: FakeIssue[] = [
  { key: 'BIKE-1', summary: 'Replace worn brake pads', status: 'In Progress', statusCategory: 'indeterminate', issueType: 'Task', assignee: 'Ada Bello', allowed: ['alice', 'bob'] },
  { key: 'BIKE-2', summary: 'True the rear wheel', status: 'Done', statusCategory: 'done', issueType: 'Bug', assignee: 'Mei Tanaka', allowed: ['alice', 'bob'] },
  { key: 'SEC-9', summary: 'Private audit checklist', status: 'To Do', statusCategory: 'new', issueType: 'Task', assignee: 'Ada Bello', allowed: ['alice'] },
]

function beanOf(i: FakeIssue) {
  return {
    key: i.key,
    fields: {
      summary: i.summary,
      status: { name: i.status, statusCategory: { key: i.statusCategory } },
      issuetype: { name: i.issueType },
      assignee: { displayName: i.assignee },
    },
  }
}

async function freePort(): Promise<number> {
  return new Promise((resolve, reject) => {
    const s = createNetServer()
    s.listen(0, '127.0.0.1', () => {
      const addr = s.address()
      s.close(() => (addr && typeof addr === 'object' ? resolve(addr.port) : reject(new Error('no port'))))
    })
  })
}

async function startFakeGidora() {
  let activePersona = 'alice'
  const codes = new Map<string, { user: string; challenge: string; redirect: string }>()
  const tokens = new Map<string, string>()

  const server: Server = createServer(async (req, res) => {
    const u = new URL(req.url!, `http://${req.headers.host}`)
    const base = `http://${req.headers.host}`

    if (u.pathname === '/.well-known/oauth-authorization-server') {
      res.writeHead(200, { 'Content-Type': 'application/json' })
      res.end(JSON.stringify({
        issuer: base,
        authorization_endpoint: `${base}/oauth/authorize`,
        token_endpoint: `${base}/oauth/token`,
        revocation_endpoint: `${base}/oauth/revoke`,
        authorization_response_iss_parameter_supported: true,
      }))
      return
    }

    if (u.pathname === '/oauth/authorize') {
      const state = u.searchParams.get('state') ?? ''
      const challenge = u.searchParams.get('code_challenge') ?? ''
      const method = u.searchParams.get('code_challenge_method') ?? ''
      const redirect = u.searchParams.get('redirect_uri') ?? ''
      if (method !== 'S256' || !challenge || !redirect) {
        res.writeHead(400).end('bad authorize')
        return
      }
      const code = randomBytes(16).toString('hex')
      codes.set(code, { user: activePersona, challenge, redirect })
      const back = new URL(redirect)
      back.searchParams.set('code', code)
      back.searchParams.set('state', state)
      back.searchParams.set('iss', base)
      res.writeHead(302, { Location: back.toString() }).end()
      return
    }

    if (u.pathname === '/oauth/token' && req.method === 'POST') {
      const expected = 'Basic ' + Buffer.from(`${clientId}:${clientSecret}`).toString('base64')
      if (req.headers.authorization !== expected) {
        res.writeHead(401).end()
        return
      }
      const raw = await new Promise<string>((resolve) => {
        let data = ''
        req.on('data', (c) => (data += c))
        req.on('end', () => resolve(data))
      })
      const form = new URLSearchParams(raw)
      const code = form.get('code') ?? ''
      const verifier = form.get('code_verifier') ?? ''
      const entry = codes.get(code)
      codes.delete(code)
      const computed = createHash('sha256').update(verifier).digest('base64url')
      if (!entry || entry.challenge !== computed || entry.redirect !== form.get('redirect_uri')) {
        res.writeHead(400).end()
        return
      }
      const access = 'at-' + randomBytes(12).toString('hex')
      const refresh = 'rt-' + randomBytes(12).toString('hex')
      tokens.set(access, entry.user)
      res.writeHead(200, { 'Content-Type': 'application/json' })
      res.end(JSON.stringify({ access_token: access, refresh_token: refresh, token_type: 'Bearer', expires_in: 3600 }))
      return
    }

    if (u.pathname === '/oauth/revoke' && req.method === 'POST') {
      res.writeHead(200).end()
      return
    }

    if (u.pathname === '/rest/api/3/search/jql' && req.method === 'POST') {
      const auth = req.headers.authorization ?? ''
      const tok = auth.startsWith('Bearer ') ? auth.slice(7) : ''
      const user = tokens.get(tok)
      if (!user) {
        res.writeHead(401).end()
        return
      }
      const raw = await new Promise<string>((resolve) => {
        let data = ''
        req.on('data', (c) => (data += c))
        req.on('end', () => resolve(data))
      })
      const body = JSON.parse(raw) as { jql: string; maxResults?: number }
      let list = fakeIssues.filter((i) => i.allowed.includes(user))
      const keyIn = /^key IN \(([^)]+)\)$/.exec(body.jql)
      if (keyIn) {
        const wanted = new Set(keyIn[1]!.split(',').map((k) => k.trim()))
        list = list.filter((i) => wanted.has(i.key))
      }
      const limit = body.maxResults ?? 20
      res.writeHead(200, { 'Content-Type': 'application/json' })
      res.end(JSON.stringify({
        issues: list.slice(0, limit).map(beanOf),
        isLast: list.length <= limit,
      }))
      return
    }

    res.writeHead(404).end()
  })

  await new Promise<void>((resolve) => server.listen(0, '127.0.0.1', resolve))
  const addr = server.address() as { port: number }
  return {
    url: `http://127.0.0.1:${addr.port}`,
    setPersona(who: string) { activePersona = who },
    close: () => new Promise<void>((resolve) => server.close(() => resolve())),
  }
}

async function signIn(page: Page, baseUrl: string, email: string) {
  const res = await page.request.post(`${baseUrl}/api/sophidora/1/session`, { data: { email, password } })
  expect(res.ok()).toBe(true)
}

async function addUser(email: string, name: string, admin = false) {
  const args = ['add-user', '-email', email, '-name', name, ...(admin ? ['-admin'] : [])]
  const child = spawn('../sophidora', args)
  child.stdin.write(password + '\n')
  child.stdin.end()
  await new Promise<void>((resolve, reject) => child.on('close', (c) => (c === 0 ? resolve() : reject(new Error(`add-user exited ${c}`)))))
}

test.describe('Gidora issues on pages', () => {
  let fakeGidora: Awaited<ReturnType<typeof startFakeGidora>>
  let proc: ChildProcess
  let siteUrl: string
  let emailA: string
  let emailB: string

  test.beforeAll(async () => {
    fakeGidora = await startFakeGidora()
    const port = await freePort()
    siteUrl = `http://127.0.0.1:${port}`
    proc = spawn('../sophidora', [], {
      env: {
        ...process.env,
        SOPHIDORA_ADDR: `127.0.0.1:${port}`,
        SOPHIDORA_URL: siteUrl,
        SOPHIDORA_GIDORA_URL: fakeGidora.url,
        SOPHIDORA_GIDORA_CLIENT_ID: clientId,
        SOPHIDORA_GIDORA_CLIENT_SECRET: clientSecret,
        SOPHIDORA_GIDORA_TOKEN_KEY: tokenKey,
      },
      stdio: 'pipe',
    })
    let ready = false
    for (let i = 0; i < 60; i++) {
      try {
        const r = await fetch(`${siteUrl}/healthz`)
        if (r.ok) {
          ready = true
          break
        }
      } catch {
        // wait until ready
      }
      await new Promise((r) => setTimeout(r, 250))
    }
    if (!ready) throw new Error('sophidora with Gidora failed to start')
    emailA = `alice-${unique()}@example.com`
    emailB = `bob-${unique()}@example.com`
    await Promise.all([addUser(emailA, 'Alice Editor', true), addUser(emailB, 'Bob Reader')])
  })

  test.afterAll(async () => {
    proc?.kill('SIGTERM')
    await fakeGidora?.close()
  })

  test.describe.serial('end-to-end flow', () => {
    let pageUrl: string

    test('connects per user, shows live pasted issue pills and JQL block in light mode', async ({ browser }) => {
      const ctxA = await browser.newContext({ storageState: { cookies: [], origins: [] } })
      const pageA = await ctxA.newPage()
      await signIn(pageA, siteUrl, emailA)

      const space = await (await pageA.request.post(`${siteUrl}/wiki/api/v2/spaces`, {
        data: { key: 'G' + unique(), name: 'Tracker' },
      })).json()
      const created = await (await pageA.request.post(`${siteUrl}/wiki/api/v2/pages`, {
        data: {
          spaceId: space.id,
          title: 'Release Checklist',
          body: {
            representation: 'storage',
            value: `<p>See <a href="${fakeGidora.url}/browse/BIKE-1">${fakeGidora.url}/browse/BIKE-1</a> and <a href="${fakeGidora.url}/issues/SEC-9">${fakeGidora.url}/issues/SEC-9</a>.</p>`,
          },
        },
      })).json()
      pageUrl = `${siteUrl}/pages/${created.id}`

      // Before connecting, User A sees Connect Gidora prompts and never leaked data.
      await open(pageA, pageUrl, 'en', 'light')
      const textA = pageA.locator('main article > div > .page-text')
      await expect(textA.getByRole('link', { name: 'Connect Gidora' }).first()).toBeVisible()
      await expect(textA).not.toContainText('Replace worn brake pads')

      // User A connects via real OAuth PKCE redirect.
      fakeGidora.setPersona('alice')
      await textA.getByRole('link', { name: 'Connect Gidora' }).first().click()
      await expect(pageA).toHaveURL(pageUrl)
      await expect(textA).toContainText('Replace worn brake pads')
      await expect(textA).toContainText('In Progress')
      await expect(textA).toContainText('Private audit checklist')

      // User A adds a "Gidora issues" block through the editor modal.
      await pageA.locator('main h1 ~ button').first().click()
      const editDialog = pageA.locator('dialog[open]').first()
      const editor = editDialog.locator('.ProseMirror')
      await expect(editor).toBeFocused()
      await pageA.keyboard.press('End')
      await editDialog.locator('[aria-haspopup=menu]').first().click()
      await pageA.getByRole('menuitem', { name: 'Gidora issues' }).click()

      const gidoraModal = pageA.locator('dialog[open]').last()
      await gidoraModal.locator('input').first().fill('project = BIKE ORDER BY updated DESC')
      await gidoraModal.locator('input[type=number]').fill('10')
      await gidoraModal.locator('button[type=submit]').click()
      await expect(editor).toContainText('project = BIKE ORDER BY updated DESC')
      await editDialog.locator('button[type=submit]').click()
      await expect(pageA.locator('dialog[open]')).toHaveCount(0)

      // Live JQL table renders all issues Alice can see.
      await expect(textA.locator('.page-gidora-block')).toContainText('Replace worn brake pads')
      await expect(textA.locator('.page-gidora-block')).toContainText('True the rear wheel')
      await expect(textA.locator('.page-gidora-block')).toContainText('Private audit checklist')
      await checkPage(pageA)
      await pageA.screenshot({ path: `test-results/gidora-light-${test.info().project.name}.png`, fullPage: true })
      await ctxA.close()
    })

    test('renders cleanly in dark mode (de) and RTL (he)', async ({ browser }) => {
      const ctxA = await browser.newContext({ storageState: { cookies: [], origins: [] } })
      const pageA = await ctxA.newPage()
      await signIn(pageA, siteUrl, emailA)
      const textA = pageA.locator('main article > div > .page-text')

      await open(pageA, pageUrl, 'de', 'dark')
      await expect(textA.locator('.page-gidora-block')).toContainText('Replace worn brake pads')
      await checkPage(pageA)
      await pageA.screenshot({ path: `test-results/gidora-dark-${test.info().project.name}.png`, fullPage: true })

      await open(pageA, pageUrl, 'he', 'light')
      await expect(textA.locator('.page-gidora-block')).toContainText('Replace worn brake pads')
      await checkPage(pageA)
      await ctxA.close()
    })

    test('enforces per-viewer isolation and supports disconnecting from Account', async ({ browser }) => {
      const ctxB = await browser.newContext({ storageState: { cookies: [], origins: [] } })
      const pageB = await ctxB.newPage()
      await signIn(pageB, siteUrl, emailB)
      await open(pageB, pageUrl, 'en', 'light')
      const textB = pageB.locator('main article > div > .page-text')
      await expect(textB.getByRole('link', { name: 'Connect Gidora' }).first()).toBeVisible()
      await expect(textB).not.toContainText('Private audit checklist')
      await expect(textB).not.toContainText('Replace worn brake pads')

      fakeGidora.setPersona('bob')
      await textB.getByRole('link', { name: 'Connect Gidora' }).first().click()
      await expect(pageB).toHaveURL(pageUrl)
      await expect(textB).toContainText('Replace worn brake pads')
      await expect(textB).toContainText('This issue doesn’t exist, or you can’t see it.')
      await expect(textB).not.toContainText('Private audit checklist')
      await checkPage(pageB)

      // Account page shows Gidora connection and allows disconnecting.
      await open(pageB, `${siteUrl}/account`, 'en', 'light')
      await expect(pageB.getByRole('button', { name: 'Disconnect Gidora' })).toBeVisible()
      await checkPage(pageB)
      await pageB.getByRole('button', { name: 'Disconnect Gidora' }).click()
      await expect(pageB.getByRole('link', { name: 'Connect Gidora' })).toBeVisible()

      await ctxB.close()
    })
  })
})
