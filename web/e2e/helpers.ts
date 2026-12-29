import { execFileSync } from 'node:child_process'
import AxeBuilder from '@axe-core/playwright'
import { expect, type Browser, type Page } from '@playwright/test'
import { misaligned } from './alignment'
import { password } from './setup'

/** Opens a page with a language and theme already chosen. */
export async function open(page: Page, path: string, locale = 'en', theme = 'light') {
  await page.addInitScript(([l, t]) => {
    localStorage.setItem('sophidora.locale', l!)
    localStorage.setItem('sophidora.theme', t!)
  }, [locale, theme])
  await page.goto(path)
  await page.locator('h1').first().waitFor()
  await page.evaluate(() => document.fonts.ready)
}

/** Checks accessibility, alignment, and that nothing is wider than the window. On
 * phones innerWidth grows with what is too wide, so it can't show that. */
export async function checkPage(page: Page) {
  expect(await misaligned(page)).toEqual([])
  expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)).toBeLessThanOrEqual(0)
  // Not on by default: targets of at least 24 by 24 pixels.
  const axe = new AxeBuilder({ page }).options({ rules: { 'target-size': { enabled: true } } })
  expect((await axe.analyze()).violations).toEqual([])
}

export const unique = () => Date.now().toString(36) + Math.random().toString(36).slice(2, 6)

/** Adds someone who isn't an administrator, and signs them in. */
export async function member(browser: Browser, name: string) {
  const email = `${unique()}@example.com`
  execFileSync('../sophidora', ['add-user', '-email', email, '-name', name], { input: password })
  const context = await browser.newContext({ storageState: { cookies: [], origins: [] } })
  expect((await context.request.post('/api/sophidora/1/session', { data: { email, password } })).ok()).toBe(true)
  return context.newPage()
}
