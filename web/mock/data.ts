// The made-up data that the mock server starts with: the wiki of a bicycle shop.
import type { components } from '../src/api/schema'

type Schemas = components['schemas']
export type Doc = Schemas['Document']
type Node = Schemas['DocumentNode']

export interface MockVersion {
  number: number
  title: string
  doc: Doc
  authorId: string
  createdAt: string
  message: string
  minor?: boolean
}
export interface MockPage {
  id: string
  spaceId: string
  parentId: string | null
  status: Schemas['PageStatus']
  ownerId: string
  versions: MockVersion[]
  draft?: Schemas['Draft']
  /** Pages that went to the trash or the archive together have the same. */
  removedAt?: string
  labels?: string[]
  properties?: Schemas['ContentProperty'][]
  restriction?: Schemas['RestrictionLevel']
  restrictions?: Schemas['PageRestriction'][]
}
export interface MockFile {
  id: string
  pageId: string
  status: 'current' | 'trashed'
  properties?: Schemas['ContentProperty'][]
  versions: { name: string; type: string; data: Uint8Array<ArrayBuffer>; comment: string; authorId: string; createdAt: string }[]
}
export interface MockComment {
  id: string
  kind: 'footer' | 'inline'
  pageId: string
  parentId?: string
  authorId: string
  selection: string
  resolution: Schemas['InlineComment']['resolutionStatus']
  /** Those from our own operations have a document. */
  versions: { storage: string; doc?: Doc; createdAt: string; message: string }[]
}

export const ada = { id: '0197f0aa000070008000000000000001', email: 'ada@example.com', name: 'Ada Bello', administrator: true }
export const mei = { id: '0197f0aa000070008000000000000002', email: 'mei@example.com', name: 'Mei Tanaka', administrator: false }

const t = (text: string, ...marks: string[]): Node => ({ type: 'text', text, ...(marks.length > 0 && { marks: marks.map((type) => ({ type })) }) })
const p = (...content: Node[]): Node => ({ type: 'paragraph', content })
const h = (level: number, text: string): Node => ({ type: 'heading', attrs: { level }, content: [t(text)] })
const list = (...items: string[]): Node => ({ type: 'bulletList', content: items.map((text) => ({ type: 'listItem', content: [p(t(text))] })) })
const doc = (...content: Node[]): Doc => ({ type: 'doc', content })

export function seed() {
  const start = '2026-12-01T09:00:00Z'
  const space = (id: string, key: string, name: string, homepageId: string, about: string): Schemas['Space'] & { about: string } => ({
    id, key, name, about, homepageId, type: 'global', status: 'current', authorId: ada.id, spaceOwnerId: ada.id, createdAt: start, description: {}, _links: { webui: `/spaces/${key}` },
  })
  const page = (id: string, spaceId: string, parentId: string | null, title: string, ...content: Node[]): MockPage => ({
    id, spaceId, parentId, status: 'current', ownerId: ada.id,
    versions: [{ number: 1, title, doc: doc(...content), authorId: ada.id, createdAt: start, message: '' }],
  })
  const pages = [
    page('100', '1', null, 'Workshop', p(t('Everything about '), t('repairs', 'strong'), t('.')), h(2, 'Open'), list('Monday to Friday, 9 to 18', 'Saturday, 10 to 14')),
    page('101', '1', '100', 'Repairs', p(t('How we work on a bicycle.'))),
    page('102', '1', '101', 'Brakes', h(2, 'Before you start'), p({ ...t('Check the pads'), marks: [{ type: 'comment', attrs: { ref: 'mark-402' } }] }, t('.')), { type: 'macro', attrs: { name: 'note', rich: true }, content: [p(t('Never oil a disc.'))] }),
    page('103', '1', '101', 'Wheels', p(t('True the wheel, then check the tyre.')), { type: 'codeBlock', content: [t('32 spokes')] }),
    page('104', '1', '100', 'Suppliers', p(t('Who sells us parts.')), { type: 'macro', attrs: { name: 'acme-map', body: 'Lisbon' } }),
    page('105', '1', '100', 'מדריך', p(t('דף בעברית, מימין לשמאל.'))),
    page('200', '2', null, 'Shop', p(t('For everyone who sells.'))),
    page('201', '2', '200', 'Returns', p(t('Thirty days, with the receipt.'))),
  ]
  const brakes = pages[2]!
  brakes.versions.push({ ...brakes.versions[0]!, number: 2, authorId: mei.id, createdAt: '2026-12-10T14:30:00Z', message: 'Mention the pads', doc: doc(...brakes.versions[0]!.doc.content, p(t('Order pads when four are left.'))) })
  const files: MockFile[] = [
    { id: '300', pageId: '102', status: 'current', versions: [{ name: 'pads.txt', type: 'text/plain', data: new TextEncoder().encode('Pads: 12'), comment: '', authorId: mei.id, createdAt: '2026-12-10T14:31:00Z' }] },
  ]
  const comment = (id: string, kind: MockComment['kind'], text: string, more: Partial<MockComment> = {}): MockComment => ({
    id, kind, pageId: '102', authorId: mei.id, selection: '', resolution: 'open', versions: [{ storage: `<p>${text}</p>`, createdAt: '2026-12-11T08:00:00Z', message: '' }], ...more,
  })
  const comments = [
    comment('400', 'footer', 'Which pads do we use?'),
    comment('401', 'footer', 'The red ones.', { parentId: '400', authorId: ada.id }),
    comment('402', 'inline', 'How often?', { selection: 'Check the pads' }),
    comment('403', 'inline', 'Every month.', { parentId: '402', authorId: ada.id }),
  ]
  return {
    user: ada as typeof ada | null,
    people: [ada, mei],
    imported: [
      { id: '0197f0aa000070008000000000000101', name: 'Mei T.', email: 'mei@example.com', versions: 12, sameEmail: { id: mei.id, name: mei.name } },
      { id: '0197f0aa000070008000000000000102', name: 'Lee Park', email: '', versions: 3 },
    ] as Schemas['ImportedPerson'][],
    tokens: [] as Schemas['Token'][],
    spaces: [space('1', 'WORK', 'Workshop', '100', 'Repairs and parts'), space('2', 'SHOP', 'Shop', '200', '')],
    /** The pages with one parent are in the order of this list. */
    pages,
    files,
    comments,
    templates: [{ id: '600', name: 'Weekly report', version: 1, document: doc(h(2, 'Done'), p(t('Nothing yet'))) }] as (Schemas['Template'] & { spaceId?: string })[],
    groups: [{ id: '500', name: 'Mechanics', members: [mei.id] }, { id: '501', name: 'Sales', members: [] as string[] }],
    /** Who may do what in each space. The mock only lists it: Ada, who is signed in, may do everything. */
    permissions: {
      1: [{ kind: 'everyone', name: '', allows: ['view', 'create', 'edit', 'delete', 'comment'] }, { kind: 'group', id: '500', name: 'Mechanics', allows: ['view', 'administer'] }],
      2: [{ kind: 'everyone', name: '', allows: ['view'] }],
    } as Record<string, Schemas['SpacePermission'][]>,
    exports: [{ name: 'workshop.zip', size: 4_200_000, modifiedAt: '2026-12-12T09:00:00Z' }] as Schemas['ImportFile'][],
    /** The mock finishes everything at once. */
    run: null as Schemas['ImportRun'] | null,
    /** What Ada was told, newest first. */
    notifications: [
      { id: '601', kind: 'mentioned', pageId: '102', commentId: '400', actorId: mei.id, createdAt: '2026-12-11T08:00:00Z', read: false },
      { id: '600', kind: 'edited', pageId: '102', actorId: mei.id, createdAt: '2026-12-10T14:30:00Z', read: true },
    ] as { id: string; kind: Schemas['Notification']['kind']; pageId: string; commentId?: string; actorId: string; createdAt: string; read: boolean }[],
    settings: { email: true, language: 'en', available: true } as Schemas['NotificationSettings'],
    /** The pages and spaces that Ada watches. */
    watched: ['102'],
    gidora: {
      enabled: true,
      url: 'https://tracker.example.org',
      connected: true,
      issues: [
        { key: 'BIKE-1', summary: 'Replace worn brake pads', status: 'In Progress', statusCategory: 'indeterminate', issueType: 'Task', assignee: ada.name, url: 'https://tracker.example.org/browse/BIKE-1' },
        { key: 'BIKE-2', summary: 'True the rear wheel', status: 'Done', statusCategory: 'done', issueType: 'Task', assignee: mei.name, url: 'https://tracker.example.org/browse/BIKE-2' },
        { key: 'BIKE-3', summary: 'Order chain oil', status: 'To Do', statusCategory: 'new', issueType: 'Bug', assignee: '', url: 'https://tracker.example.org/browse/BIKE-3' },
      ] as Schemas['GidoraIssue'][],
    },
    nextId: 1000,
  }
}
export type State = ReturnType<typeof seed>
