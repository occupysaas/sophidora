import { expect, test } from '@playwright/test'
import { checkPage, open, unique } from './helpers'

const v2 = '/wiki/api/v2'
const macro = (name: string, inside = '') => `<ac:structured-macro ac:name="${name}">${inside}</ac:structured-macro>`
const about = (title: string) => `<ac:parameter ac:name=""><ac:link><ri:page ri:content-title="${title}"/></ac:link></ac:parameter>`
// The smallest PNG: one grey pixel.
const png = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAAAAAA6fptVAAAACklEQVR4nGNoAAAAggCBd81ytgAAAABJRU5ErkJggg==', 'base64')

for (const [locale, theme] of [['en', 'light'], ['de', 'dark'], ['he', 'light']] as const) {
  test(`a page shows what macros of Confluence stand for in ${locale}, ${theme}`, async ({ page }) => {
    const space = await (await page.request.post(`${v2}/spaces`, { data: { key: 'M' + unique(), name: 'Home' } })).json()
    const add = async (title: string, value: string) => (await (await page.request.post(`${v2}/pages`, { data: { spaceId: space.id, title, body: { representation: 'storage', value } } })).json()).id as string
    const parts = await add('Parts', `<p>All parts</p>${macro('excerpt', '<ac:rich-text-body><p>Only pads</p></ac:rich-text-body>')}${macro('include', about('Guide'))}`)
    const id = await add('Guide', `<p>Start ${macro('anchor', '<ac:parameter ac:name="">Shelf</ac:parameter>')}</p>${macro('include', about('Parts'))}${macro('excerpt-include', about('Parts'))}${macro('include', about('Nowhere'))}`
      + `${macro('noformat', '<ac:plain-text-body><![CDATA[a  <b>]]></ac:plain-text-body>')}${macro('attachments')}${macro('gallery')}`
      + `${macro('viewpdf', '<ac:parameter ac:name="name"><ri:attachment ri:filename="plan.pdf"/></ac:parameter>')}${macro('jira', '<ac:parameter ac:name="key">BIKE-1</ac:parameter>')}`
      + '<p><ac:link ac:anchor="Shelf"><ac:plain-text-link-body><![CDATA[To the shelf]]></ac:plain-text-link-body></ac:link></p>')
    for (const file of [{ name: 'pad.png', mimeType: 'image/png', buffer: png }, { name: 'plan.pdf', mimeType: 'application/pdf', buffer: Buffer.from('%PDF-1.4') }]) {
      expect((await page.request.post(`/api/sophidora/1/pages/${id}/attachments`, { multipart: { file } })).ok()).toBe(true)
    }
    await open(page, `/pages/${id}`, locale, theme)
    const text = page.locator('main article > div > .page-text')
    await expect(text.getByText('All parts')).toHaveCount(1)
    await expect(text.getByText('Only pads')).toHaveCount(2)
    // The page that includes this one again is a link there.
    await expect(text.locator('.page-text a[data-inside]')).toHaveAttribute('href', `/pages/${id}`)
    await expect(text.locator('.page-gallery img')).toHaveCount(1)
    await expect(text.getByRole('link', { name: 'plan.pdf' })).toHaveCount(2)
    await expect(text.locator('details.page-unknown')).toContainText('jira')
    await checkPage(page)
    await page.screenshot({ path: `test-results/macros-${locale}-${test.info().project.name}.png`, fullPage: true })
    await text.getByRole('link', { name: 'To the shelf' }).click()
    await expect(page).toHaveURL(/#h-shelf$/)

    await page.locator('main h1 ~ button').first().click()
    const dialog = page.locator('dialog[open]')
    await expect(dialog.locator('.ProseMirror')).toContainText('Shelf')
    await checkPage(page)
    await page.screenshot({ path: `test-results/macros-editor-${locale}-${test.info().project.name}.png` })
    await dialog.locator('.ProseMirror').getByText('Start').click()
    await page.keyboard.type('x')
    await dialog.locator('button[type=submit]').click()
    await expect(dialog).toHaveCount(0)
    const saved = (await (await page.request.get(`${v2}/pages/${id}?body-format=storage`)).json()).body.storage.value as string
    expect(saved).toContain(macro('include', about('Parts')))
    expect(saved).not.toContain(parts)
  })
}
