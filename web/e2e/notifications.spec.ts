import { expect, test } from '@playwright/test'
import { checkPage, member, open, unique } from './helpers'

const v2 = '/wiki/api/v2'
const own = '/api/sophidora/1'
for (const [locale, theme] of [['en', 'light'], ['de', 'dark'], ['he', 'light']] as const) {
  test(`someone hears about a page in ${locale}, ${theme}`, async ({ page, browser }) => {
    const name = unique()
    const space = await (await page.request.post(`${v2}/spaces`, { data: { key: 'N' + name, name: 'Workshop' } })).json()
    const add = async (title: string) => (await (await page.request.post(`${v2}/pages`, { data: { spaceId: space.id, title, body: { representation: 'storage', value: '<p>x</p>' } } })).json()).id as string
    const brakes = await add(`Brakes ${name}`)
    const kim = await member(browser, 'Kim Lind')
    await open(kim, `/pages/${brakes}`, locale, theme)
    const bell = kim.locator('header a[href="/notifications"]')
    await expect(bell).toBeVisible()

    // The menu says whether they watch it.
    await kim.locator('main [aria-haspopup=menu]').first().click()
    await kim.getByRole('menuitem').nth(3).click()
    await expect(kim.locator('main [role=status] span').first()).toBeVisible()
    await checkPage(kim)
    await kim.goto(`/spaces/N${name}`)
    await kim.locator('main h1 ~ * button, main h1 ~ button').first().click()
    await expect.poll(async () => (await (await kim.request.get(`${own}/spaces/${space.id}/watch`)).json()).watching).toBe(true)
    await checkPage(kim)

    await page.request.post(`${own}/pages/${brakes}/comments`, { data: { kind: 'footer', document: { type: 'doc', content: [{ type: 'paragraph', content: [{ type: 'text', text: 'Hello' }] }] } } })
    await add(`Tyres ${name}`)
    await kim.goto('/')
    await expect(bell).toHaveAttribute('aria-label', /2/)
    await bell.click()
    const items = kim.locator('main li')
    await expect(items).toHaveCount(2)
    await checkPage(kim)
    await kim.screenshot({ path: `test-results/notifications-${locale}-${test.info().project.name}.png` })
    // Opening the page is reading it.
    await kim.getByRole('link', { name: `Brakes ${name}` }).click()
    await expect(kim).toHaveURL(new RegExp(`/pages/${brakes}\\?comment=`))
    await expect(bell).toHaveAttribute('aria-label', /1/)
    await kim.goto('/notifications')
    await kim.locator('main input[type=checkbox]').check()
    await expect(items).toHaveCount(1)
    await kim.locator('main h1 ~ * button, main h1 ~ button').first().click()
    await expect(items).toHaveCount(0)
    await expect(bell).not.toHaveAttribute('aria-label', /\d/)
    await checkPage(kim)

    await kim.goto('/account')
    const email = kim.locator('main input[type=checkbox]')
    await expect(email).toBeChecked()
    await email.click()
    await expect.poll(async () => (await (await kim.request.get(`${own}/notification-settings`)).json())).toMatchObject({ email: false, language: locale })
    await checkPage(kim)
    await kim.screenshot({ path: `test-results/account-${locale}-${test.info().project.name}.png` })
    await kim.context().close()
  })
}

test('someone without a session turns off emails', async ({ browser }) => {
  const context = await browser.newContext({ storageState: { cookies: [], origins: [] } })
  const page = await context.newPage()
  await open(page, '/email/stop/wrong')
  await checkPage(page)
  await page.locator('main').getByRole('button').click()
  await expect(page.getByRole('alert')).toHaveText('This link doesn’t work.')
  await context.close()
})
