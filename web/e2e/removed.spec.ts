import { expect, test } from '@playwright/test'
import { checkPage, open, unique } from './helpers'

const v2 = '/wiki/api/v2'
for (const [locale, theme] of [['en', 'light'], ['de', 'dark'], ['he', 'light']] as const) {
  test(`someone takes pages away and brings them back in ${locale}, ${theme}`, async ({ page }) => {
    const key = 'R' + unique().toUpperCase()
    const space = await (await page.request.post(`${v2}/spaces`, { data: { key, name: 'Home' } })).json()
    const add = async (title: string, parentId?: string) => (await (await page.request.post(`${v2}/pages`, { data: { spaceId: space.id, parentId, title } })).json()).id as string
    const brakes = await add('Brakes')
    const pads = await add('Pads', brakes)
    const old = await add('Old prices')
    const dialog = page.locator('dialog[open]')
    const act = async (n: number) => {
      await page.locator('main [aria-haspopup=menu]').first().click()
      await page.getByRole('menuitem').nth(n).click()
    }
    // The page with those below it, to the trash.
    await open(page, `/pages/${brakes}`, locale, theme)
    await act(-1)
    await dialog.getByRole('checkbox').check()
    await checkPage(page)
    await page.screenshot({ path: `test-results/removed-dialog-${locale}-${test.info().project.name}.png` })
    await dialog.locator('button').last().click()
    await expect(page).not.toHaveURL(new RegExp(`/pages/${brakes}$`))
    // Another one to the archive.
    await page.goto(`/pages/${old}`)
    await act(-2)
    await dialog.locator('button').last().click()
    await expect(page).not.toHaveURL(new RegExp(`/pages/${old}$`))

    await page.goto(`/spaces/${key}/removed`)
    const trash = page.getByRole('tabpanel').locator('visible=true')
    await expect(trash.getByRole('listitem')).toHaveCount(1)
    await expect(trash.getByRole('listitem')).toContainText('1')
    await checkPage(page)
    await page.screenshot({ path: `test-results/removed-${locale}-${test.info().project.name}.png` })
    await trash.getByRole('button').first().click()
    await expect(trash.getByRole('status').filter({ hasText: 'Brakes' })).toBeVisible()
    await expect(trash.getByRole('listitem')).toHaveCount(0)
    expect((await (await page.request.get(`${v2}/pages/${pads}`)).json()).status).toBe('current')

    // What is archived can be read, and brought back on its page.
    await page.getByRole('tab').last().click()
    await page.getByRole('link', { name: 'Old prices' }).click()
    await checkPage(page)
    await page.locator('main h1 ~ button').first().click()
    await expect.poll(async () => (await (await page.request.get(`${v2}/pages/${old}`)).json()).status).toBe('current')

    // For good.
    await page.request.delete(`${v2}/pages/${old}`)
    await page.goto(`/spaces/${key}/removed`)
    await trash.getByRole('button').last().click()
    await checkPage(page)
    await dialog.locator('button').last().click()
    await expect(trash.getByRole('listitem')).toHaveCount(0)
    expect((await page.request.get(`${v2}/pages/${old}`)).status()).toBe(404)
  })
}
