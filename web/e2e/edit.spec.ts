import { readdirSync, readFileSync } from 'node:fs'
import { expect, test, type Page } from '@playwright/test'
import { checkPage, open } from './helpers'

const v2 = '/wiki/api/v2'
async function create(page: Page, value: string, title = 'Brakes') {
  const key = 'E' + Date.now().toString(36) + Math.random().toString(36).slice(2, 6)
  const space = await (await page.request.post(`${v2}/spaces`, { data: { key, name: 'Home' } })).json()
  const reply = await page.request.post(`${v2}/pages`, { data: { spaceId: space.id, title, body: { representation: 'storage', value } } })
  expect(reply.status()).toBe(200)
  return (await reply.json()).id as string
}
const storage = async (page: Page, id: string): Promise<string> => (await (await page.request.get(`${v2}/pages/${id}?body-format=storage`)).json()).body.storage.value
const parts = (page: Page) => {
  const dialog = page.locator('dialog[open]').first()
  return { dialog, text: dialog.locator('.ProseMirror'), publish: dialog.getByRole('button', { name: 'Publish', exact: true }), tool: (name: string) => dialog.getByRole('toolbar').getByRole('button', { name }) }
}
const edit = (page: Page) => page.getByRole('button', { name: 'Edit', exact: true }).click()

test('someone writes a page', async ({ page }) => {
  const id = await create(page, '')
  await open(page, `/pages/${id}`)
  await edit(page)
  const { dialog, text, publish, tool } = parts(page)
  await expect(text).toBeFocused()
  await page.keyboard.type('# Opening hours')
  await page.keyboard.press('Enter')
  await page.keyboard.type('Monday, **9 to 18**. ')
  await tool('Link').click()
  await dialog.getByLabel('Or an address').fill('example.com')
  await page.keyboard.press('Enter')
  await page.keyboard.press('Enter')
  await page.keyboard.type('- Pads')
  await page.keyboard.press('Enter')
  await page.keyboard.type('Discs')
  await page.keyboard.press('Enter')
  await page.keyboard.press('Enter')
  await tool('Task list').click()
  await page.keyboard.type('Order pads')
  await dialog.getByRole('checkbox', { name: 'Done' }).check()
  await dialog.getByLabel('What changed').fill('First text')
  await publish.click()
  await expect(dialog).toHaveCount(0)
  await expect(page.locator('main article > div > .page-text h2')).toHaveText('Opening hours')
  expect(await storage(page, id)).toBe('<h1>Opening hours</h1><p>Monday, <strong>9 to 18</strong>. <a href="https://example.com">https://example.com</a></p><ul><li><p>Pads</p></li><li><p>Discs</p></li></ul>'
    + '<ac:task-list><ac:task><ac:task-id>1</ac:task-id><ac:task-status>complete</ac:task-status><ac:task-body><p>Order pads</p></ac:task-body></ac:task></ac:task-list>')
})

test('text from another program can be pasted', async ({ page }) => {
  const id = await create(page, '')
  await open(page, `/pages/${id}`)
  await edit(page)
  const { dialog, text, publish } = parts(page)
  await expect(text).toBeFocused()
  await text.evaluate((element) => {
    const clipboardData = new DataTransfer()
    clipboardData.setData('text/html', '<html><body><!--StartFragment--><p class="MsoNormal">One\u000btwo\u0001<o:p></o:p></p><table><tr><td>Pad</td><td>12</td></tr></table><p onclick="x()">End</p><!--EndFragment--></body></html>')
    clipboardData.setData('text/plain', 'x')
    element.dispatchEvent(new ClipboardEvent('paste', { clipboardData, bubbles: true, cancelable: true }))
  })
  await publish.click()
  await expect(dialog).toHaveCount(0)
  expect(await storage(page, id)).toBe('<p>One two</p><table><tbody><tr><td><p>Pad</p></td><td><p>12</p></td></tr></tbody></table><p>End</p>')
})

test('a draft is kept, and nothing is lost when someone else publishes first', async ({ page }) => {
  const id = await create(page, '<p>Old text</p>')
  await open(page, `/pages/${id}`)
  await edit(page)
  const { dialog, text, publish } = parts(page)
  await expect(text).toBeFocused()
  await page.keyboard.press('ControlOrMeta+End')
  await page.keyboard.type(' and mine')
  await expect(dialog.getByText('Draft saved')).toBeVisible()
  await page.keyboard.type(', too')
  // Closing saves the rest at once.
  await dialog.getByRole('button', { name: 'Close' }).last().click()
  await expect(page.getByText('You have a draft of this page')).toBeVisible()
  await expect(page.locator('main article > div > .page-text')).toHaveText('Old text')

  const theirs = { id, status: 'current', title: 'Brakes', body: { representation: 'storage', value: '<p>Old text and theirs</p>' }, version: { number: 2 } }
  expect((await page.request.put(`${v2}/pages/${id}`, { data: theirs })).status()).toBe(200)
  await page.reload()
  await edit(page)
  await expect(text).toHaveText('Old text and mine, too')
  await expect(dialog.getByText('Someone else published this page after you started.')).toBeVisible()
  await publish.click()
  const conflict = page.getByRole('dialog', { name: 'Someone else published first' })
  await expect(conflict.locator('ins')).toHaveText(' and theirs')
  expect(await storage(page, id)).toBe('<p>Old text and theirs</p>')
  await conflict.getByRole('button', { name: 'Publish mine' }).click()
  await expect(page.locator('dialog[open]')).toHaveCount(0)
  await expect(page.locator('main article > div > .page-text')).toHaveText('Old text and mine, too')
  await expect(page.getByText('You have a draft of this page')).toHaveCount(0)

  await edit(page)
  await expect(text).toBeFocused()
  await page.keyboard.type('Never mind ')
  await dialog.getByRole('button', { name: 'Discard draft' }).click()
  await page.getByRole('dialog', { name: 'Discard your draft?' }).getByRole('button', { name: 'Discard draft' }).click()
  await expect(page.locator('dialog[open]')).toHaveCount(0)
  await expect(page.getByText('You have a draft of this page')).toHaveCount(0)
  expect(await storage(page, id)).toBe('<p>Old text and mine, too</p>')
})

// The same made-up pages as the converter's tests. Only the new line may be new.
const samples = '../internal/storageformat/testdata/'
for (const file of readdirSync(samples).filter((name) => name.endsWith('.xml') && name !== 'broken.xml')) {
  test(`editing changes nothing else in ${file}`, async ({ page }) => {
    const id = await create(page, `<p>First</p>${readFileSync(samples + file, 'utf8')}`)
    const before = await storage(page, id)
    await open(page, `/pages/${id}`)
    await edit(page)
    const { dialog, text, publish } = parts(page)
    await expect(text).toBeFocused()
    await text.locator('p').first().click()
    await page.keyboard.press('End')
    await page.keyboard.type(' new')
    await publish.click()
    await expect(dialog).toHaveCount(0)
    expect(await storage(page, id)).toBe(before.replace('<p>First', '<p>First new'))
  })
}

const sample = '<h1>Opening hours</h1><p>Monday, <strong>9 to 18</strong>.</p><ul><li>Pads</li></ul><ol start="3"><li>שלום</li></ol><blockquote><p>Quote</p></blockquote>'
  + '<table><tbody><tr><th>Part</th><td>Pad</td></tr></tbody></table><ac:structured-macro ac:name="note"><ac:rich-text-body><p>Never oil a disc.</p></ac:rich-text-body></ac:structured-macro>'
  + '<ac:task-list><ac:task><ac:task-id>1</ac:task-id><ac:task-status>complete</ac:task-status><ac:task-body>Order pads</ac:task-body></ac:task></ac:task-list><acme:map at="Lisbon"/>'
for (const [locale, theme] of [['en', 'light'], ['de', 'dark'], ['he', 'light']] as const) {
  test(`the editor in ${locale}, ${theme}`, async ({ page }) => {
    const id = await create(page, sample)
    await open(page, `/pages/${id}`, locale, theme)
    await page.locator('main h1 ~ button').first().click()
    const { dialog, text } = parts(page)
    await expect(text).toBeFocused()
    await expect(text.locator('ol')).toHaveCSS('direction', 'rtl')
    await checkPage(page)
    await dialog.locator('[role=toolbar] button').nth(4).click()
    await expect(dialog.locator('[role=combobox]')).toBeFocused()
    await checkPage(page)
  })
}
