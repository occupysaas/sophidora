// @vitest-environment node
import { beforeEach, describe, expect, it } from 'vitest'
import { operationList, type OperationId } from './contract.ts'
import { ada } from './data.ts'
import { ajv, createMockServer, pointer } from './server.ts'

let handle: ReturnType<typeof createMockServer>
beforeEach(() => {
  handle = createMockServer()
})
async function call(method: string, path: string, body?: unknown) {
  const response = await handle(new Request(`http://localhost${path}`, { method, ...(body !== undefined && { body: body instanceof FormData ? body : JSON.stringify(body) }) }))
  const text = await response.text()
  const type = response.headers.get('Content-Type')
  return { status: response.status, type, link: response.headers.get('Link'), body: text && type === 'application/json' ? JSON.parse(text) : text }
}

const own = '/api/sophidora/1'
const v2 = '/wiki/api/v2'
const rest = '/wiki/rest/api'
const storage = { representation: 'storage', value: '<p>Hello</p>' }
const doc = { type: 'doc', content: [{ type: 'paragraph', content: [{ type: 'text', text: 'Hello' }] }] }
const form = () => {
  const f = new FormData()
  f.append('file', new File(['Hello'], 'hello.txt', { type: 'text/plain' }))
  return f
}
const zipForm = () => {
  const f = new FormData()
  f.append('file', new File(['x'], 'shop.zip', { type: 'application/zip' }))
  return f
}
type Example = [path: string, body?: unknown, before?: [method: string, path: string, body?: unknown]]
const property: Example[2] = ['POST', `${v2}/pages/102/properties`, { key: 'sync', value: 1 }]
const fileProperty: Example[2] = ['POST', `${v2}/attachments/300/properties`, { key: 'sync', value: 1 }]
/** One working request for each operation. A new operation needs one here. */
const examples: Record<Exclude<OperationId, 'startSingleSignOn' | 'finishSingleSignOn' | 'signedOut' | 'connectGidora' | 'finishGidora'>, Example> = {
  health: ['/healthz'],
  getSession: [`${own}/session`],
  signIn: [`${own}/session`, { email: ada.email, password: 'correct horse' }],
  signOut: [`${own}/session`],
  listTokens: [`${own}/tokens`, undefined, ['POST', `${own}/tokens`, { name: 'Script' }]],
  createToken: [`${own}/tokens`, { name: 'Script' }],
  deleteToken: [`${own}/tokens/1000`, undefined, ['POST', `${own}/tokens`, { name: 'Script' }]],
  getSignIn: [`${own}/sign-in`],
  getGidoraStatus: [`${own}/gidora/status`],
  disconnectGidora: [`${own}/gidora/connection`],
  getGidoraIssues: [`${own}/gidora/issues`, { keys: ['BIKE-1'] }],
  searchGidoraIssues: [`${own}/gidora/search`, { jql: 'project = BIKE', limit: 20 }],
  getSpaces: [`${v2}/spaces?description-format=plain`],
  createSpace: [`${v2}/spaces`, { key: 'NEW', name: 'New' }],
  getSpace: [`${v2}/spaces/1`],
  updateSpace: [`${own}/spaces/1`, { name: 'Bench', status: 'archived' }],
  getAccounts: [`${v2}/users-bulk`, { accountIds: [ada.id] }],
  getImports: [`${own}/imports`],
  startImport: [`${own}/imports`, { file: 'workshop.zip', importing: true }],
  stopImport: [`${own}/imports/stop`],
  uploadExport: [`${own}/imports/files`, zipForm()],
  deleteExport: [`${own}/imports/files/workshop.zip`],
  getNotifications: [`${own}/notifications`],
  countNotifications: [`${own}/notifications/count`],
  readNotifications: [`${own}/notifications/read`, { pageId: '102' }],
  getNotificationSettings: [`${own}/notification-settings`],
  setNotificationSettings: [`${own}/notification-settings`, { email: false }],
  stopEmails: ['/email/stop/stop'],
  getPageWatch: [`${own}/pages/102/watch`],
  setPageWatch: [`${own}/pages/102/watch`, { watching: false }],
  getSpaceWatch: [`${own}/spaces/1/watch`],
  setSpaceWatch: [`${own}/spaces/1/watch`, { watching: true }],
  findPages: [`${own}/pages?query=a`],
  getLinksHere: [`${own}/pages/102/links-here`],
  findSpaces: [`${own}/spaces?query=work`],
  findPeople: [`${own}/people?query=ad`],
  getPageRestrictions: [`${own}/pages/102/restrictions`],
  setPageRestrictions: [`${own}/pages/102/restrictions`, { restriction: 'view', entries: [{ kind: 'group', id: '500', canEdit: true }] }],
  getSpaceRights: [`${own}/spaces/1/rights`],
  getSpacePermissions: [`${own}/spaces/1/permissions`],
  setSpacePermission: [`${own}/spaces/1/permissions`, { kind: 'group', id: '501', allows: ['view'] }],
  getGroups: [`${own}/groups?query=mech`],
  createGroup: [`${own}/groups`, { name: 'Accounts' }],
  renameGroup: [`${own}/groups/500`, { name: 'Workshop' }],
  deleteGroup: [`${own}/groups/500`],
  getGroupMembers: [`${own}/groups/500/members`],
  addGroupMember: [`${own}/groups/500/members/${ada.id}`],
  removeGroupMember: [`${own}/groups/500/members/${ada.id}`],
  getImportedPeople: [`${own}/imported-people`],
  matchImportedPeople: [`${own}/imported-people/match`],
  matchImportedPerson: [`${own}/imported-people/0197f0aa000070008000000000000102`, { accountId: ada.id }],
  getTree: [`${own}/spaces/1/tree?parentId=100`],
  getPages: [`${v2}/pages?body-format=storage&space-id=1,2`],
  getSpacePages: [`${v2}/spaces/1/pages?depth=root`],
  createPage: [`${v2}/pages`, { spaceId: '1', title: 'New', body: storage }],
  getPage: [`${v2}/pages/102?body-format=storage`],
  updatePage: [`${v2}/pages/102`, { id: '102', status: 'current', title: 'Brakes', body: { storage }, version: { number: 3 } }],
  updatePageTitle: [`${v2}/pages/102/title`, { status: 'current', title: 'Discs' }],
  deletePage: [`${v2}/pages/102`],
  removePage: [`${own}/pages/102/remove`, { to: 'archived', below: true }],
  bringBackPage: [`${own}/pages/102/bring-back`, undefined, ['DELETE', `${v2}/pages/102`]],
  purgeRemovedPages: [`${own}/pages/102/removed`, undefined, ['DELETE', `${v2}/pages/102`]],
  getRemovedPages: [`${own}/spaces/1/removed`, undefined, ['DELETE', `${v2}/pages/102`]],
  getPageChildren: [`${v2}/pages/100/direct-children`],
  getPageAncestors: [`${v2}/pages/102/ancestors`],
  getPageDocument: [`${own}/pages/102/document`],
  createPageDocument: [`${own}/pages`, { spaceId: '1', parentId: '100', title: 'New', document: doc }],
  getTemplates: [`${own}/templates`],
  createTemplate: [`${own}/templates`, { spaceId: '1', name: 'Report', document: doc }],
  getTemplate: [`${own}/templates/600`],
  updateTemplate: [`${own}/templates/600`, { basedOn: 1, name: 'Report', document: doc }],
  deleteTemplate: [`${own}/templates/600`],
  savePageDocument: [`${own}/pages/102/document`, { basedOn: 2, title: 'Brakes', document: doc }],
  movePage: [`${own}/pages/102/move`, { parentId: '100', after: '104' }],
  copyPage: [`${own}/pages/101/copy`, { parentId: '100', title: 'Copy', withChildren: true }],
  getPageVersions: [`${v2}/pages/102/versions?body-format=storage`],
  getPageVersion: [`${v2}/pages/102/versions/1`],
  getVersionDocument: [`${own}/pages/102/versions/1/document`],
  restoreVersion: [`${own}/pages/102/versions/1/restore`],
  getDraft: [`${own}/pages/102/draft`, undefined, ['PUT', `${own}/pages/102/draft`, { basedOn: 2, title: 'Brakes', document: doc }]],
  saveDraft: [`${own}/pages/102/draft`, { basedOn: 2, title: '', document: doc }],
  deleteDraft: [`${own}/pages/102/draft`],
  getPageAttachments: [`${v2}/pages/102/attachments`],
  getAttachments: [`${v2}/attachments`],
  getCompatibleAttachmentVersions: [`${v2}/attachments/att300/versions`],
  getCompatibleAttachmentVersion: [`${v2}/attachments/300/versions/1`],
  putPageFile: [`${rest}/content/102/child/attachment`, form()],
  addPageFile: [`${rest}/content/102/child/attachment`, form()],
  updatePageFile: [`${rest}/content/102/child/attachment/att300/data`, form()],
  describePageFile: [`${rest}/content/102/child/attachment/300`, { id: '300', type: 'attachment', version: { number: 2 }, metadata: { mediaType: 'text/plain' } }],
  downloadPageFile: [`${rest}/content/102/child/attachment/300/download`],
  getPageLabels: [`${v2}/pages/102/labels`, undefined, ['POST', `${own}/pages/102/labels`, { add: ['how-to'] }]],
  getContentLabels: [`${v2}/labels?prefix=global`, undefined, ['POST', `${own}/pages/102/labels`, { add: ['how-to'] }]],
  getLabelPages: [`${v2}/labels/314/pages`, undefined, ['POST', `${own}/pages/102/labels`, { add: ['a'] }]],
  addPageLabels: [`${rest}/content/102/label`, [{ prefix: 'global', name: 'how-to' }]],
  removePageLabel: [`${rest}/content/102/label?name=how-to`],
  removePageLabelByPath: [`${rest}/content/102/label/how-to`],
  getPageProperties: [`${v2}/pages/102/properties`, undefined, property],
  createPageProperty: [`${v2}/pages/102/properties`, { key: 'sync', value: [1] }],
  getPageProperty: [`${v2}/pages/102/properties/1000`, undefined, property],
  updatePageProperty: [`${v2}/pages/102/properties/1000`, { key: 'sync', value: null, version: { number: 2 } }, property],
  deletePageProperty: [`${v2}/pages/102/properties/1000`, undefined, property],
  getAttachmentProperties: [`${v2}/attachments/300/properties`, undefined, fileProperty],
  createAttachmentProperty: [`${v2}/attachments/300/properties`, { key: 'sync', value: [1] }],
  getAttachmentProperty: [`${v2}/attachments/300/properties/1000`, undefined, fileProperty],
  updateAttachmentProperty: [`${v2}/attachments/300/properties/1000`, { key: 'sync', value: null, version: { number: 2 } }, fileProperty],
  deleteAttachmentProperty: [`${v2}/attachments/300/properties/1000`, undefined, fileProperty],
  getPageDescendants: [`${v2}/pages/100/descendants?depth=1`],
  searchContent: [`${rest}/search?cql=type%3Dpage`],
  getCurrentUser: [`${rest}/user/current`],
  getRestSpaces: [`${rest}/space?expand=description.plain`],
  createRestSpace: [`${rest}/space`, { key: 'DCNEW', name: 'DC New', description: { plain: { value: 'Notes', representation: 'plain' } } }],
  getRestSpace: [`${rest}/space/WORK?expand=description.plain`],
  getRestSpaceContent: [`${rest}/space/WORK/content`],
  getRestContents: [`${rest}/content?spaceKey=WORK&expand=body.storage,version,space`],
  createRestContent: [`${rest}/content`, { type: 'page', title: 'New DC', space: { key: 'WORK' }, body: { storage } }],
  getRestContent: [`${rest}/content/102?expand=body.storage,version,space`],
  updateRestContent: [`${rest}/content/102`, { id: '102', type: 'page', title: 'Brakes', body: { storage }, version: { number: 3 } }],
  deleteRestContent: [`${rest}/content/102`],
  getRestContentChildren: [`${rest}/content/100/child/page`],
  getRestContentAttachments: [`${rest}/content/102/child/attachment`],
  getRestContentLabels: [`${rest}/content/102/label`, undefined, ['POST', `${own}/pages/102/labels`, { add: ['how-to'] }]],
  getRestContentHistory: [`${rest}/content/102/history`],
  getRestContentVersions: [`${rest}/content/102/version`],
  getRestContentRestrictions: [`${rest}/content/102/restriction`],
  getRestContentRestrictionsByOperation: [`${rest}/content/102/restriction/byOperation`],
  getAttachment: [`${v2}/attachments/300`],
  deleteAttachment: [`${v2}/attachments/300`],
  uploadAttachment: [`${own}/pages/102/attachments`, form()],
  getPageFile: [`${own}/pages/102/file?name=pads.txt`],
  getAttachmentVersions: [`${own}/attachments/300/versions`],
  downloadAttachment: [`${own}/attachments/300/download`],
  getCommentThreads: [`${own}/pages/102/comments`],
  createComment: [`${own}/pages/102/comments`, { kind: 'inline', document: doc, selection: { text: 'pads', index: 0, count: 2 } }],
  updateComment: [`${own}/comments/400`, { basedOn: 1, document: doc }],
  setCommentResolution: [`${own}/comments/402/resolution`, { resolved: true }],
  getThreadReplies: [`${own}/comments/402/replies`],
  getPageFooterComments: [`${v2}/pages/102/footer-comments?body-format=storage`],
  createFooterComment: [`${v2}/footer-comments`, { pageId: '102', body: storage }],
  getFooterComment: [`${v2}/footer-comments/401`],
  updateFooterComment: [`${v2}/footer-comments/400`, { version: { number: 2 }, body: storage }],
  deleteFooterComment: [`${v2}/footer-comments/400`],
  getFooterCommentReplies: [`${v2}/footer-comments/400/children`],
  getPageInlineComments: [`${v2}/pages/102/inline-comments?resolution-status=open,reopened`],
  createInlineComment: [`${v2}/inline-comments`, { pageId: '102', body: storage, inlineCommentProperties: { textSelection: 'pads', textSelectionMatchCount: 2, textSelectionMatchIndex: 0 } }],
  getInlineComment: [`${v2}/inline-comments/403`],
  updateInlineComment: [`${v2}/inline-comments/402`, { version: { number: 2 }, resolved: true }],
  deleteInlineComment: [`${v2}/inline-comments/402`],
  getInlineCommentReplies: [`${v2}/inline-comments/402/children`],
  changeLabels: [`${own}/pages/102/labels`, { add: ['Safety'], remove: ['old'] }],
  getLabels: [`${own}/labels`, undefined, ['POST', `${own}/pages/102/labels`, { add: ['safety'] }]],
  search: [`${own}/search?query=pads`],
}

describe('every operation answers as the contract says', () => {
  it.each(operationList.filter((o) => o.id in examples))('$id', async ({ id, method, path, pattern, status }) => {
    const [address, body, before] = examples[id as keyof typeof examples]
    if (before) expect((await call(...before)).status).toBeLessThan(300)
    expect(new URL(address, 'http://localhost').pathname).toMatch(pattern)
    const reply = await call(method, address, body)
    expect([reply.status, reply.body]).toEqual([status, status === 204 ? '' : expect.anything()])
    if (reply.type !== 'application/json') return
    const validate = ajv.compile({ $ref: pointer('paths', path, method.toLowerCase(), 'responses', String(status), 'content', 'application/json', 'schema') })
    validate(reply.body)
    expect(validate.errors ?? []).toEqual([])
    // Lists must have something in them, or their items weren't checked.
    for (const name of ['results', 'tokens']) if (reply.body[name]) expect(reply.body[name].length).toBeGreaterThan(0)
  })
})

it('pages through a list', async () => {
  const seen: string[] = []
  let next: string | undefined = `${v2}/pages?limit=3`
  while (next) {
    const { body, link } = await call('GET', next)
    seen.push(...body.results.map((p: { id: string }) => p.id))
    next = body._links.next
    expect(link).toBe(next ? `<${next}>; rel="next"` : null)
  }
  expect(seen).toEqual(['100', '101', '102', '103', '104', '105', '200', '201'])
})

it('refuses what the contract does not allow', async () => {
  for (const [method, path, body, status] of [
    ['GET', `${v2}/pages?limit=251`, undefined, 400],
    ['GET', `${v2}/pages/102?body-format=atlas_doc_format`, undefined, 400],
    ['GET', `${v2}/pages/abc`, undefined, 400],
    ['GET', `${v2}/spaces?labels=a`, undefined, 400],
    ['POST', `${v2}/spaces`, { key: 'work', name: 'x' }, 400],
    ['POST', `${v2}/spaces`, { key: 'my-team', name: 'x' }, 400],
    ['POST', `${own}/groups`, { name: 'sales' }, 400],
    ['PUT', `${own}/spaces/1/permissions`, { kind: 'group', id: '999', allows: ['view'] }, 400],
    ['PUT', `${own}/spaces/1/permissions`, { kind: 'everyone', allows: ['fly'] }, 400],
    ['GET', `${v2}/pages/999`, undefined, 404],
    ['GET', `${v2}/nothing`, undefined, 404],
    ['PATCH', `${v2}/pages`, undefined, 405],
    ['GET', `${own}/search`, undefined, 400],
    ['GET', `${own}/search?cql=nothing`, undefined, 400],
    ['PUT', `${own}/templates/600`, { basedOn: 2, name: 'Report', document: { type: 'doc', content: [] } }, 409],
    ['POST', `${own}/pages/102/labels`, { add: ['a b'] }, 400],
    ['POST', `${v2}/pages`, undefined, 400],
    ['POST', `${v2}/pages`, { spaceId: '1', title: 'x', body: { representation: 'wiki', value: 'x' } }, 400],
    ['POST', `${v2}/pages`, { spaceId: '1', title: 'Brakes' }, 400],
    ['POST', `${v2}/pages?root-level=true`, { spaceId: '1', title: 'x', parentId: '100' }, 400],
    ['PUT', `${v2}/pages/102`, { id: '102', status: 'current', title: 'Brakes', body: storage, version: { number: 2 } }, 409],
    ['PUT', `${own}/pages/102/document`, { basedOn: 1, title: 'Brakes', document: doc }, 409],
    ['POST', `${own}/pages/101/move`, { parentId: '102', after: null }, 400],
    ['POST', `${v2}/footer-comments`, { body: storage }, 400],
    ['DELETE', `${v2}/pages/102?purge=true`, undefined, 400],
  ] as const) {
    const reply = await call(method, path, body)
    expect([method, path, reply.status]).toEqual([method, path, status])
    expect(reply.body.error.message).toBeTruthy()
  }
})

it('has the errors of version 1 of Confluence’s API', async () => {
  const { status, body } = await call('GET', `${rest}/search`)
  expect([status, body]).toEqual([400, { statusCode: 400, message: 'Some fields need another value. cql: It is missing.', data: { cql: 'It is missing.' } }])
})

it('needs someone who is signed in', async () => {
  await call('DELETE', `${own}/session`)
  expect((await call('GET', `${v2}/pages`)).status).toBe(401)
  expect((await call('GET', `${own}/session`)).body).toMatchObject({ user: null })
})

it('keeps the order of moved pages, and unknown content', async () => {
  await call('POST', `${own}/pages/105/move`, { parentId: '100', after: null })
  expect((await call('GET', `${own}/spaces/1/tree?parentId=100`)).body.results.map((p: { id: string }) => p.id)).toEqual(['105', '101', '104'])
  const value = '<acme:thing a="1">x</acme:thing>'
  const { body } = await call('POST', `${v2}/pages`, { spaceId: '1', title: 'Odd', body: { representation: 'storage', value } })
  expect((await call('GET', `${v2}/pages/${body.id}?body-format=storage`)).body.body.storage.value).toBe(value)
})
