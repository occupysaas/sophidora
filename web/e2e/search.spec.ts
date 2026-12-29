import { expect, test } from '@playwright/test'
import { checkPage, open, unique } from './helpers'

for (const [locale, theme] of [['en', 'light'], ['de', 'dark'], ['he', 'light']] as const) {
  test(`someone searches in ${locale}, ${theme}`, async ({ page }) => {
    // A space's first page has the name of the space, so that needs another word.
    const [word, shop, v2] = ['w' + unique(), 'S' + unique(), '/wiki/api/v2']
    const space = await (await page.request.post(`${v2}/spaces`, { data: { key: 'S' + unique(), name: shop } })).json()
    const add = async (title: string, value: string) => (await (await page.request.post(`${v2}/pages`, { data: { spaceId: space.id, title, body: { representation: 'storage', value } } })).json()).id as string
    const id = await add(`Brakes ${word}`, `<p>Check the pads.</p>`)
    await add(`Tyres ${word}`, `<p>Far from the ${word} pads.</p>`)
    await page.request.post(`/api/sophidora/1/pages/${id}/attachments`, { multipart: { file: { name: `${word}.txt`, mimeType: 'text/plain', buffer: Buffer.from('x') } } })
    // The server reads what changed every second.
    await expect.poll(async () => (await (await page.request.get(`/api/sophidora/1/search?query=${word}`)).json()).results.length, { timeout: 20_000 }).toBe(3)

    await open(page, '/', locale, theme)
    if (test.info().project.name === 'phone') await page.locator('header button').first().click()
    await page.locator('a[href="/search"]:visible').first().click()
    const box = page.locator('main input[type=search]')
    await expect(box).toBeFocused()
    await box.press('Enter')
    await expect(box).toHaveAttribute('aria-invalid', 'true')
    await box.fill(`${word} pads`)
    await box.press('Enter')
    const results = page.locator('main ul[role=list] > li')
    await expect(results).toHaveCount(2)
    await expect(results.filter({ hasText: 'Tyres' }).locator('mark')).toHaveText([word, 'pads'])
    await checkPage(page)
    await box.fill(word)
    const inSpace = page.getByRole('combobox').nth(1)
    await inSpace.fill(shop)
    await page.getByRole('option', { name: shop }).click()
    await box.press('Enter')
    await expect(results).toHaveCount(3)
    await expect(page).toHaveURL(/space=\d+/)
    await expect(results.filter({ hasText: `${word}.txt` }).getByRole('link', { name: 'Brakes' })).toBeVisible()
    await page.screenshot({ path: `test-results/search-${locale}-${test.info().project.name}.png` })
    await checkPage(page)

    await results.filter({ hasText: 'Tyres' }).getByRole('link').click()
    await expect(page.locator('h1')).toHaveText(`Tyres ${word}`)
    await page.goBack()
    await expect(results).toHaveCount(3)
    await expect(inSpace).toHaveValue(shop)
    await page.locator('main input[type=date]').last().fill('2020-01-01')
    await box.press('Enter')
    await expect(results).toHaveCount(0)

    // The same with a query, also a wrong one.
    await page.getByRole('tab').last().click()
    const query = page.locator('main textarea')
    await query.fill('type = page and nothing = 1')
    const send = page.locator('#search-form button[type=submit]')
    await send.click()
    await expect(query).toHaveAttribute('aria-invalid', 'true')
    await expect(page.getByRole('alert').filter({ hasText: 'Line 1, column 17' })).toBeVisible()
    await checkPage(page)
    await query.fill(`title ~ ${word} and type = page order by title`)
    await send.click()
    await expect(results).toHaveCount(2)
    await expect(results.first()).toContainText('Brakes')
    await checkPage(page)
    await page.screenshot({ path: `test-results/search-query-${locale}-${test.info().project.name}.png` })
    await page.reload()
    await expect(query).toHaveValue(/order by title/)
    await expect(results).toHaveCount(2)
  })
}
