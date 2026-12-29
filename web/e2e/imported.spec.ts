import { execFileSync } from 'node:child_process'
import { writeFileSync } from 'node:fs'
import { expect, test, type Page } from '@playwright/test'
import { checkPage, member, open, unique } from './helpers'
import { storedZip } from './zip'

/** Imports a space with one page, by a person with this name and address. Without one it is that of the page's person. */
async function imported(page: Page, file: string, name: string, address?: string) {
  const { user } = (await (await page.request.get('/api/sophidora/1/session')).json()) as { user: { email: string } }
  const email = address ?? user.email
  const key = 'I' + unique().toUpperCase()
  const object = (kind: string, id: string, inside: string) => `<object class="${kind}" package="x"><id name="id">${id}</id>${inside}</object>`
  const text = (property: string, value: string) => `<property name="${property}"><![CDATA[${value}]]></property>`
  const ref = (property: string, id: string) => `<property name="${property}" class="X" package="x"><id name="id">${id}</id></property>`
  writeFileSync(file, storedZip('entities.xml', `<hibernate-generic>${object('Space', key, text('key', key) + text('name', name) + ref('homePage', '1'))
    + object('ConfluenceUserImpl', key + 'u', text('name', name) + text('email', email))
    + object('SpacePermission', '2', ref('space', key) + text('type', 'VIEWSPACE') + ref('userSubject', key + 'u'))
    + object('Page', '1', ref('space', key) + text('title', 'Handover') + ref('lastModifier', key + 'u'))}</hibernate-generic>`))
  execFileSync('../sophidora', ['import', '-file', file, '-owner', user.email])
  return key
}

test('someone from an import gets an account, and with it the pages', async ({ page, browser }, info) => {
  const [account, name] = [`Kim ${unique()}`, `Aa Kim ${unique()}`]
  const kim = await member(browser, account)
  const key = await imported(page, info.outputPath('export.zip'), name, '')
  await open(kim, `/spaces/${key}`)
  await expect(kim.getByRole('heading', { name })).toHaveCount(0)
  await open(kim, '/imported-people')
  await expect(kim.getByText('Only administrators can match people.')).toBeVisible()

  await open(page, '/imported-people')
  await page.getByRole('button', { name }).click()
  const dialog = page.locator('dialog[open]')
  await dialog.getByRole('button', { name: 'Match' }).click()
  await expect(dialog.getByText('Choose an account.')).toBeVisible()
  await dialog.getByRole('combobox', { name: 'Account' }).fill(account)
  await dialog.getByRole('option', { name: account }).click()
  await dialog.getByRole('button', { name: 'Match' }).click()
  await expect(dialog).toHaveCount(0)
  await expect(page.getByRole('button', { name })).toHaveCount(0)
  await open(kim, `/spaces/${key}`)
  await expect(kim.getByRole('heading', { name }).first()).toBeVisible()
})

for (const [locale, theme] of [['en', 'dark'], ['de', 'light'], ['he', 'light']] as const) {
  test(`imported people in ${locale}, ${theme}`, async ({ page }, info) => {
    const name = `Aa Donaudampfschifffahrt ${unique()}`
    await imported(page, info.outputPath('export.zip'), name)
    await open(page, '/imported-people', locale, theme)
    await expect(page.getByText(name, { exact: true })).toBeVisible()
    await page.screenshot({ path: `test-results/imported-${locale}-${info.project.name}.png` })
    await checkPage(page)
    await page.getByRole('button', { name }).click()
    await expect(page.locator('dialog[open]').getByRole('combobox')).toHaveValue('Ada Bello')
    await page.screenshot({ path: `test-results/imported-dialog-${locale}-${info.project.name}.png` })
    await checkPage(page)
  })
}
