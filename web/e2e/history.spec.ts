import { expect, test, type Page } from '@playwright/test'
import { checkPage, open } from './helpers'

/** A page with these texts as its versions, in storage format. */
async function history(page: Page, ...texts: string[]) {
  const send = async (method: 'post' | 'put', path: string, data: object) => {
    const reply = await page.request[method]('/wiki/api/v2' + path, { data })
    expect(reply.ok()).toBe(true)
    return reply.json()
  }
  const space = await send('post', '/spaces', { key: 'H' + Date.now().toString(36) + Math.random().toString(36).slice(2, 6), name: 'Home' })
  const body = (value: string) => ({ representation: 'storage', value })
  const { id } = await send('post', '/pages', { spaceId: space.id, title: 'Brakes', body: body(texts[0]!) })
  for (const [i, value] of texts.slice(1).entries()) await send('put', `/pages/${id}`, { id, status: 'current', title: 'Brakes', body: body(value), version: { number: i + 2, message: `Change ${i + 1}` } })
  return id as string
}

test('someone compares versions and brings one back', async ({ page }) => {
  const id = await history(page, '<p>Check the old pads.</p>', '<p>Check the new pads.</p>', '<p>Check the new pads.</p><p>Order more.</p>')
  await open(page, `/pages/${id}`)
  await page.getByRole('button', { name: 'More actions' }).click()
  await page.getByRole('menuitem', { name: 'History' }).click()
  const dialog = page.locator('dialog[open]')
  await expect(dialog.locator('ins')).toHaveText('Order more.')
  await dialog.getByRole('button', { name: 'Version 2 ' }).click()
  await expect(dialog.locator('ins')).toHaveText('new')
  await expect(dialog.locator('del')).toHaveText('old')
  await dialog.getByRole('button', { name: 'Version 1 ' }).click()
  await dialog.getByLabel('Compare with').fill('3')
  await dialog.getByRole('option', { name: 'Version 3' }).click()
  await expect(dialog.locator('ins')).toHaveText(['new', 'Order more.'])
  await dialog.getByRole('tab', { name: 'Page' }).click()
  await expect(dialog.locator('.page-text')).toHaveText('Check the old pads.')
  await dialog.getByRole('button', { name: 'Restore' }).click()
  await expect(dialog).toHaveCount(0)
  await expect(page.locator('main article > div > .page-text')).toHaveText('Check the old pads.')
})

for (const [locale, theme] of [['en', 'dark'], ['de', 'light'], ['he', 'light']] as const) {
  test(`history in ${locale}, ${theme}`, async ({ page }) => {
    const id = await history(page, '<p>One</p>', ...Array.from({ length: 26 }, (_, i) => `<p>One ${'x'.repeat(200)}</p><p>Two ${i}</p>`))
    await open(page, `/pages/${id}`, locale, theme)
    await page.locator('main [aria-haspopup=menu]').click()
    await page.getByRole('menuitem').first().click()
    const dialog = page.locator('dialog[open]')
    await expect(dialog.locator('ins').first()).toBeVisible()
    // The text is English in every language of the interface.
    await expect(dialog.locator('p[dir=auto]', { has: page.locator('ins') }).first()).toHaveCSS('direction', 'ltr')
    await expect(dialog.locator('ol li')).toHaveCount(25)
    await checkPage(page)
    await dialog.locator('nav button').last().click()
    await expect(dialog.locator('ol li')).toHaveCount(2)
    await dialog.getByRole('tab').last().click()
    await checkPage(page)
  })
}
