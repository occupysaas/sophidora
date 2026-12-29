import { execFileSync } from 'node:child_process'
import { expect, test, type Browser, type Page } from '@playwright/test'
import { checkPage, open } from './helpers'
import { password } from './setup'

const unique = () => Date.now().toString(36) + Math.random().toString(36).slice(2, 6)

/** Adds someone who isn't an administrator, and signs them in. */
async function member(browser: Browser, name: string) {
  const email = `${unique()}@example.com`
  execFileSync('../sophidora', ['add-user', '-email', email, '-name', name], { input: password })
  const context = await browser.newContext({ storageState: { cookies: [], origins: [] } })
  expect((await context.request.post('/api/sophidora/1/session', { data: { email, password } })).ok()).toBe(true)
  return context.newPage()
}
async function add(page: Page, key: string, alone = false) {
  const reply = await page.request.post('/wiki/api/v2/spaces', { data: { key, name: `Space ${key}`, createPrivateSpace: alone } })
  expect(reply.status()).toBe(201)
  return (await reply.json()) as { id: string; homepageId: string }
}

test('a private space opens to one person, who only gets the buttons that work', async ({ page, browser }) => {
  const [key, name] = ['P' + unique(), `Kim ${unique()}`]
  const kim = await member(browser, name)
  await open(page, '/spaces')
  await page.getByRole('button', { name: 'Create space' }).click()
  const dialog = page.locator('dialog[open]').last()
  await dialog.getByLabel('Name').fill('Salaries')
  await dialog.getByLabel('Key').fill(key)
  await dialog.getByLabel('Only I can see it').check()
  await dialog.getByRole('button', { name: 'Create' }).click()
  await expect(page).toHaveURL(new RegExp(`/spaces/${key}$`))
  await open(kim, `/spaces/${key}`)
  await expect(kim.getByText('There is no page at this address.')).toBeVisible()

  await page.getByRole('button', { name: 'Permissions' }).click()
  await expect(dialog.getByText('Only the owner and administrators can see this space')).toBeVisible()
  await dialog.getByRole('button', { name: 'Add permission' }).click()
  await dialog.getByRole('button', { name: 'Save' }).click()
  await expect(dialog.getByText('Choose one from the list.')).toBeVisible()
  await dialog.getByRole('combobox', { name: 'Person' }).fill(name)
  await dialog.getByRole('option', { name }).click()
  await expect(dialog.getByLabel('View')).toBeChecked()
  await dialog.getByLabel('Edit pages').check()
  await dialog.getByRole('button', { name: 'Save' }).click()
  await expect(dialog.getByRole('listitem').filter({ hasText: name })).toContainText('Edit pages')

  await kim.reload()
  await expect(kim.getByRole('heading', { name: 'Salaries' })).toBeVisible()
  await expect(kim.getByRole('button', { name: 'Permissions' })).toHaveCount(0)
  await kim.getByRole('link', { name: 'Open the home page' }).click()
  await expect(kim.getByRole('button', { name: 'Edit', exact: true })).toBeVisible()
  await expect(kim.getByRole('button', { name: 'Create page' })).toHaveCount(0)
  await kim.getByRole('button', { name: 'More actions' }).click()
  await expect(kim.getByText('Rename page')).toBeVisible()
  await expect(kim.getByText('Copy page')).toHaveCount(0)

  await dialog.getByRole('button', { name: `Edit permission: ${name}` }).click()
  await dialog.getByRole('button', { name: 'Remove' }).click()
  await expect(dialog.getByText('Only the owner and administrators can see this space')).toBeVisible()
  await kim.reload()
  await expect(kim.getByText('There is no page at this address.')).toBeVisible()
})

test('choosing someone who is listed keeps what they have', async ({ page }) => {
  const key = 'L' + unique()
  await add(page, key)
  await open(page, `/spaces/${key}`)
  await page.getByRole('button', { name: 'Permissions' }).click()
  const dialog = page.locator('dialog[open]').last()
  await dialog.getByRole('button', { name: 'Add permission' }).click()
  await expect(dialog.getByLabel('Comment')).not.toBeChecked()
  await dialog.getByLabel('For', { exact: true }).selectOption('everyone')
  await expect(dialog.getByLabel('Comment')).toBeChecked()
  await dialog.getByLabel('Administer the space').check()
  await expect(dialog.getByLabel('Comment')).toBeDisabled()
  await dialog.getByLabel('Administer the space').uncheck()
  await expect(dialog.getByLabel('Comment')).toBeEnabled()
})

test('an administrator makes a group, fills it and gives it a permission', async ({ page, browser }) => {
  const [key, name, group] = ['G' + unique(), `Noor ${unique()}`, `Mechanics ${unique()}`]
  const noor = await member(browser, name)
  const { id } = await add(page, key, true)
  await open(page, '/groups')
  await page.getByRole('button', { name: 'Create group' }).click()
  const dialog = page.locator('dialog[open]').last()
  await dialog.getByLabel('Name').fill(group)
  await dialog.getByRole('button', { name: 'Create' }).click()
  await expect(dialog.getByText('Nobody is in this group yet')).toBeVisible()
  await dialog.getByRole('combobox', { name: 'Add someone' }).fill(name)
  await dialog.getByRole('option', { name }).click()
  await expect(dialog.getByRole('listitem').filter({ hasText: name })).toBeVisible()

  await page.goto(`/spaces/${key}`)
  await page.getByRole('button', { name: 'Permissions' }).click()
  await dialog.getByRole('button', { name: 'Add permission' }).click()
  await dialog.getByLabel('For', { exact: true }).selectOption('group')
  await dialog.getByRole('combobox', { name: 'Group' }).fill(group)
  await dialog.getByRole('option', { name: group }).click()
  await dialog.getByRole('button', { name: 'Save' }).click()
  await expect(dialog.getByRole('listitem').filter({ hasText: group }).first()).toBeVisible()
  expect((await noor.request.get(`/wiki/api/v2/spaces/${id}`)).status()).toBe(200)

  await page.goto('/groups')
  await page.getByRole('button', { name: group }).click()
  await dialog.getByRole('button', { name: `Remove ${name}` }).click()
  await expect(dialog.getByText('Nobody is in this group yet')).toBeVisible()
  expect((await noor.request.get(`/wiki/api/v2/spaces/${id}`)).status()).toBe(404)
  await dialog.getByRole('button', { name: 'Rename group' }).click()
  await dialog.getByLabel('Name').fill(`${group} 2`)
  await dialog.getByRole('button', { name: 'Save' }).click()
  await expect(dialog.getByRole('heading', { name: `${group} 2` })).toBeVisible()
  await dialog.getByRole('button', { name: 'Delete group' }).click()
  await dialog.getByRole('button', { name: 'Delete group' }).click()
  await expect(page.locator('dialog[open]')).toHaveCount(0)
  await expect(page.getByRole('button', { name: group })).toHaveCount(0)

  await open(noor, '/groups')
  await expect(noor.getByText('Only administrators can manage groups')).toBeVisible()
  await expect(noor.getByRole('link', { name: 'Groups' })).toHaveCount(0)
})

for (const [locale, theme] of [['en', 'light'], ['de', 'dark'], ['he', 'light']] as const) {
  test(`permissions and groups in ${locale}, ${theme}`, async ({ page }) => {
    const key = 'V' + unique()
    const { id } = await add(page, key)
    const made = await page.request.post('/api/sophidora/1/groups', { data: { name: `Donaudampfschifffahrtsgesellschaft ${key}` } })
    const group = (await made.json()) as { id: string; name: string }
    await page.request.put(`/api/sophidora/1/spaces/${id}/permissions`, { data: { kind: 'group', id: group.id, allows: ['administer'] } })
    const dialog = page.locator('dialog[open]').last()
    await open(page, `/spaces/${key}`, locale, theme)
    await page.locator('main button:visible').nth(1).click()
    await expect(dialog.locator('li button')).toHaveCount(2)
    await page.screenshot({ path: `test-results/permissions-${locale}-${test.info().project.name}.png` })
    await checkPage(page)
    await dialog.locator('li button').nth(1).click()
    await expect(dialog.locator('input[type=checkbox]')).toHaveCount(6)
    await page.screenshot({ path: `test-results/permission-${locale}-${test.info().project.name}.png` })
    await checkPage(page)
    await page.goto('/groups')
    await page.getByRole('button', { name: group.name }).click()
    await expect(dialog.locator('input:visible')).toHaveCount(1)
    await page.screenshot({ path: `test-results/group-${locale}-${test.info().project.name}.png` })
    await checkPage(page)
    await page.request.delete(`/api/sophidora/1/groups/${group.id}`)
  })
}
