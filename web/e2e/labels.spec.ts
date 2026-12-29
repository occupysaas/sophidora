import { expect, test } from '@playwright/test'
import { checkPage, open, unique } from './helpers'

const v2 = '/wiki/api/v2'
for (const [locale, theme] of [['en', 'light'], ['de', 'dark'], ['he', 'light']] as const) {
  test(`someone labels a page and finds it by the label in ${locale}, ${theme}`, async ({ page }) => {
    const [word, used] = ['how to ' + unique(), 'used-' + unique()]
    const label = word.replaceAll(' ', '-')
    const space = await (await page.request.post(`${v2}/spaces`, { data: { key: 'L' + unique(), name: 'Home' } })).json()
    const add = async (title: string) => (await (await page.request.post(`${v2}/pages`, { data: { spaceId: space.id, title } })).json()).id as string
    const [brakes, tyres] = [await add('Brakes'), await add('Tyres')]
    await page.request.post(`/api/sophidora/1/pages/${tyres}/labels`, { data: { add: [used] } })

    await open(page, `/pages/${brakes}`, locale, theme)
    const dialog = page.locator('dialog[open]')
    const change = page.locator('main article').getByRole('button').first()
    const box = dialog.getByRole('combobox')
    await change.click()
    await expect(box).toBeFocused()
    // One that is new, and one that another page has.
    await box.fill(word.toUpperCase())
    await dialog.getByRole('option', { name: label }).click()
    await box.fill(used.slice(0, -1))
    await dialog.locator(`[role=option][data-value="${used}"]`).click()
    await expect(dialog.getByRole('listitem')).toHaveText([label, used])
    await checkPage(page)
    await page.screenshot({ path: `test-results/labels-dialog-${locale}-${test.info().project.name}.png` })
    await dialog.locator('button').last().click()
    const chips = page.locator('main article ul').first().getByRole('link')
    await expect(chips).toHaveText([label, used])
    await checkPage(page)
    await page.screenshot({ path: `test-results/labels-${locale}-${test.info().project.name}.png` })

    // One goes again.
    await change.click()
    await dialog.getByRole('listitem').first().getByRole('button').click()
    await dialog.locator('button').last().click()
    await expect(chips).toHaveText([used])
    await page.reload()
    await expect(chips).toHaveText([used])

    // The server reads new pages every second.
    await expect.poll(async () => (await (await page.request.get(`/api/sophidora/1/search?label=${used}`)).json()).results.length, { timeout: 20_000 }).toBe(2)
    await chips.click()
    const results = page.locator('main ul[role=list] > li')
    await expect(results).toHaveCount(2)
    await expect(page.getByRole('combobox').first()).toHaveValue(used)
    await checkPage(page)
    await page.screenshot({ path: `test-results/labels-search-${locale}-${test.info().project.name}.png` })
    await page.locator('main input[type=search]').fill('tyres')
    await page.locator('main input[type=search]').press('Enter')
    await expect(results).toHaveCount(1)
  })
}
