import AxeBuilder from '@axe-core/playwright'
import { expect, type Page } from '@playwright/test'
import { misaligned } from './alignment'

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

/** Checks accessibility, alignment, and that nothing is wider than the window. */
export async function checkPage(page: Page) {
  expect(await misaligned(page)).toEqual([])
  expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
  // Not on by default: targets of at least 24 by 24 pixels.
  const axe = new AxeBuilder({ page }).options({ rules: { 'target-size': { enabled: true } } })
  expect((await axe.analyze()).violations).toEqual([])
}
