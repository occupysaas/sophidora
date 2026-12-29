import { expect, test } from '@playwright/test'
import { checkPage, member, open, unique } from './helpers'

const v2 = '/wiki/api/v2'
for (const [locale, theme] of [['en', 'light'], ['de', 'dark'], ['he', 'light']] as const) {
  test(`someone makes a template and starts pages from it in ${locale}, ${theme}`, async ({ page, browser }) => {
    const shot = (name: string) => page.screenshot({ path: `test-results/templates-${name}-${locale}-${test.info().project.name}.png` })
    const key = 'T' + unique().toUpperCase()
    const space = await (await page.request.post(`${v2}/spaces`, { data: { key, name: 'Workshop' } })).json()
    const title = 'Report ' + unique()
    await page.request.post(`${v2}/pages`, { data: { spaceId: space.id, title, body: { representation: 'storage', value: '<h2>Done this week</h2><p>Nothing yet</p>' } } })

    // From a page, then changed.
    await open(page, `/spaces/${key}`, locale, theme)
    await page.locator(`a[href="/spaces/${key}/templates"]`).click()
    await expect(page.locator('main h1')).toBeVisible()
    await page.locator('main button').first().click()
    const dialog = page.locator('dialog[open]')
    await dialog.locator('input').first().fill('Weekly')
    await dialog.getByRole('combobox').fill(title)
    await dialog.getByRole('option').first().click()
    await checkPage(page)
    await shot('new')
    await dialog.locator('button[type=submit]').click()
    const text = dialog.locator('.ProseMirror')
    await expect(text).toContainText('Done this week')
    await text.click()
    await page.keyboard.press('ControlOrMeta+End')
    await page.keyboard.type(' so far')
    await checkPage(page)
    await shot('edit')
    await dialog.locator('button[type=submit]').click()
    await expect(dialog).toHaveCount(0)
    await expect(page.locator('main').getByRole('listitem')).toHaveText(['Weekly'])
    await checkPage(page)
    await shot('list')

    // A page from it, which opens in the editor.
    await page.goto(`/pages/${space.homepageId}`)
    const create = async (name: string, choose: () => Promise<void>) => {
      await page.locator('main h1 ~ button').nth(1).click()
      await dialog.locator('input').first().fill(name)
      await dialog.getByRole('combobox').click()
      await choose()
    }
    await create('Week 1', async () => {
      await expect(dialog.getByRole('option')).toHaveCount(5)
      await dialog.getByRole('option', { name: 'Weekly' }).click()
      await checkPage(page)
      await shot('choose')
    })
    await dialog.locator('button[type=submit]').click()
    await expect(text).toContainText('Nothing yet so far')
    await dialog.locator('button[type=submit]').click()
    await expect(page.locator('main article')).toContainText('Nothing yet so far')
    await expect(page.locator('main h1')).toHaveText('Week 1')

    // Those that come with Sophidora.
    for (const n of [1, 2, 3, 4]) {
      await create(`Ours ${n}`, () => dialog.getByRole('option').nth(n).click())
      await dialog.locator('button[type=submit]').click()
      await expect(text.locator('[data-level]')).not.toHaveCount(0)
      await dialog.locator('button[type=submit]').click()
      await expect(page.locator('main h1')).toHaveText(`Ours ${n}`)
    }
    await checkPage(page)
    await shot('ours')

    // Someone else can use them, but not change them.
    const reader = await member(browser, 'Kim')
    await reader.goto(`/spaces/${key}/templates`)
    await expect(reader.locator('main').getByRole('listitem')).toHaveText(['Weekly'])
    await expect(reader.locator('main button')).toHaveCount(0)
    await reader.context().close()

    await page.goto(`/spaces/${key}/templates`)
    await page.locator('main li button').click()
    await text.waitFor()
    await dialog.locator('button:not([type=submit])').last().locator('xpath=preceding-sibling::button').last().click()
    await dialog.last().locator('button').last().click()
    await expect(page.locator('main').getByRole('listitem')).toHaveCount(0)
  })
}
