import { expect, test } from '@playwright/test'
import { checkPage, member, open, unique } from './helpers'
import { storedZip } from './zip'

const object = (kind: string, id: string, inside: string) => `<object class="${kind}" package="x"><id name="id">${id}</id>${inside}</object>`
const text = (property: string, value: string) => `<property name="${property}"><![CDATA[${value}]]></property>`
function zip(key: string, name: string) {
  return storedZip('entities.xml', `<hibernate-generic>${object('Space', '1' + key, text('key', key) + text('name', name))}${object('Page', '10', text('title', 'Brakes') + `<property name="space" class="Space" package="x"><id name="id">1${key}</id></property>`)}</hibernate-generic>`)
}

for (const [locale, theme] of [['en', 'light'], ['de', 'dark'], ['he', 'light']] as const) {
  test(`the page for imports in ${locale}, ${theme}`, async ({ page }) => {
    await open(page, '/imports', locale, theme)
    await expect(page.locator('main h2').first()).toBeVisible()
    const name = `${unique()}.zip`
    await page.locator('main input[type=file]').setInputFiles({ name, mimeType: 'application/zip', buffer: zip('NEVER', 'Never') })
    const row = page.locator('main li', { hasText: name })
    await expect(row).toBeVisible()
    await checkPage(page)
    await page.screenshot({ path: `test-results/imports-${locale}-${test.info().project.name}.png` })
    await page.locator('main input[type=file]').setInputFiles({ name: 'notes.txt', mimeType: 'text/plain', buffer: Buffer.from('x') })
    await expect(page.locator('main [role=alert] p')).toBeVisible()
    await row.getByRole('button').last().click()
    await checkPage(page)
    await page.locator('dialog[open] button').last().click()
    await expect(row).toHaveCount(0)
  })
}

// One at a time can run, so these are one test on one kind of device.
test('someone checks and imports an export', async ({ page, browser }) => {
  test.skip(test.info().project.name === 'phone')
  const [key, name] = ['U' + unique().toUpperCase(), `Bicycles ${unique()}`]
  const file = `${key}.zip`
  await open(page, '/imports')
  await page.locator('main input[type=file]').setInputFiles({ name: file, mimeType: 'application/zip', buffer: zip(key, name) })
  const report = page.getByRole('region', { name: 'Report' })
  const row = page.locator('main li', { hasText: file })
  await row.getByRole('button', { name: 'Check' }).click()
  await expect(page.getByRole('heading', { name: 'Last check' })).toBeVisible()
  await expect(report).toContainText(`1  pages in "${name}"`, { timeout: 20_000 })
  await expect(page.locator('main [role=status]')).toHaveText('Finished', { timeout: 20_000 })
  await row.getByRole('button', { name: 'Import' }).click()
  const dialog = page.locator('dialog[open]')
  await expect(dialog.getByRole('combobox', { name: 'Who gets the spaces' })).toHaveValue('Ada Bello')
  await dialog.getByLabel('Versions of each page').selectOption('1')
  await checkPage(page)
  await dialog.getByRole('button', { name: 'Import' }).click()
  await expect(page.getByRole('heading', { name: 'Last import' })).toBeVisible()
  await expect(report).toContainText('were imported', { timeout: 20_000 })
  await checkPage(page)
  await page.screenshot({ path: 'test-results/imports-done.png', fullPage: true })
  await page.goto(`/spaces/${key}`)
  await expect(page.getByRole('heading', { name }).first()).toBeVisible()

  const kim = await member(browser, 'Kim Lind')
  await open(kim, '/imports')
  await expect(kim.getByText('Only administrators can import.')).toBeVisible()
  await kim.context().close()
})
