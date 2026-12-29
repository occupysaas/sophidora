import { expect, test, type Page } from '@playwright/test'
import { checkPage, member, open, unique } from './helpers'

const v2 = '/wiki/api/v2'
async function create(page: Page, value: string) {
  const space = await (await page.request.post(`${v2}/spaces`, { data: { key: 'K' + unique(), name: 'Home' } })).json()
  const reply = await page.request.post(`${v2}/pages`, { data: { spaceId: space.id, title: 'Brakes', body: { representation: 'storage', value } } })
  expect(reply.status()).toBe(200)
  return (await reply.json()).id as string
}
/** Selects the first `text` in one of the elements on the page. */
async function select(page: Page, selector: string, text: string) {
  await page.locator(selector).evaluate((element, text) => {
    const walker = document.createTreeWalker(element, NodeFilter.SHOW_TEXT)
    while (walker.nextNode()) {
      const at = walker.currentNode.nodeValue!.indexOf(text)
      if (at < 0) continue
      const range = document.createRange()
      range.setStart(walker.currentNode, at)
      range.setEnd(walker.currentNode, at + text.length)
      getSelection()!.removeAllRanges()
      getSelection()!.addRange(range)
      return
    }
    throw new Error('not there')
  }, text)
}
const dialog = (page: Page, name: string) => page.getByRole('dialog', { name, exact: true })
async function write(page: Page, name: string, text: string) {
  const box = dialog(page, name)
  await expect(box.getByRole('textbox', { name: 'Comment' })).toBeFocused()
  await page.keyboard.type(text)
  return box
}
const save = async (page: Page, name: string) => {
  await dialog(page, name).getByRole('button', { name: 'Save' }).click()
  await expect(dialog(page, name)).toBeHidden()
}

test('people comment on a page, reply, change and delete', async ({ page, browser }) => {
  const id = await create(page, '<p>Check the pads.</p>')
  await open(page, `/pages/${id}`)
  const section = page.getByRole('region', { name: 'Comments' })
  await expect(section).toContainText('No comments yet')
  await section.getByRole('button', { name: 'Write a comment' }).click()
  await expect(dialog(page, 'Write a comment').getByRole('textbox', { name: 'Comment' })).toBeFocused()
  await dialog(page, 'Write a comment').getByRole('button', { name: 'Save' }).click()
  await expect(dialog(page, 'Write a comment')).toContainText('Write something.')
  await write(page, 'Write a comment', 'Which pads?')
  await checkPage(page)
  await save(page, 'Write a comment')
  await expect(section.getByRole('listitem')).toHaveCount(1)
  await checkPage(page)

  const other = await member(browser, 'Kim Lind')
  await open(other, `/pages/${id}`)
  const theirs = other.getByRole('region', { name: 'Comments' })
  await expect(theirs).toContainText('Which pads?')
  await expect(theirs.getByRole('button', { name: /^Actions/ })).toHaveCount(0)
  await theirs.getByRole('button', { name: 'Reply' }).click()
  await write(other, 'Reply', 'The red ones.')
  await save(other, 'Reply')
  await expect(theirs.getByRole('list', { name: 'Replies' })).toContainText('Kim Lind')
  await theirs.getByRole('button', { name: 'Actions for the comment by Kim Lind' }).click()
  await other.getByRole('menuitem', { name: 'Edit' }).click()
  await write(other, 'Edit comment', 'Not blue. ')
  await save(other, 'Edit comment')
  await expect(theirs).toContainText('Not blue. The red ones.')
  await expect(theirs).toContainText('edited')
  await other.context().close()

  await page.reload()
  await section.getByRole('button', { name: /^Actions/ }).first().click()
  await page.getByRole('menuitem', { name: 'Delete' }).click()
  await expect(dialog(page, 'Delete this comment?')).toContainText('The replies to it are deleted too')
  await dialog(page, 'Delete this comment?').getByRole('button', { name: 'Delete' }).click()
  await expect(section).toContainText('No comments yet')
})

test('a comment on a text stays with it while the page changes', async ({ page }) => {
  const id = await create(page, '<p>The pads.</p><p>Check <strong>all</strong> the pads<br />each month.</p>')
  await open(page, `/pages/${id}`)
  // Three clicks take a whole line, and end after it.
  await page.locator('.page-text p').nth(1).click({ clickCount: 3 })
  const button = page.getByRole('button', { name: 'Comment', exact: true })
  await expect(button).toBeVisible()
  await page.waitForTimeout(500)
  await expect(button).toBeVisible()
  await select(page, '.page-text p >> nth=1', 'the pads')
  await page.getByRole('button', { name: 'Comment', exact: true }).click()
  await expect(dialog(page, 'Write a comment').locator('blockquote')).toHaveText('the pads')
  await write(page, 'Write a comment', 'Which?')
  await save(page, 'Write a comment')
  const mark = page.locator('article mark[data-comment]')
  await expect(mark).toHaveText('the pads')
  const section = page.getByRole('region', { name: 'Comments' })
  await expect(section.getByRole('tabpanel', { name: 'On the text' })).toContainText('Which?')
  await checkPage(page)

  await page.getByRole('button', { name: 'Edit', exact: true }).click()
  const text = page.getByRole('textbox', { name: 'Text' })
  await expect(text.locator('mark')).toHaveText('the pads')
  await text.press('Control+Home')
  await page.keyboard.type('New first line. ')
  await page.getByRole('button', { name: 'Publish' }).click()
  await expect(page.locator('main article > div > .page-text')).toContainText('New first line.')
  await expect(mark).toHaveText('the pads')

  await mark.click()
  await expect(page).toHaveURL(/\?comment=\d+$/)
  const thread = dialog(page, 'Comment')
  await expect(thread).toContainText('Which?')
  await checkPage(page)
  await page.reload()
  await thread.getByRole('button', { name: 'Reply' }).click()
  await write(page, 'Reply', 'These.')
  await save(page, 'Reply')
  await expect(thread).toContainText('These.')
  await thread.getByRole('button', { name: 'Resolve' }).click()
  await expect(thread).toContainText('Resolved')
  await expect(mark).toHaveCount(0)
  await thread.getByRole('button', { name: 'Close' }).click()
  await expect(page).toHaveURL(/\/pages\/\d+$/)
})

test('a comment stays when its text is gone', async ({ page }) => {
  const id = await create(page, '<p>Check the pads.</p>')
  const own = `/api/sophidora/1/pages/${id}`
  const document = { type: 'doc', content: [{ type: 'paragraph', content: [{ type: 'text', text: 'Why?' }] }] }
  const made = await page.request.post(`${own}/comments`, { data: { kind: 'inline', document, selection: { text: 'pads', index: 0, count: 1 } } })
  expect(made.status()).toBe(201)
  expect((await page.request.put(`${own}/document`, { data: { basedOn: 1, title: 'Brakes', document: { type: 'doc', content: [{ type: 'paragraph', content: [{ type: 'text', text: 'Nothing.' }] }] } } })).ok()).toBe(true)
  await open(page, `/pages/${id}?comment=${(await made.json()).id}`)
  await expect(dialog(page, 'Comment')).toContainText('This text is no longer on the page.')
  await expect(dialog(page, 'Comment').locator('blockquote')).toHaveText('pads')
  await expect(page.locator('article mark')).toHaveCount(0)
})
