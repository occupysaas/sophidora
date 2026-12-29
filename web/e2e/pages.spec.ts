import { expect, test, type Page } from '@playwright/test'
import { checkPage, open } from './helpers'

const v2 = '/wiki/api/v2'
/** Creates a space with these pages. Each is [title, title of its parent, storage format]. */
async function wiki(page: Page, pages: [string, string, string?][]) {
  const key = 'P' + Date.now().toString(36) + Math.random().toString(36).slice(2, 6)
  const space = await (await page.request.post(`${v2}/spaces`, { data: { key, name: 'Home' } })).json()
  const ids: Record<string, string> = { Home: space.homepageId }
  for (const [title, parent, value = ''] of pages) {
    const reply = await page.request.post(`${v2}/pages`, { data: { spaceId: space.id, parentId: ids[parent], title, body: { representation: 'storage', value } } })
    expect(reply.status()).toBe(200)
    ids[title] = (await reply.json()).id
  }
  return { key, ids }
}
/** The titles in the sidebar's tree, which a phone has in a dialog. */
async function tree(page: Page, isMobile: boolean) {
  if (isMobile) await page.getByRole('button', { name: 'Open the main menu' }).click()
  return page.getByRole('group', { name: 'Pages' }).locator('visible=true')
}

test('someone creates, renames, moves, copies and deletes pages', async ({ page, isMobile }) => {
  const { key, ids } = await wiki(page, [['Repairs', 'Home'], ['Brakes', 'Repairs'], ['Suppliers', 'Home']])
  const dialog = page.locator('dialog[open]')
  const heading = (name: string) => expect(page.locator('main h1')).toHaveText(name)
  const more = async (name: string) => {
    await page.getByRole('button', { name: 'More actions' }).click()
    await page.getByRole('menuitem', { name }).click()
  }
  await open(page, `/spaces/${key}`)
  await page.getByRole('link', { name: 'Open the home page' }).click()
  await page.getByRole('button', { name: 'Create page' }).click()
  await dialog.getByRole('button', { name: 'Create' }).click()
  await expect(dialog.getByText('Enter a title.')).toBeVisible()
  await dialog.getByLabel('Title').fill('Brakes')
  await dialog.getByRole('button', { name: 'Create' }).click()
  await expect(dialog.getByText('Another page in this space has this title.')).toBeVisible()
  await dialog.getByLabel('Title').fill('Wheels')
  await dialog.getByRole('button', { name: 'Create' }).click()
  await heading('Wheels')
  await expect(dialog.getByRole('textbox', { name: 'Text', exact: true })).toBeFocused()
  await dialog.getByRole('button', { name: 'Close' }).last().click()

  await more('Rename')
  await dialog.getByLabel('Title').fill('Rims')
  await dialog.getByRole('button', { name: 'Save' }).click()
  await heading('Rims')

  await more('Move')
  await dialog.getByRole('button', { name: 'Pages below Home' }).click()
  await dialog.getByRole('button', { name: 'Repairs', exact: true }).click()
  await dialog.getByLabel('Place').click()
  await dialog.getByRole('option', { name: 'First' }).click()
  await dialog.getByRole('button', { name: 'Move' }).click()
  await expect(dialog).toHaveCount(0)
  await expect(page.getByRole('navigation', { name: 'Where this page is' })).toContainText('Repairs')
  const sidebar = await tree(page, isMobile)
  await expect(sidebar.getByRole('link')).toHaveText(['Home', 'Repairs', 'Rims', 'Brakes', 'Suppliers'])
  await expect(sidebar.locator('[aria-current=page]')).toHaveText('Rims')
  await sidebar.getByRole('button', { name: 'Pages below Repairs' }).click()
  await expect(sidebar.getByRole('link')).toHaveText(['Home', 'Repairs', 'Suppliers'])
  await sidebar.getByRole('link', { name: 'Repairs' }).click()
  await heading('Repairs')

  await more('Copy')
  await dialog.getByLabel('Title').fill('Repairs 2')
  await dialog.getByLabel('Copy the pages below it too').check()
  await dialog.getByRole('button', { name: 'Copy' }).click()
  await heading('Repairs 2')

  await page.goto(`/pages/${ids.Repairs}`)
  await more('Delete')
  await dialog.getByRole('button', { name: 'Delete' }).click()
  await heading('Home')
  const after = await tree(page, isMobile)
  await expect(after.getByRole('link')).toHaveText(['Home', 'Rims', 'Brakes', 'Suppliers', 'Repairs 2'])
})

test('the addresses that programs for Confluence write lead to the page', async ({ page }) => {
  const { key, ids } = await wiki(page, [['Brakes', 'Home']])
  for (const start of ['/wiki', '']) {
    await page.goto(`${start}/spaces/${key}/pages/${ids.Brakes}/Brakes#top`)
    await expect(page.getByRole('heading', { name: 'Brakes', level: 1 })).toBeVisible()
    await expect(page).toHaveURL(`/pages/${ids.Brakes}#top`)
  }
})

const text = `<h1>Opening hours</h1><p>Monday, <strong>9 to 18</strong>. See <a href="https://example.com/">our site</a>.</p><ul><li>Pads</li><li><p>Discs</p></li></ul>
<table><tbody><tr><th>Part</th><th>Price</th></tr><tr><td>Pad</td><td>${'12 '.repeat(80)}</td></tr></tbody></table>
<ac:structured-macro ac:name="code"><ac:plain-text-body><![CDATA[${'x'.repeat(300)}]]></ac:plain-text-body></ac:structured-macro>
<ac:structured-macro ac:name="note"><ac:rich-text-body><p>Never oil a disc.</p></ac:rich-text-body></ac:structured-macro>
<ac:task-list><ac:task><ac:task-id>1</ac:task-id><ac:task-status>complete</ac:task-status><ac:task-body>Order pads</ac:task-body></ac:task></ac:task-list>
<acme:map at="Lisbon"/><p>דף בעברית</p>`

for (const [locale, theme] of [['en', 'light'], ['de', 'dark'], ['he', 'dark']] as const) {
  test(`pages in ${locale}, ${theme}`, async ({ page }) => {
    const { key, ids } = await wiki(page, [['A', 'Home', text], ['Donaudampfschifffahrtsgesellschaftskapitänswitwenverein', 'A']])
    await open(page, `/pages/${ids.A}`, locale, theme)
    await expect(page.locator('.page-text table')).toBeVisible()
    await checkPage(page)
    await page.locator('main [aria-haspopup=menu]').click()
    await page.getByRole('menuitem').nth(5).click()
    await page.locator('dialog[open] [aria-expanded]').first().click()
    await page.locator('dialog[open] [data-page]').first().click()
    await expect(page.locator('dialog[open] [role=combobox]')).toBeVisible()
    await checkPage(page)
    await page.goto(`/spaces/${key}`)
    await expect(page.locator('main dl')).toBeVisible()
    await checkPage(page)
    await page.goto('/pages/999999999')
    await expect(page.locator('main a[data-button]')).toBeVisible()
    await checkPage(page)
  })
}
