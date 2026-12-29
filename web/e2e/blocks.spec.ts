import { expect, test } from '@playwright/test'
import { checkPage, open, unique } from './helpers'

const v2 = '/wiki/api/v2'
for (const [locale, theme] of [['en', 'light'], ['de', 'dark'], ['he', 'light']] as const) {
  test(`someone uses blocks in ${locale}, ${theme}`, async ({ page }) => {
    const space = await (await page.request.post(`${v2}/spaces`, { data: { key: 'B' + unique(), name: 'Home' } })).json()
    const add = async (title: string, value: string, parentId?: string) => (await (await page.request.post(`${v2}/pages`, { data: { spaceId: space.id, parentId, title, body: { representation: 'storage', value } } })).json()).id as string
    const macro = (name: string, body: string, title = '') => `<ac:structured-macro ac:name="${name}">${title && `<ac:parameter ac:name="title">${title}</ac:parameter>`}${body && `<ac:rich-text-body>${body}</ac:rich-text-body>`}</ac:structured-macro>`
    const status = (colour: string) => `<ac:structured-macro ac:name="status"><ac:parameter ac:name="colour">${colour}</ac:parameter><ac:parameter ac:name="title">${colour} one</ac:parameter></ac:structured-macro> `
    const id = await add('Guide', macro('toc', '') + '<h1>Opening hours</h1><p>' + ['Grey', 'Red', 'Yellow', 'Green', 'Blue', 'Purple'].map(status).join('') + '</p>'
      + ['info', 'tip', 'note', 'warning', 'panel'].map((name) => macro(name, '<p>Some <a href="https://example.com">text</a></p>', name === 'panel' ? 'A title' : '')).join('')
      + '<ac:layout><ac:layout-section ac:type="two_left_sidebar"><ac:layout-cell><h2>Pads</h2></ac:layout-cell><ac:layout-cell><p>Wide</p></ac:layout-cell></ac:layout-section></ac:layout>'
      + macro('expand', '<p>Inside</p>', 'Why') + macro('children', '') + '<p>Last</p>')
    await add('Below it', '<p>x</p>', id)
    await open(page, `/pages/${id}`, locale, theme)
    const text = page.locator('main article > div > .page-text')
    await expect(text.getByRole('link', { name: 'Below it' })).toBeVisible()
    await expect(text.getByText('Inside')).toBeHidden()
    await text.locator('summary').click()
    await expect(text.getByText('Inside')).toBeVisible()
    await checkPage(page)
    await page.screenshot({ path: `test-results/blocks-${locale}-${test.info().project.name}.png`, fullPage: true })
    await text.getByRole('link', { name: 'Pads' }).click()
    await expect(page).toHaveURL(/#h-pads$/)
    await expect(text.locator('#h-pads')).toBeInViewport()

    await page.locator('main h1 ~ button').first().click()
    const dialog = page.locator('dialog[open]')
    const editor = dialog.locator('.ProseMirror')
    await expect(editor).toBeFocused()
    await editor.getByText('Last').click()
    await page.keyboard.press('End')
    const insert = async (n: number) => {
      await dialog.locator('[aria-haspopup=menu]').first().click()
      await page.getByRole('menuitem').nth(n).click()
    }
    await insert(4) // a warning
    await page.keyboard.type('Hot')
    const settings = dialog.locator('[role=group]')
    await settings.locator('button').first().click()
    await checkPage(page)
    await settings.locator('input').fill('Mind')
    await settings.locator('input').press('Enter')
    await expect(editor.locator('.page-panel-warning').last()).toContainText('MindHot')
    await checkPage(page)
    await page.screenshot({ path: `test-results/blocks-editor-${locale}-${test.info().project.name}.png` })
    await editor.locator('.page-status').first().click()
    await settings.locator('button').first().click()
    await settings.locator('select').selectOption('Green')
    await settings.locator('button').nth(2).click()
    await checkPage(page)
    await dialog.locator('button[type=submit]').click()
    await expect(dialog).toHaveCount(0)
    const saved = (await (await page.request.get(`${v2}/pages/${id}?body-format=storage`)).json()).body.storage.value as string
    expect(saved).toContain('<p>Last</p><ac:structured-macro ac:name="warning"><ac:parameter ac:name="title">Mind</ac:parameter><ac:rich-text-body><p>Hot</p></ac:rich-text-body></ac:structured-macro>')
    expect(saved).toContain('<ac:parameter ac:name="colour">Green</ac:parameter><ac:parameter ac:name="title">Grey one</ac:parameter>')
  })
}
