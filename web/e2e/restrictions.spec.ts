import { expect, test, type Page } from '@playwright/test'
import { checkPage, member, open, unique } from './helpers'

async function add(page: Page, name: string) {
  const space = (await (await page.request.post('/wiki/api/v2/spaces', { data: { key: 'R' + unique(), name } })).json()) as { id: string }
  const make = async (title: string, parentId?: string) => ((await (await page.request.post('/wiki/api/v2/pages', { data: { spaceId: space.id, title, parentId } })).json()) as { id: string }).id
  const above = await make('Salaries')
  return { above, below: await make('Bonus', above) }
}

test('a page and what is below it are only for those in the list', async ({ page, browser }) => {
  const name = `Kim ${unique()}`
  const kim = await member(browser, name)
  const { above, below } = await add(page, 'People')
  const dialog = page.locator('dialog[open]').last()
  const restrict = async () => {
    await page.getByRole('button', { name: 'More actions' }).click()
    await page.getByRole('menuitem', { name: 'Restrictions' }).click()
  }
  await open(page, `/pages/${above}`)
  await restrict()
  await dialog.getByLabel('Who can use this page').selectOption('view')
  await expect(dialog.getByRole('listitem').filter({ hasText: 'Ada Bello' })).toBeVisible()
  await dialog.getByRole('button', { name: 'Save' }).click()
  await expect(page.getByText('Only some people can see this page')).toBeVisible()
  for (const id of [above, below]) {
    await open(kim, `/pages/${id}`)
    await expect(kim.getByText('There is no page at this address.')).toBeVisible()
  }

  await restrict()
  await dialog.getByRole('combobox', { name: 'Add a person' }).fill(name)
  await dialog.getByRole('option', { name }).click()
  await expect(dialog.getByLabel(`Access for ${name}`)).toHaveValue('view')
  await dialog.getByRole('button', { name: 'Save' }).click()
  await expect(page.locator('dialog[open]')).toHaveCount(0)
  await open(kim, `/pages/${above}`)
  await expect(kim.getByText('Only some people can see this page')).toBeVisible()
  await expect(kim.getByRole('button', { name: 'Edit', exact: true })).toHaveCount(0)

  // The page below says why it is limited, and deleting the upper one is refused.
  await open(page, `/pages/${below}`)
  await restrict()
  await expect(dialog.getByText('Whoever may see this page must also be allowed to see:')).toBeVisible()
  await open(page, `/pages/${above}`)
  await page.getByRole('button', { name: 'More actions' }).click()
  await page.getByRole('menuitem', { name: 'Delete page' }).click()
  await dialog.getByRole('button', { name: 'Delete page' }).click()
  await expect(dialog.getByText('Move those first, or remove the restriction.')).toBeVisible()
})

test('someone who can edit a page can not shut themselves out', async ({ page, browser }) => {
  const kim = await member(browser, `Kim ${unique()}`)
  const { above } = await add(page, 'Plans')
  const dialog = kim.locator('dialog[open]').last()
  await open(kim, `/pages/${above}`)
  await kim.getByRole('button', { name: 'More actions' }).click()
  await kim.getByRole('menuitem', { name: 'Restrictions' }).click()
  await dialog.getByLabel('Who can use this page').selectOption('edit')
  await dialog.getByRole('button', { name: /^Remove Kim/ }).click()
  await dialog.getByRole('button', { name: 'Save' }).click()
  await expect(dialog.getByText('You couldn’t change this page any more.')).toBeVisible()
})

for (const [locale, theme] of [['en', 'dark'], ['de', 'light'], ['he', 'light']] as const) {
  test(`restrictions in ${locale}, ${theme}`, async ({ page }) => {
    const { above, below } = await add(page, 'Donaudampfschifffahrtsgesellschaft')
    const me = ((await (await page.request.get('/api/sophidora/1/session')).json()) as { user: { id: string } }).user.id
    for (const id of [above, below]) {
      const reply = await page.request.put(`/api/sophidora/1/pages/${id}/restrictions`, { data: { restriction: 'view', entries: [{ kind: 'person', id: me, canEdit: true }] } })
      expect(reply.ok()).toBe(true)
    }
    await open(page, `/pages/${below}`, locale, theme)
    await checkPage(page)
    await page.locator('main [aria-haspopup=menu]').first().click()
    await page.getByRole('menuitem', { name: { en: 'Restrictions', de: 'Einschränkungen', he: 'הגבלות' }[locale] }).click()
    await expect(page.locator('dialog[open] li select')).toHaveCount(1)
    await page.screenshot({ path: `test-results/restrictions-${locale}-${test.info().project.name}.png` })
    await checkPage(page)
  })
}
