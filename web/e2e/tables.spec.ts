import { expect, test, type Page } from '@playwright/test'
import { checkPage, open, unique } from './helpers'

const v2 = '/wiki/api/v2'
async function create(page: Page, value: string) {
  const space = await (await page.request.post(`${v2}/spaces`, { data: { key: 'T' + unique(), name: 'Home' } })).json()
  return (await (await page.request.post(`${v2}/pages`, { data: { spaceId: space.id, title: 'Prices', body: { representation: 'storage', value } } })).json()).id as string
}
const storage = async (page: Page, id: string): Promise<string> => (await (await page.request.get(`${v2}/pages/${id}?body-format=storage`)).json()).body.storage.value

for (const [locale, theme] of [['en', 'light'], ['de', 'dark'], ['he', 'light']] as const) {
  test(`someone makes a table in ${locale}, ${theme}`, async ({ page }) => {
    const id = await create(page, '')
    await open(page, `/pages/${id}`, locale, theme)
    const publish = page.locator('dialog[open] button[type=submit]')
    const menu = (n: number) => page.locator('dialog[open] [role=group] [aria-haspopup=menu]').nth(n)
    const use = async (n: number, item: number) => {
      await menu(n).click()
      await page.getByRole('menuitem').nth(item).click()
    }
    await page.locator('main h1 ~ button').first().click()
    const text = page.locator('dialog[open] .ProseMirror')
    await expect(text).toBeFocused()
    await page.locator('dialog[open] [role=toolbar] button').nth(12).click()
    for (const word of ['Part', 'Price', 'Shelf', 'Pad', '12']) {
      await page.keyboard.type(word)
      await page.keyboard.press('Tab')
    }
    await page.keyboard.press('Shift+Tab')
    await expect(text.locator('table')).toBeVisible()
    await menu(1).click()
    await checkPage(page)
    await page.screenshot({ path: `test-results/table-${locale}-${test.info().project.name}.png` })
    await page.keyboard.press('Escape')
    await use(0, 1) // a row below
    await use(1, 4) // the width of the column
    const width = page.locator('dialog[open] input[type=number]')
    await width.fill('7')
    await width.press('Enter')
    await expect(width).toHaveAttribute('aria-invalid', 'true')
    await checkPage(page)
    await width.fill('150')
    await width.press('Enter')
    await expect(text).toBeFocused()
    await publish.click()
    await expect(page.locator('dialog[open]')).toHaveCount(0)
    const [h, d] = [(s: string) => `<th><p>${s}</p></th>`, (s: string) => (s ? `<td><p>${s}</p></td>` : '<td><p/></td>')]
    expect(await storage(page, id)).toBe(`<table><colgroup><col/><col style="width: 150px;"/><col/></colgroup><tbody><tr>${h('Part')}${h('Price')}${h('Shelf')}</tr>`
      + `<tr>${d('Pad')}${d('12')}${d('')}</tr><tr>${d('')}${d('')}${d('')}</tr><tr>${d('')}${d('')}${d('')}</tr></tbody></table>`)
    const shown = page.locator('main .page-text th').nth(1)
    expect(Math.round((await shown.boundingBox())!.width)).toBe(150)
  })
}

test('a wide table scrolls by itself, and a mouse can drag its columns', async ({ page }) => {
  test.skip(test.info().project.name === 'phone', 'There is no mouse on a phone.')
  const row = (...cells: string[]) => `<tr>${cells.map((c) => `<td><p>${c}</p></td>`).join('')}</tr>`
  const id = await create(page, `<table><colgroup><col style="width: 200px;"/><col style="width: 2000px;"/></colgroup><tbody>${row('One', 'Two')}</tbody></table><table><tbody>${row('שלום', 'עולם')}</tbody></table>`)
  await open(page, `/pages/${id}`)
  await checkPage(page)
  expect(await page.locator('main .page-table').first().evaluate((e) => e.scrollWidth > e.clientWidth)).toBe(true)
  await page.locator('main h1 ~ button').first().click()
  const text = page.locator('dialog[open] .ProseMirror')
  const drag = async (cell: string, by: number, rtl = false) => {
    const box = (await text.locator('td', { hasText: cell }).boundingBox())!
    const x = rtl ? box.x + 2 : box.x + box.width - 2
    await page.mouse.move(x, box.y + 10)
    await expect(page.locator('.on-column-edge')).toHaveCount(1)
    await page.mouse.down()
    await page.mouse.move(x + by, box.y + 10, { steps: 3 })
    await page.mouse.up()
    return Math.round(box.width)
  }
  await drag('One', 60)
  expect(Math.round((await text.locator('td', { hasText: 'One' }).boundingBox())!.width)).toBe(260)
  const before = await drag('שלום', -40, true)
  await page.locator('dialog[open]').getByRole('button', { name: 'Publish', exact: true }).click()
  await expect(page.locator('dialog[open]')).toHaveCount(0)
  const saved = await storage(page, id)
  expect(saved).toContain('<col style="width: 260px;"/><col style="width: 2000px;"/>')
  expect(Math.abs(Number(/<col style="width: (\d+)px;"\/><col\/>/.exec(saved)?.[1]) - before - 40)).toBeLessThanOrEqual(1)
})
