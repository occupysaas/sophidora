import { crc32, deflateSync } from 'node:zlib'
import { expect, test, type Page } from '@playwright/test'
import { checkPage, member, open, unique } from './helpers'

const v2 = '/wiki/api/v2'
async function create(page: Page, value = '') {
  const space = await (await page.request.post(`${v2}/spaces`, { data: { key: 'F' + unique(), name: 'Home' } })).json()
  const reply = await page.request.post(`${v2}/pages`, { data: { spaceId: space.id, title: 'Brakes', body: { representation: 'storage', value } } })
  expect(reply.status()).toBe(200)
  return (await reply.json()).id as string
}
/** A grey PNG of this size. */
function picture(width: number, height: number) {
  const chunk = (type: string, data: Buffer) => {
    const body = Buffer.concat([Buffer.from(type), data])
    const [size, sum] = [Buffer.alloc(4), Buffer.alloc(4)]
    size.writeUInt32BE(data.length)
    sum.writeUInt32BE(crc32(body))
    return Buffer.concat([size, body, sum])
  }
  const head = Buffer.alloc(13)
  head.writeUInt32BE(width, 0)
  head.writeUInt32BE(height, 4)
  head[8] = 8
  return Buffer.concat([Buffer.from('\x89PNG\r\n\x1a\n', 'latin1'), chunk('IHDR', head), chunk('IDAT', deflateSync(Buffer.alloc((width + 1) * height, 120))), chunk('IEND', Buffer.alloc(0))])
}
const png = (name: string, width: number, height: number) => ({ name, mimeType: 'image/png', buffer: picture(width, height) })
const add = (page: Page, id: string, file: { name: string; mimeType: string; buffer: Buffer }) => page.request.post(`/api/sophidora/1/pages/${id}/attachments`, { multipart: { file } })
const widthOf = (page: Page, selector: string) => page.locator(selector).evaluate((img: HTMLImageElement) => img.complete && img.naturalWidth)
async function openFiles(page: Page) {
  await page.getByRole('button', { name: 'More actions' }).click()
  await page.getByRole('menuitem', { name: 'Files' }).click()
  return page.locator('dialog[open]').first()
}

test('someone adds, replaces and deletes files', async ({ page }) => {
  const id = await create(page, '<p>Look: <ac:image ac:alt="A pad"><ri:attachment ri:filename="pad.png" /></ac:image></p>')
  await open(page, `/pages/${id}`)
  await expect(page.locator('.page-text')).toContainText('Picture: A pad')
  let dialog = await openFiles(page)
  await expect(dialog).toContainText('No files yet')
  const choosing = page.waitForEvent('filechooser')
  await dialog.getByRole('button', { name: 'Add files' }).click()
  await (await choosing).setFiles([png('pad.png', 40, 20), { name: 'plan.txt', mimeType: 'text/plain', buffer: Buffer.from('Plan') }])
  await expect(dialog.getByRole('listitem')).toHaveCount(2)
  await expect(dialog.getByRole('listitem').filter({ hasText: 'plan.txt' })).toContainText('4 bytes')
  await expect.poll(() => widthOf(page, 'dialog[open] li img')).toBe(40)
  await checkPage(page)
  await dialog.getByRole('button', { name: 'Close' }).click()
  await expect.poll(() => widthOf(page, '.page-text img')).toBe(40)
  await expect(page.getByRole('img', { name: 'A pad' })).toBeVisible()
  await checkPage(page)

  dialog = await openFiles(page)
  await dialog.getByRole('button', { name: 'Actions for pad.png' }).click()
  const replacing = page.waitForEvent('filechooser')
  await page.getByRole('menuitem', { name: 'Add a new version' }).click()
  await (await replacing).setFiles(png('other name.png', 60, 20))
  await expect(dialog.getByRole('listitem').filter({ hasText: 'pad.png' })).toContainText('Version 2')
  await dialog.getByRole('button', { name: 'Actions for pad.png' }).click()
  await page.getByRole('menuitem', { name: 'Versions' }).click()
  const versions = page.getByRole('dialog', { name: 'Versions' })
  await expect(versions.getByRole('link')).toHaveText(['Version 2', 'Version 1'])
  await checkPage(page)
  await versions.getByRole('button', { name: 'Close' }).click()
  await dialog.getByRole('button', { name: 'Close' }).first().click()
  // The page shows the new picture, not the one that it has loaded already.
  await expect.poll(() => widthOf(page, '.page-text img')).toBe(60)

  dialog = await openFiles(page)
  await dialog.getByRole('button', { name: 'Actions for pad.png' }).click()
  await page.getByRole('menuitem', { name: 'Delete' }).click()
  const question = page.getByRole('dialog', { name: 'Delete this file?' })
  await checkPage(page)
  await question.getByRole('button', { name: 'Delete', exact: true }).click()
  await expect(dialog.getByRole('listitem')).toHaveCount(1)
  await dialog.getByRole('button', { name: 'Close' }).first().click()
  await expect(page.locator('.page-text')).toContainText('Picture: A pad')
})

test('pictures and files go into the text', async ({ page }) => {
  const id = await create(page)
  await add(page, id, png('pad.png', 10, 10))
  await open(page, `/pages/${id}`)
  await page.getByRole('button', { name: 'Edit', exact: true }).click()
  const dialog = page.locator('dialog[open]').first()
  const text = dialog.locator('.ProseMirror')
  await expect(text).toBeFocused()
  await page.keyboard.type('See ')
  const choosing = page.waitForEvent('filechooser')
  await dialog.getByRole('toolbar').getByRole('button', { name: 'Add picture or file' }).click()
  await (await choosing).setFiles([png('pad.png', 50, 30), { name: 'plan.txt', mimeType: 'text/plain', buffer: Buffer.from('Plan') }])
  await expect(text.locator('.page-link')).toHaveText('plan.txt')
  await expect.poll(() => widthOf(page, 'dialog[open] .ProseMirror img.page-picture')).toBe(50)
  // A picture gets a description once it is selected.
  await text.locator('img.page-picture').click()
  await dialog.getByLabel('Description of the picture').fill('A worn pad')
  await checkPage(page)
  await page.keyboard.press('Enter')
  await expect(text.getByRole('img', { name: 'A worn pad' })).toBeVisible()
  // One that is pasted gets a name of its own.
  await text.evaluate((element, data) => {
    const clipboardData = new DataTransfer()
    clipboardData.items.add(new File([new Uint8Array(data)], 'image.png', { type: 'image/png' }))
    element.dispatchEvent(new ClipboardEvent('paste', { clipboardData, bubbles: true, cancelable: true }))
  }, [...picture(70, 30)])
  await expect(text.locator('img.page-picture')).toHaveCount(2)
  await dialog.getByRole('button', { name: 'Publish', exact: true }).click()
  await expect(dialog).toHaveCount(0)
  const storage = (await (await page.request.get(`${v2}/pages/${id}?body-format=storage`)).json()).body.storage.value as string
  expect(storage).toContain('<ac:image ac:alt="A worn pad"><ri:attachment ri:filename="pad (2).png"')
  expect(storage).toMatch(/<ri:attachment ri:filename="\d{4}-\d\d-\d\d \d\d\.\d\d\.\d\d\.png"/)
  expect(storage).toMatch(/<ac:link><ri:attachment ri:filename="plan\.txt" ?\/>(<\/ri:attachment>)?<ac:plain-text-link-body><!\[CDATA\[plan\.txt\]\]>/)
  await expect(page.locator('main .page-text img')).toHaveCount(2)
  const file = await page.request.get((await page.getByRole('link', { name: 'plan.txt' }).getAttribute('href'))!)
  expect(await file.text()).toBe('Plan')
  await checkPage(page)
})

test('a page has more files than fit, for someone who only reads', async ({ page, browser }) => {
  const id = await create(page)
  for (let n = 0; n < 51; n++) expect((await add(page, id, { name: `${n}.txt`, mimeType: 'text/plain', buffer: Buffer.from('x') })).status()).toBe(201)
  expect((await page.request.put(`/api/sophidora/1/pages/${id}/restrictions`, { data: { restriction: 'edit', entries: [] } })).ok()).toBe(true)
  const reader = await member(browser, 'Kim Lind')
  await open(reader, `/pages/${id}`)
  const dialog = await openFiles(reader)
  await expect(dialog.getByRole('listitem')).toHaveCount(50)
  await expect(dialog.getByRole('button', { name: 'Add files' })).toHaveCount(0)
  await dialog.getByRole('button', { name: 'Next' }).click()
  await expect(dialog.getByRole('listitem')).toHaveCount(1)
  await dialog.getByRole('button', { name: 'Actions for 0.txt' }).click()
  await expect(reader.getByRole('menuitem')).toHaveText(['Versions'])
  await reader.context().close()
})
