// One handler for each operation in the API contract. The types come from the
// contract, so a missing handler or a wrong shape fails type checking.
import type { components } from '../src/api/schema'
import type { OperationId, Reply, RequestBody } from './contract.ts'
import type { Doc, MockComment, MockFile, MockPage, State } from './data.ts'
import { ApiError, notFound } from './errors.ts'

type Schemas = components['schemas']
export interface Context<Id extends OperationId> {
  state: State
  params: Record<string, string>
  query: URLSearchParams
  body: RequestBody<Id>
  form?: FormData
  origin: string
}
type Handlers = { [Id in OperationId]: (c: Context<Id>) => Reply<Id> | Response }
type Any = Pick<Context<OperationId>, 'state' | 'params' | 'query' | 'origin'>

const now = () => new Date().toISOString()
const newId = (state: State) => String(state.nextId++)
const values = (query: URLSearchParams, name: string) => query.getAll(name).flatMap((v) => v.split(','))
const invalid = (field: string, message: string) => new ApiError(400, 'Some fields need another value.', { [field]: message })
const conflict = () => new ApiError(409, 'Someone else changed this first.')
const escape = (text: string) => text.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;')

/** A part of a list. The cursor is only a position, which is enough for a mock. */
function part<T>({ query, origin }: Any, path: string, all: T[], standard = 25) {
  const from = Number(query.get('cursor') ?? 0)
  if (!Number.isInteger(from) || from < 0) throw invalid('cursor', 'Use the one from the answer before.')
  const limit = Number(query.get('limit') ?? standard)
  const links: Schemas['ListLinks'] = { base: origin }
  if (from + limit < all.length) {
    const next = new URLSearchParams(query)
    next.set('cursor', String(from + limit))
    next.set('limit', String(limit))
    links.next = `${path}?${next}`
  }
  return { results: all.slice(from, from + limit), _links: links }
}

/** Sorts by one of these, by its name or, for the other way round, with a minus. */
function sorted<T>(query: URLSearchParams, all: T[], by: Record<string, (item: T) => string | number>, standard?: string) {
  const sort = query.get('sort') ?? standard
  if (!sort) return all
  const [value, way] = [by[sort.replace(/^-/, '')]!, sort.startsWith('-') ? -1 : 1]
  return all.toSorted((a, b) => (value(a) < value(b) ? -way : value(a) > value(b) ? way : 0))
}

// Not the real conversion, which is the server's: storage format that comes in
// is kept as one unknown block, and going out only the text is right.
const fromStorage = (value: string): Doc => ({ type: 'doc', content: value ? [{ type: 'storage', attrs: { name: 'page', source: value } }] : [] })
const plainText = (nodes: Schemas['DocumentNode'][] = []): string => nodes.map((n) => (n.text ?? (typeof n.attrs?.source === 'string' ? n.attrs.source.replace(/<[^>]*>/g, ' ') : plainText(n.content) + ' '))).join('')
const toStorage = (doc: Doc) => doc.content.map((n) => (typeof n.attrs?.source === 'string' ? n.attrs.source : `<p>${escape(plainText([n]).trim())}</p>`)).join('')
function written(body: Schemas['BodyWrite'] | undefined) {
  if (!body) return ''
  const value = body.storage?.value ?? body.value
  if (value === undefined || (!body.storage && body.representation !== 'storage')) throw invalid('body', 'Send storage format.')
  return value
}
const shown = (query: URLSearchParams, value: () => string): Schemas['Body'] => (query.has('body-format') ? { storage: { representation: 'storage', value: value() } } : {})

const spaceIn = (state: State, id: string | undefined) => state.spaces.find((s) => s.id === id) ?? fail()
const pageIn = (state: State, id: string | undefined) => state.pages.find((p) => p.id === id) ?? fail()
const fileIn = (state: State, id: string | undefined) => state.files.find((f) => f.id === id) ?? fail()
const commentIn = (state: State, kind: MockComment['kind'], id: string | undefined) => state.comments.find((c) => c.kind === kind && c.id === id) ?? fail()
function fail(): never {
  throw notFound()
}
const restrictionsOf = (state: State, p: MockPage): Schemas['PageRestrictions'] => ({
  restriction: p.restriction ?? 'none', entries: p.restrictions ?? [], hiddenBy: above(state, p).filter((o) => o.restriction === 'view').map((o) => ({ id: o.id, title: latest(o.versions).title })),
})
const groupIn = (state: State, id: string | undefined) => state.groups.find((g) => g.id === id) ?? fail()
const allRights: Schemas['SpaceRight'][] = ['view', 'create', 'edit', 'delete', 'comment', 'administer']
function freeGroupName(state: State, name: string, except?: string) {
  if (state.groups.some((g) => g.id !== except && g.name.toLowerCase() === name.trim().toLowerCase())) throw invalid('name', 'Another group has this name.')
  return name.trim()
}
const templateIn = (state: State, id: string | undefined) => state.templates.find((o) => o.id === id) ?? fail()
const template = ({ id, name, version, document }: State['templates'][number]): Schemas['Template'] => ({ id, name, version, document })
function freeTemplateName(state: State, name: string, spaceId?: string, except?: string) {
  if (state.templates.some((o) => o.id !== except && o.spaceId === spaceId && o.name.toLowerCase() === name.trim().toLowerCase())) throw invalid('name', 'Another template has this name.')
}
function watch(state: State, id: string, watching: boolean) {
  state.watched = state.watched.filter((w) => w !== id)
  if (watching) state.watched.push(id)
  return { watching }
}
const latest = <T>(versions: T[]) => versions[versions.length - 1]!
const versionIn = (page: MockPage, number: string) => page.versions.find((v) => v.number === Number(number)) ?? fail()
const childrenOf = (state: State, spaceId: string, parentId: string | null) => state.pages.filter((p) => p.spaceId === spaceId && p.parentId === parentId && p.status === 'current')
function above(state: State, page: MockPage): MockPage[] {
  const parent = state.pages.find((p) => p.id === page.parentId)
  return parent ? [...above(state, parent), parent] : []
}

/** A page in the trash or the archive, with those that went there with it. */
function together(state: State, p: MockPage): MockPage[] {
  return [p, ...state.pages.filter((o) => o.parentId === p.id && o.status === p.status && o.removedAt === p.removedAt).flatMap((o) => together(state, o))]
}
function takeAway(state: State, p: MockPage, to: 'trashed' | 'archived', below: boolean) {
  const down = (o: MockPage): MockPage[] => [o, ...state.pages.filter((c) => c.parentId === o.id && c.status !== 'trashed').flatMap(down)]
  const all = below ? down(p) : [p]
  if (state.spaces.some((s) => all.some((o) => s.homepageId === o.id))) throw new ApiError(400, 'The space’s home page would go. Choose another one first.')
  const removedAt = now()
  for (const o of all) Object.assign(o, { status: to, removedAt })
  if (below) return
  // Its children go where it was.
  const children = state.pages.filter((o) => o.parentId === p.id)
  state.pages = state.pages.filter((o) => !children.includes(o))
  state.pages.splice(state.pages.indexOf(p), 0, ...children)
  for (const child of children) child.parentId = p.parentId
}

const space = ({ query }: Any, { about, ...s }: State['spaces'][number]): Schemas['Space'] => ({ ...s, description: query.has('description-format') ? { plain: { representation: 'plain', value: about } } : {} })
const versionInfo = ({ number, authorId, createdAt, message, minor = false }: MockPage['versions'][number]): Schemas['Version'] => ({ number, authorId, createdAt, message, minorEdit: minor })
function page({ state, query }: Any, p: MockPage, version = latest(p.versions)): Schemas['Page'] {
  return {
    id: p.id, status: p.status, title: version.title, spaceId: p.spaceId, parentId: p.parentId, parentType: p.parentId ? 'page' : null,
    position: state.pages.filter((o) => o.spaceId === p.spaceId && o.parentId === p.parentId).indexOf(p), authorId: p.versions[0]!.authorId, ownerId: p.ownerId, createdAt: p.versions[0]!.createdAt,
    version: versionInfo(version), body: shown(query, () => toStorage(version.doc)), _links: { webui: `/pages/${p.id}` },
  }
}
/** After writing a page, its text comes back without asking. */
const withText = (p: Schemas['Page'], doc: Doc): Schemas['Page'] => ({ ...p, body: { storage: { representation: 'storage', value: toStorage(doc) } } })
const document = (state: State, p: MockPage, version = latest(p.versions)): Schemas['PageDocument'] => ({ id: p.id, spaceId: p.spaceId, title: version.title, version: versionInfo(version), document: version.doc, canEdit: p.status === 'current', canCreate: p.status === 'current', canDelete: p.status === 'current', canBringBack: p.status !== 'current', canComment: p.status === 'current', labels: p.labels ?? [], comments: state.comments.filter((c) => c.pageId === p.id && c.kind === 'inline' && !c.parentId && c.resolution !== 'resolved').map((c) => ({ id: c.id, marker: `mark-${c.id}` })), restriction: p.restriction ?? 'none' })
function pages(c: Any, path: string, all: MockPage[]) {
  const status = c.query.has('status') ? values(c.query, 'status') : ['current', 'archived']
  const title = c.query.get('title')
  const found = all.filter((p) => status.includes(p.status) && (title === null || latest(p.versions).title === title))
  const list = sorted(c.query, found, { id: (p) => Number(p.id), 'created-date': (p) => p.versions[0]!.createdAt, 'modified-date': (p) => latest(p.versions).createdAt, title: (p) => latest(p.versions).title })
  return part(c, path, list.map((p) => page(c, p)))
}
function publish(state: State, p: MockPage, title: string, doc: Doc, message = '', minor = false) {
  const taken = state.pages.some((o) => o !== p && o.spaceId === p.spaceId && o.status === 'current' && latest(o.versions).title === title)
  if (taken) throw invalid('title', 'Another page in this space has this title.')
  p.versions.push({ number: latest(p.versions).number + 1, title, doc, authorId: state.user!.id, createdAt: now(), message, minor })
}
function create(state: State, spaceId: string, parentId: string | null, title: string, doc: Doc, status: MockPage['status'] = 'current') {
  const p: MockPage = { id: newId(state), spaceId, parentId, status, ownerId: state.user!.id, versions: [] }
  if (status === 'current' && state.pages.some((o) => o.spaceId === spaceId && o.status === 'current' && latest(o.versions).title === title)) throw invalid('title', 'Another page in this space has this title.')
  p.versions.push({ number: 1, title, doc, authorId: state.user!.id, createdAt: now(), message: '' })
  state.pages.push(p)
  return p
}
/** Puts a page below another one of its space, but never below itself. */
function place(state: State, p: MockPage, parentId: string | null) {
  if (parentId !== null) {
    const parent = pageIn(state, parentId)
    if (parent.spaceId !== p.spaceId) throw invalid('parentId', 'Choose a page in the same space.')
    if (parent === p || above(state, parent).includes(p)) throw invalid('parentId', 'A page can’t be below itself.')
  }
  p.parentId = parentId
}

function file(f: MockFile, number = f.versions.length): Schemas['Attachment'] {
  const v = f.versions[number - 1] ?? fail()
  return {
    id: f.id, status: f.status, title: v.name, createdAt: f.versions[0]!.createdAt, pageId: f.pageId, mediaType: v.type, mediaTypeDescription: v.type, fileId: `${f.id}${number}`, comment: v.comment, fileSize: v.data.length,
    webuiLink: `/pages/${f.pageId}`, downloadLink: `/api/sophidora/1/attachments/${f.id}/download?version=${number}`, version: { number, authorId: v.authorId, createdAt: v.createdAt, message: '', minorEdit: false },
  }
}

/** The page, if it isn't in the trash or the archive. */
function changeable(state: State, id: string | undefined) {
  const p = pageIn(state, id)
  if (p.status !== 'current') throw new ApiError(400, 'The page is in the trash or the archive.')
  return p
}

function relabel(p: MockPage, more: string[] = [], less: string[] = []) {
  const clean = (field: string, names: string[]) => names.map((name) => {
    const label = name.trim().toLowerCase()
    if (!label || /[\s\p{Cc},:]/u.test(label)) throw invalid(field, 'A label has up to 255 characters, without spaces, commas and colons.')
    return label
  })
  const [add, remove] = [clean('add', more), clean('remove', less)]
  const labels = [...new Set([...(p.labels ?? []).filter((l) => !remove.includes(l)), ...add])].sort()
  if (labels.length > 100 && add.length) throw invalid('add', 'A page can have at most 100 labels.')
  return (p.labels = labels)
}
const labelsInUse = (state: State) => [...new Set(state.pages.filter((p) => p.status === 'current').flatMap((p) => p.labels ?? []))].sort()
/** Another number than the server's, but always the same for a name. */
const labelId = (name: string) => String([...name].reduce((n, c) => (n * 31 + c.codePointAt(0)!) % 1e9, 7))
function labelList(c: Any, path: string, names: string[]) {
  const all = !c.query.has('prefix') || values(c.query, 'prefix').includes('global') ? names : []
  return part(c, path, sorted(c.query, all, { name: (l) => l }, 'name').map((name) => ({ id: labelId(name), prefix: 'global' as const, name })))
}
type Remembers = Pick<MockPage, 'properties'>
const propertyIn = (p: Remembers, id: string | undefined) => p.properties?.find((o) => o.id === id) ?? fail()
function propertyList(c: Any, path: string, p: Remembers) {
  const key = c.query.get('key')
  return part(c, path, sorted(c.query, (p.properties ?? []).filter((o) => key === null || o.key === key), { key: (o) => o.key }, 'key'))
}
function addProperty(state: State, p: Remembers, body: Schemas['ContentPropertyCreate']) {
  if (p.properties?.some((o) => o.key === body.key)) throw invalid('key', 'There is a property with this key.')
  const made = { ...body, id: newId(state), version: { number: 1, authorId: state.user!.id, createdAt: now(), message: '', minorEdit: false } }
  ;(p.properties ??= []).push(made)
  return made
}
function changeProperty(state: State, o: Schemas['ContentProperty'], body: Schemas['ContentPropertyUpdate']) {
  if (o.key !== body.key) throw invalid('key', 'The key of a property can’t change.')
  if (body.version.number !== o.version.number + 1) throw conflict()
  return Object.assign(o, { value: body.value, version: { number: body.version.number, authorId: state.user!.id, createdAt: now(), message: body.version.message ?? '', minorEdit: false } })
}
function removeProperty(p: Remembers, id: string | undefined) {
  const gone = propertyIn(p, id)
  p.properties = p.properties!.filter((o) => o !== gone)
}

/** Programs can write att before the number of a file. */
const plain = (id: string | undefined) => id?.replace(/^att/, '')
function onPage(state: State, params: Record<string, string>) {
  const f = fileIn(state, plain(params.attachment))
  return f.pageId === params.id && f.status === 'current' ? f : fail()
}
function files(c: Any, path: string, all: MockFile[]) {
  const [type, name, status] = [c.query.get('mediaType'), c.query.get('filename'), c.query.has('status') ? values(c.query, 'status') : ['current']]
  const found = all.filter((f) => status.includes(f.status)).map((f) => file(f)).filter((f) => (!type || f.mediaType === type) && (!name || f.title === name))
  return part(c, path, sorted(c.query, found, { 'created-date': (f) => f.createdAt, 'modified-date': (f) => f.version.createdAt }), 50)
}
/** The server reads the file before this. */
function addFile(state: State, page: string | undefined, form: FormData | undefined, to?: MockFile) {
  const p = pageIn(state, page)
  const [sent, comment] = [form?.get('file'), form?.get('comment')]
  const data = sent instanceof File ? uploaded.get(sent) : undefined
  if (!(sent instanceof File) || !data) throw invalid('file', 'Choose a file.')
  let f = to ?? state.files.find((o) => o.pageId === p.id && o.status === 'current' && latest(o.versions).name === sent.name)
  if (!f) state.files.push((f = { id: newId(state), pageId: p.id, status: 'current', versions: [] }))
  f.versions.push({ name: to ? latest(to.versions).name : sent.name, type: sent.type || 'application/octet-stream', data, comment: typeof comment === 'string' ? comment : '', authorId: state.user!.id, createdAt: now() })
  return f
}
function restFile(f: MockFile): Schemas['RestContent'] {
  const { id, title, status, comment, mediaType, fileSize, version, webuiLink, downloadLink } = file(f)
  return { id, type: 'attachment', status, title, version: { number: version.number, when: version.createdAt, message: comment, minorEdit: false }, extensions: { mediaType, fileSize, comment }, _links: { webui: webuiLink, download: downloadLink } }
}
const oneFile = (f: MockFile): Schemas['RestContents'] => ({ results: [restFile(f)], start: 0, limit: 1, size: 1, _links: {} })

/** The mock has no smaller copies of pictures. */
function sent(f: MockFile, query: URLSearchParams) {
  const v = f.versions[Number(query.get('version') ?? f.versions.length) - 1] ?? fail()
  const picture = v.type.startsWith('image/')
  if (query.has('size') && !picture) fail()
  return new Response(v.data, { headers: { 'Content-Type': picture ? v.type : 'application/octet-stream', 'Content-Disposition': `${picture ? 'inline' : 'attachment'}; filename*=UTF-8''${encodeURIComponent(v.name)}` } })
}

function footer({ query }: Any, c: MockComment): Schemas['FooterComment'] {
  const v = latest(c.versions)
  return {
    id: c.id, status: 'current', title: '', pageId: c.pageId, ...(c.parentId && { parentCommentId: c.parentId }), body: shown(query, () => v.storage), _links: { webui: `/pages/${c.pageId}?comment=${c.id}` },
    version: { number: c.versions.length, authorId: c.authorId, createdAt: v.createdAt, message: v.message, minorEdit: false },
  }
}
const inline = (context: Any, c: MockComment): Schemas['InlineComment'] => ({ ...footer(context, c), resolutionStatus: c.resolution, properties: { inlineMarkerRef: `mark-${c.parentId ?? c.id}`, inlineOriginalSelection: c.selection } })
function comments<T>(c: Any, kind: MockComment['kind'], show: (c: Any, comment: MockComment) => T, path: string, belongs: (comment: MockComment) => boolean) {
  const states = values(c.query, 'resolution-status')
  const found = c.state.comments.filter((o) => o.kind === kind && belongs(o) && (!states.length || states.includes(o.resolution)))
  return part(c, path, sorted(c.query, found, { 'created-date': (o) => o.versions[0]!.createdAt, 'modified-date': (o) => latest(o.versions).createdAt }).map((o) => show(c, o)))
}
function addComment(state: State, kind: MockComment['kind'], body: Schemas['FooterCommentCreate'], selection = '') {
  if ((body.pageId === undefined) === (body.parentCommentId === undefined)) throw invalid('pageId', 'Send either a page or a comment to reply to.')
  const parent = body.parentCommentId === undefined ? undefined : commentIn(state, kind, body.parentCommentId)
  const comment: MockComment = {
    id: newId(state), kind, pageId: parent?.pageId ?? pageIn(state, body.pageId).id, parentId: parent?.id, authorId: state.user!.id, selection: parent?.selection ?? selection,
    resolution: 'open', versions: [{ storage: written(body.body), createdAt: now(), message: '' }],
  }
  state.comments.push(comment)
  return comment
}
function changeComment(c: MockComment, version: Schemas['VersionWrite'], body?: Schemas['BodyWrite']) {
  if (version.number !== c.versions.length + 1) throw conflict()
  c.versions.push({ storage: body ? written(body) : latest(c.versions).storage, createdAt: now(), message: version.message ?? '' })
  return c
}
function rootOf(state: State, c: MockComment): MockComment {
  const parent = state.comments.find((o) => o.id === c.parentId)
  return parent ? rootOf(state, parent) : c
}
const anyComment = (state: State, id: string | undefined) => state.comments.find((c) => c.id === id) ?? fail()
function ownComment(state: State, c: MockComment): Schemas['Comment'] {
  const v = latest(c.versions)
  const mine = c.authorId === state.user!.id
  return {
    id: c.id, threadId: rootOf(state, c).id, ...(c.parentId && { parentId: c.parentId }), pageId: c.pageId, kind: c.kind, authorId: c.authorId, authorName: state.people.find((o) => o.id === c.authorId)!.name,
    createdAt: c.versions[0]!.createdAt, modifiedAt: v.createdAt, version: c.versions.length, canEdit: mine, canDelete: true,
    document: v.doc ?? { type: 'doc', content: [{ type: 'paragraph', content: [{ type: 'text', text: v.storage.replace(/<[^>]*>/g, '') || ' ' }] }] },
    ...(c.kind === 'inline' && !c.parentId && { selection: c.selection, marker: `mark-${c.id}`, anchored: c.resolution !== 'dangling', resolved: c.resolution === 'resolved' }),
  }
}
const repliesTo = (state: State, id: string) => state.comments.filter((c) => c.id !== id && rootOf(state, c).id === id)
function removeComment(state: State, kind: MockComment['kind'], id: string | undefined) {
  const gone = commentIn(state, kind, id)
  state.comments = state.comments.filter((c) => c !== gone && c.parentId !== gone.id && rootOf(state, c) !== gone)
}
const v2 = '/wiki/api/v2'

export const handlers: Handlers = {
  health: () => ({ status: 'ok' }),
  getSession: ({ state }) => ({ user: state.user, fileLimit: 100 << 20 }),
  signIn: ({ state, body }) => {
    const user = state.people.find((u) => u.email === body.email.toLowerCase())
    if (!user || body.password === 'wrong') throw new ApiError(401, 'The email address or password is wrong.')
    state.user = user
    return { user, fileLimit: 100 << 20 }
  },
  signOut: ({ state }) => {
    state.user = null
    return { url: '' }
  },
  listTokens: ({ state }) => ({ tokens: state.tokens }),
  createToken: ({ state, body }) => {
    const token = { id: newId(state), name: body.name, created: now(), lastUsed: null }
    state.tokens.push(token)
    return { ...token, token: 'sophidora_made-up' }
  },
  deleteToken: ({ state, params }) => {
    if (!state.tokens.some((t) => t.id === params.id)) throw notFound()
    state.tokens = state.tokens.filter((t) => t.id !== params.id)
    return undefined
  },
  getSignIn: () => ({ singleSignOn: false, name: '' }),
  startSingleSignOn: () => fail(),
  finishSingleSignOn: () => fail(),
  signedOut: () => fail(),

  getGidoraStatus: ({ state }) => ({ enabled: state.gidora.enabled, url: state.gidora.url, connected: state.gidora.connected }),
  connectGidora: ({ state, query }) => {
    state.gidora.connected = true
    return Response.redirect(query.get('returnTo') || '/', 302)
  },
  finishGidora: () => fail(),
  disconnectGidora: ({ state }) => void (state.gidora.connected = false) as undefined,
  getGidoraIssues: ({ state, body }) => {
    if (!state.gidora.connected) return { connected: false, issues: {} }
    const issues: Record<string, Schemas['GidoraIssue']> = {}
    for (const key of body.keys) {
      const found = state.gidora.issues.find((i) => i.key === key)
      if (found) issues[key] = found
    }
    return { connected: true, issues }
  },
  searchGidoraIssues: ({ state, body }) => {
    if (!state.gidora.connected) return { connected: false, issues: [], hasMore: false }
    if (body.jql.includes('nothing')) throw invalid('jql', 'Field "nothing" does not exist.')
    const limit = body.limit ?? 20
    return { connected: true, issues: state.gidora.issues.slice(0, limit), hasMore: state.gidora.issues.length > limit }
  },

  getSpaces: (c) => {
    const [ids, keys, type, status] = [values(c.query, 'ids'), values(c.query, 'keys'), c.query.get('type'), c.query.get('status')]
    const found = c.state.spaces.filter((s) => (!ids.length || ids.includes(s.id)) && (!keys.length || keys.some((k) => k.toLowerCase() === s.key.toLowerCase())) && (!type || s.type === type) && (!status || s.status === status))
    return part(c, `${v2}/spaces`, sorted(c.query, found, { id: (s) => Number(s.id), key: (s) => s.key, name: (s) => s.name }, 'id').map((s) => space(c, s)))
  },
  createSpace: (c) => {
    const { state, body } = c
    if (state.spaces.some((s) => s.key.toLowerCase() === body.key.toLowerCase())) throw invalid('key', 'Another space has this key.')
    const id = newId(state)
    const home = create(state, id, null, body.name, { type: 'doc', content: [] })
    const made = {
      id, key: body.key, name: body.name, about: body.description?.value ?? '', homepageId: home.id, type: 'global' as const, status: 'current' as const,
      authorId: state.user!.id, spaceOwnerId: state.user!.id, createdAt: now(), description: {}, _links: { webui: `/spaces/${body.key}` },
    }
    state.spaces.push(made)
    state.permissions[id] = body.createPrivateSpace ? [] : [{ kind: 'everyone', name: '', allows: ['view', 'create', 'edit', 'delete', 'comment'] }]
    return space(c, made)
  },
  getSpace: (c) => space(c, spaceIn(c.state, c.params.id)),
  updateSpace: (c) => {
    const { state, body, params } = c
    const s = spaceIn(state, params.id)
    if (body.homepageId && pageIn(state, body.homepageId).spaceId !== s.id) throw invalid('homepageId', 'Choose a page in this space.')
    const { description, ...rest } = body
    Object.assign(s, rest, description !== undefined && { about: description })
    return space(c, s)
  },
  getAccounts: ({ state, body, origin }) => ({
    results: state.people.filter((u) => body.accountIds.includes(u.id)).map((u) => ({ accountId: u.id, displayName: u.name, publicName: u.name, email: u.email, accountStatus: 'active', accountType: 'atlassian' })),
    _links: { base: origin },
  }),
  getImports: ({ state }) => ({ enabled: true, uploadLimit: 2 ** 31, files: state.exports, run: state.run }),
  startImport: ({ state, body }) => {
    if (!state.exports.some((f) => f.name === body.file)) throw notFound()
    const now = new Date().toISOString()
    state.run = { id: String(state.nextId++), file: body.file, importing: body.importing, state: 'done', stopping: false, pagesDone: 3, pages: 3, report: 'In the export\n        3  pages in "Workshop" (WORK)\n', createdAt: now, finishedAt: now }
  },
  stopImport: () => undefined,
  uploadExport: ({ state, form }) => {
    const file = form?.get('file')
    if (!(file instanceof File) || !file.name.endsWith('.zip')) throw invalid('file', 'It must be the zip file that Confluence made, with a name of up to 200 bytes.')
    state.exports.unshift({ name: file.name, size: file.size, modifiedAt: new Date().toISOString() })
    return { name: file.name }
  },
  deleteExport: ({ state, params }) => {
    if (!state.exports.some((f) => f.name === params.name)) throw notFound()
    state.exports = state.exports.filter((f) => f.name !== params.name)
  },
  getNotifications: (c) => part(c, '/api/sophidora/1/notifications', c.state.notifications.filter((n) => !n.read || c.query.get('unread') !== 'true').map(({ actorId, ...n }) => {
    const page = pageIn(c.state, n.pageId)
    return { ...n, title: latest(page.versions).title, spaceName: spaceIn(c.state, page.spaceId).name, actorName: c.state.people.find((u) => u.id === actorId)!.name }
  })),
  countNotifications: ({ state }) => ({ unread: state.notifications.filter((n) => !n.read).length }),
  readNotifications: ({ state, body }) => {
    if (!body.pageId === !body.through) throw invalid('pageId', 'Send either this or through.')
    for (const n of state.notifications) if (body.pageId ? n.pageId === body.pageId : Number(n.id) <= Number(body.through)) n.read = true
  },
  getNotificationSettings: ({ state }) => state.settings,
  setNotificationSettings: ({ state, body }) => Object.assign(state.settings, body),
  stopEmails: ({ state, params }) => {
    if (params.token !== 'stop') throw notFound()
    state.settings.email = false
  },
  getPageWatch: ({ state, params }) => ({ watching: state.watched.includes(pageIn(state, params.id).id) }),
  setPageWatch: ({ state, params, body }) => watch(state, pageIn(state, params.id).id, body.watching),
  getSpaceWatch: ({ state, params }) => ({ watching: state.watched.includes(spaceIn(state, params.id).id) }),
  setSpaceWatch: ({ state, params, body }) => watch(state, spaceIn(state, params.id).id, body.watching),
  findPages: ({ state, query }) => {
    const text = (query.get('query') ?? '').toLowerCase()
    const all = state.pages.map((p) => ({ p, title: latest(p.versions).title })).filter(({ p, title }) => p.status === 'current' && title.toLowerCase().includes(text))
    return { results: all.slice(0, Number(query.get('limit') ?? 25)).map(({ p, title }) => ({ id: p.id, title, spaceKey: spaceIn(state, p.spaceId).key, spaceName: spaceIn(state, p.spaceId).name })) }
  },
  // Every page that is in the same space, as the mock doesn't read links.
  getLinksHere: (c) => {
    const to = pageIn(c.state, c.params.id)
    const { key, name } = spaceIn(c.state, to.spaceId)
    return part(c, `/api/sophidora/1/pages/${to.id}/links-here`, c.state.pages.filter((p) => p.spaceId === to.spaceId && p.id !== to.id && p.status === 'current').map((p) => ({ id: p.id, title: latest(p.versions).title, spaceKey: key, spaceName: name })))
  },
  findSpaces: ({ state, query }) => {
    const text = (query.get('query') ?? '').toLowerCase()
    return { results: state.spaces.filter((s) => s.name.toLowerCase().includes(text) || s.key.toLowerCase().startsWith(text)).slice(0, Number(query.get('limit') ?? 25)).map(({ id, key, name }) => ({ id, key, name })) }
  },
  findPeople: ({ state, query }) => {
    const text = (query.get('query') ?? '').toLowerCase()
    return { results: state.people.filter((u) => u.name.toLowerCase().includes(text)).slice(0, Number(query.get('limit') ?? 25)).map(({ id, name }) => ({ id, name })) }
  },

  getPageRestrictions: ({ state, params }) => restrictionsOf(state, pageIn(state, params.id)),
  setPageRestrictions: ({ state, params, body }) => {
    const p = pageIn(state, params.id)
    const entries = body.entries.map((e) => {
      const name = (e.kind === 'person' ? state.people : state.groups).find((o) => o.id === e.id)?.name
      if (name === undefined) throw invalid('entries', 'Choose people and groups that exist.')
      return { ...e, name, canEdit: e.canEdit || body.restriction === 'edit' }
    })
    p.restriction = body.restriction
    p.restrictions = entries
    return restrictionsOf(state, p)
  },
  getSpaceRights: ({ state, params }) => {
    spaceIn(state, params.id)
    return { rights: allRights }
  },
  getSpacePermissions: (c) => {
    const s = spaceIn(c.state, c.params.id)
    return part(c, `/api/sophidora/1/spaces/${s.id}/permissions`, c.state.permissions[s.id] ?? [], 50)
  },
  setSpacePermission: ({ state, params, body }) => {
    const s = spaceIn(state, params.id)
    const name = body.kind === 'everyone' ? '' : (body.kind === 'person' ? state.people : state.groups).find((o) => o.id === body.id)?.name
    if (name === undefined) throw invalid('id', 'Choose an active person or a group that exists.')
    const list = (state.permissions[s.id] ??= [])
    const at = list.findIndex((p) => p.kind === body.kind && p.id === body.id)
    const allows = allRights.filter((r) => body.allows.includes(r) || (r === 'view' && body.allows.length > 0))
    list.splice(at < 0 ? list.length : at, at < 0 ? 0 : 1, ...(allows.length ? [{ ...body, name, allows }] : []))
    return undefined
  },
  getGroups: (c) => {
    const text = (c.query.get('query') ?? '').toLowerCase()
    return part(c, '/api/sophidora/1/groups', c.state.groups.filter((g) => g.name.toLowerCase().includes(text)).toSorted((a, b) => a.name.localeCompare(b.name)).map(({ id, name }) => ({ id, name })), 50)
  },
  createGroup: ({ state, body }) => {
    const made = { id: newId(state), name: freeGroupName(state, body.name), members: [] }
    state.groups.push(made)
    return { id: made.id, name: made.name }
  },
  renameGroup: ({ state, params, body }) => {
    const g = groupIn(state, params.id)
    g.name = freeGroupName(state, body.name, g.id)
    return { id: g.id, name: g.name }
  },
  deleteGroup: ({ state, params }) => {
    const gone = groupIn(state, params.id)
    state.groups = state.groups.filter((g) => g !== gone)
    for (const id in state.permissions) state.permissions[id] = state.permissions[id]!.filter((p) => p.kind !== 'group' || p.id !== gone.id)
    return undefined
  },
  getGroupMembers: (c) => {
    const g = groupIn(c.state, c.params.id)
    return part(c, `/api/sophidora/1/groups/${g.id}/members`, c.state.people.filter((u) => g.members.includes(u.id)).map(({ id, name }) => ({ id, name })), 50)
  },
  addGroupMember: ({ state, params }) => {
    const g = groupIn(state, params.id)
    if (!state.people.some((u) => u.id === params.person)) throw invalid('person', 'Choose someone with an active account.')
    if (!g.members.includes(params.person!)) g.members.push(params.person!)
    return undefined
  },
  removeGroupMember: ({ state, params }) => {
    const g = groupIn(state, params.id)
    g.members = g.members.filter((id) => id !== params.person)
    return undefined
  },

  getImportedPeople: (c) => {
    const text = (c.query.get('query') ?? '').toLowerCase()
    return part(c, '/api/sophidora/1/imported-people', c.state.imported.filter((p) => `${p.name} ${p.email}`.toLowerCase().includes(text)), 50)
  },
  matchImportedPeople: ({ state }) => {
    const before = state.imported.length
    state.imported = state.imported.filter((p) => !p.sameEmail)
    return { matched: before - state.imported.length }
  },
  matchImportedPerson: ({ state, params, body }) => {
    const p = state.imported.find((o) => o.id === params.person) ?? fail()
    if (!state.people.some((u) => u.id === body.accountId)) throw invalid('accountId', 'Choose someone with an active account.')
    state.imported = state.imported.filter((o) => o !== p)
    return undefined
  },

  getTree: (c) => {
    const s = spaceIn(c.state, c.params.id)
    const items = childrenOf(c.state, s.id, c.query.get('parentId')).map((p) => ({ id: p.id, title: latest(p.versions).title, hasChildren: childrenOf(c.state, s.id, p.id).length > 0 }))
    return part(c, `/api/sophidora/1/spaces/${s.id}/tree`, items, 100)
  },
  getPages: (c) => {
    const [ids, spaces] = [values(c.query, 'id'), values(c.query, 'space-id')]
    return pages(c, `${v2}/pages`, c.state.pages.filter((p) => (!ids.length || ids.includes(p.id)) && (!spaces.length || spaces.includes(p.spaceId))))
  },
  getSpacePages: (c) => {
    const s = spaceIn(c.state, c.params.id)
    return pages(c, `${v2}/spaces/${s.id}/pages`, c.state.pages.filter((p) => p.spaceId === s.id && (c.query.get('depth') !== 'root' || p.parentId === null)))
  },
  createPageDocument: (c) => {
    const { state, body } = c
    const s = spaceIn(state, body.spaceId)
    if (body.parentId && pageIn(state, body.parentId).spaceId !== s.id) throw invalid('parentId', 'Choose a page in the same space.')
    return page(c, create(state, s.id, body.parentId ?? null, body.title, body.document))
  },
  getTemplates: ({ state, query }) => ({ canChange: true, results: state.templates.filter((o) => o.spaceId === (query.get('spaceId') ?? undefined)).map(({ id, name }) => ({ id, name })) }),
  createTemplate: ({ state, body }) => {
    if (body.spaceId) spaceIn(state, body.spaceId)
    freeTemplateName(state, body.name, body.spaceId)
    const made = { id: newId(state), name: body.name.trim(), version: 1, document: body.document, spaceId: body.spaceId }
    state.templates.push(made)
    return template(made)
  },
  getTemplate: ({ state, params }) => template(templateIn(state, params.id)),
  updateTemplate: ({ state, params, body }) => {
    const o = templateIn(state, params.id)
    if (o.version !== body.basedOn) throw new ApiError(409, 'Someone else changed the template first.')
    freeTemplateName(state, body.name, o.spaceId, o.id)
    return template(Object.assign(o, { name: body.name.trim(), document: body.document, version: o.version + 1 }))
  },
  deleteTemplate: ({ state, params }) => {
    const gone = templateIn(state, params.id)
    state.templates = state.templates.filter((o) => o !== gone)
    return undefined
  },
  createPage: (c) => {
    const { state, body, query } = c
    const s = spaceIn(state, body.spaceId)
    const top = query.get('root-level') === 'true'
    if (top && body.parentId) throw invalid('parentId', 'Leave it out for a page at the top.')
    if (!body.title && body.status !== 'draft') throw invalid('title', 'Give the page a title.')
    const parentId = top ? null : (body.parentId ?? s.homepageId)
    if (parentId && pageIn(state, parentId).spaceId !== s.id) throw invalid('parentId', 'Choose a page in the same space.')
    return withText(page(c, create(state, s.id, parentId, body.title ?? '', fromStorage(written(body.body)), body.status)), fromStorage(written(body.body)))
  },
  getPage: (c) => {
    const p = pageIn(c.state, c.params.id)
    const number = c.query.get('version')
    return page(c, p, number ? versionIn(p, number) : undefined)
  },
  updatePage: (c) => {
    const { state, body, params } = c
    const p = pageIn(state, params.id)
    if (body.id !== p.id) throw invalid('id', 'It must be the page in the address.')
    if (body.spaceId && body.spaceId !== p.spaceId) throw invalid('spaceId', 'A page can’t move to another space here.')
    if (body.version.number !== latest(p.versions).number + 1) throw conflict()
    const doc = fromStorage(written(body.body))
    const before = p.parentId
    if (body.parentId) place(state, p, body.parentId)
    try {
      publish(state, p, body.title, doc, body.version.message ?? '', body.version.minorEdit)
    } catch (error) {
      p.parentId = before
      throw error
    }
    p.status = body.status
    if (body.ownerId) p.ownerId = body.ownerId
    return withText(page(c, p), doc)
  },
  updatePageTitle: (c) => {
    const p = pageIn(c.state, c.params.id)
    publish(c.state, p, c.body.title, latest(p.versions).doc)
    return page(c, p)
  },
  deletePage: ({ state, params, query }) => {
    const p = pageIn(state, params.id)
    if (query.get('purge') !== 'true') {
      takeAway(state, p, 'trashed', false)
      return undefined
    }
    if (p.status !== 'trashed') throw new ApiError(400, 'Only a page in the trash can be deleted for good.')
    state.pages = state.pages.filter((o) => o !== p)
    for (const o of state.pages) if (o.parentId === p.id) o.parentId = p.parentId
    return undefined
  },
  removePage: ({ state, params, body }) => {
    const p = pageIn(state, params.id)
    if (p.status === 'trashed' || p.status === body.to) throw new ApiError(400, 'The page is there already.')
    takeAway(state, p, body.to, !!body.below)
  },
  bringBackPage: (c) => {
    const p = pageIn(c.state, c.params.id)
    if (p.status === 'current') throw new ApiError(400, 'The page isn’t in the trash or the archive.')
    const all = together(c.state, p)
    for (const o of all) o.status = 'current'
    while (p.parentId && c.state.pages.find((o) => o.id === p.parentId)?.status !== 'current') p.parentId = c.state.pages.find((o) => o.id === p.parentId)?.parentId ?? null
    return page(c, p)
  },
  purgeRemovedPages: ({ state, params }) => {
    const p = pageIn(state, params.id)
    if (p.status !== 'trashed') throw new ApiError(400, 'Only a page in the trash can be deleted for good.')
    const all = together(state, p)
    state.pages = state.pages.filter((o) => !all.includes(o))
  },
  getRemovedPages: (c) => {
    const { state, params, query } = c
    spaceIn(state, params.id)
    const wanted = query.get('status') ?? 'trashed'
    const found = state.pages.filter((p) => p.spaceId === params.id && p.status === wanted && !state.pages.some((o) => o.id === p.parentId && o.status === wanted && o.removedAt === p.removedAt))
    return { ...part(c, `/api/sophidora/1/spaces/${params.id}/removed`, found.map((p) => ({ id: p.id, title: latest(p.versions).title, removedAt: p.removedAt ?? now(), removedBy: state.user!.id, below: together(state, p).length - 1 }))), canChange: true }
  },
  getPageChildren: (c) => {
    const p = pageIn(c.state, c.params.id)
    return part(c, `${v2}/pages/${p.id}/direct-children`, childrenOf(c.state, p.spaceId, p.id).map((o, i) => ({ id: o.id, status: o.status, title: latest(o.versions).title, type: 'page' as const, spaceId: o.spaceId, childPosition: i })))
  },
  // The nearest ones, so that asking again for the first of them gives the rest.
  getPageAncestors: ({ state, params, query }) => ({ results: above(state, pageIn(state, params.id)).slice(-Number(query.get('limit') ?? 25)).map((p) => ({ id: p.id, type: 'page' })) }),
  getPageDocument: ({ state, params }) => {
    const p = pageIn(state, params.id)
    return { ...document(state, p), ...(p.draft && { draftSavedAt: p.draft.savedAt }) }
  },
  savePageDocument: ({ state, params, body }) => {
    const p = pageIn(state, params.id)
    if (body.basedOn !== latest(p.versions).number) throw conflict()
    publish(state, p, body.title, body.document, body.message)
    delete p.draft
    return document(state, p)
  },
  changeLabels: ({ state, params, body }) => ({ labels: relabel(changeable(state, params.id), body.add, body.remove) }),
  getLabels: (c) => {
    const [text, spaceId] = [c.query.get('query')?.trim().toLowerCase() ?? '', c.query.get('spaceId')]
    const all = c.state.pages.filter((p) => p.status === 'current' && (!spaceId || p.spaceId === spaceId)).flatMap((p) => p.labels ?? [])
    return part(c, '/api/sophidora/1/labels', [...new Set(all)].sort().filter((name) => name.includes(text)).map((name) => ({ name, pages: all.filter((l) => l === name).length })))
  },
  movePage: ({ state, params, body }) => {
    const p = pageIn(state, params.id)
    const after = body.after === null ? undefined : pageIn(state, body.after)
    if (after && (after === p || after.parentId !== body.parentId || after.spaceId !== p.spaceId)) throw invalid('after', 'Choose a page with the same parent.')
    place(state, p, body.parentId)
    state.pages.splice(state.pages.indexOf(p), 1)
    state.pages.splice(after ? state.pages.indexOf(after) + 1 : 0, 0, p)
    return undefined
  },
  copyPage: (c) => {
    const { state, params, body } = c
    const p = pageIn(state, params.id)
    if (body.parentId && pageIn(state, body.parentId).spaceId !== p.spaceId) throw invalid('parentId', 'Choose a page in the same space.')
    const below = (from: MockPage, to: string) => {
      for (const child of childrenOf(state, from.spaceId, from.id)) {
        if (child.id === to) continue
        const copy = create(state, p.spaceId, to, `${body.title}: ${latest(child.versions).title}`, latest(child.versions).doc)
        copy.labels = child.labels
        below(child, copy.id)
      }
    }
    const made = create(state, p.spaceId, body.parentId, body.title, latest(p.versions).doc)
    made.labels = p.labels
    if (body.withChildren) below(p, made.id)
    return page(c, made)
  },

  getPageVersions: (c) => {
    const p = pageIn(c.state, c.params.id)
    const all = sorted(c.query, p.versions, { 'modified-date': (v) => v.number }, '-modified-date')
    return part(c, `${v2}/pages/${p.id}/versions`, all.map((v) => ({ ...versionInfo(v), page: { id: p.id, title: v.title, body: shown(c.query, () => toStorage(v.doc)) } })))
  },
  getPageVersion: ({ state, params }) => {
    const p = pageIn(state, params.id)
    const v = versionIn(p, params.number!)
    return { ...versionInfo(v), ...(v.number > 1 && { prevVersion: v.number - 1 }), ...(v !== latest(p.versions) && { nextVersion: v.number + 1 }) }
  },
  getVersionDocument: ({ state, params }) => {
    const p = pageIn(state, params.id)
    return document(state, p, versionIn(p, params.number!))
  },
  restoreVersion: ({ state, params }) => {
    const p = pageIn(state, params.id)
    const v = versionIn(p, params.number!)
    if (v === latest(p.versions)) return document(state, p)
    const taken = state.pages.some((o) => o !== p && o.spaceId === p.spaceId && o.status === 'current' && latest(o.versions).title === v.title)
    publish(state, p, taken ? latest(p.versions).title : v.title, v.doc, `Restored version ${v.number}`)
    return document(state, p)
  },
  getDraft: ({ state, params }) => pageIn(state, params.id).draft ?? fail(),
  saveDraft: ({ state, params, body }) => (pageIn(state, params.id).draft = { ...body, savedAt: now() }),
  deleteDraft: ({ state, params }) => {
    delete pageIn(state, params.id).draft
    return undefined
  },

  getPageAttachments: (c) => {
    const p = pageIn(c.state, c.params.id)
    return files(c, `${v2}/pages/${p.id}/attachments`, c.state.files.filter((f) => f.pageId === p.id))
  },
  getAttachment: ({ state, params, query }) => file(fileIn(state, params.id), query.has('version') ? Number(query.get('version')) : undefined),
  deleteAttachment: ({ state, params, query }) => {
    const f = fileIn(state, params.id)
    if (query.get('purge') !== 'true') f.status = 'trashed'
    else if (f.status !== 'trashed') throw new ApiError(400, 'Only a file in the trash can be deleted for good.')
    else state.files = state.files.filter((o) => o !== f)
    return undefined
  },
  uploadAttachment: ({ state, params, form }) => file(addFile(state, params.id, form)),
  getAttachments: (c) => files(c, `${v2}/attachments`, c.state.files.filter((f) => pageIn(c.state, f.pageId).status !== 'trashed')),
  getCompatibleAttachmentVersions: (c) => {
    const f = fileIn(c.state, plain(c.params.id))
    const all = f.versions.map((_, i) => file(f, i + 1)).map(({ version, id, title }) => ({ ...version, attachment: { id, title } }))
    return part(c, `${v2}/attachments/${f.id}/versions`, sorted(c.query, all, { 'modified-date': (v) => v.number }, '-modified-date'))
  },
  getCompatibleAttachmentVersion: ({ state, params }) => {
    const [f, number] = [fileIn(state, plain(params.id)), Number(params.number)]
    return { ...file(f, number).version, ...(number > 1 && { prevVersion: number - 1 }), ...(number < f.versions.length && { nextVersion: number + 1 }) }
  },
  putPageFile: ({ state, params, form }) => oneFile(addFile(state, params.id, form)),
  addPageFile: ({ state, params, form }) => {
    const sent = form?.get('file')
    if (state.files.some((f) => f.pageId === params.id && f.status === 'current' && sent instanceof File && latest(f.versions).name === sent.name)) throw invalid('file', 'The page has a file with this name.')
    return oneFile(addFile(state, params.id, form))
  },
  updatePageFile: ({ state, params, form }) => oneFile(addFile(state, params.id, form, onPage(state, params))),
  describePageFile: ({ state, params, body }) => {
    const f = onPage(state, params)
    if (body.title && body.title !== latest(f.versions).name) throw invalid('title', 'A file can’t get another name here. Add it with the new name.')
    if (![f.versions.length, f.versions.length + 1].includes(body.version.number)) throw conflict()
    if (body.metadata?.mediaType) latest(f.versions).type = body.metadata.mediaType
    if (body.metadata?.comment) latest(f.versions).comment = body.metadata.comment
    return restFile(f)
  },
  downloadPageFile: ({ state, params, query }) => {
    const f = onPage(state, params)
    return new Response(null, { status: 302, headers: { Location: file(f, query.has('version') ? Number(query.get('version')) : undefined).downloadLink } })
  },

  getPageLabels: (c) => labelList(c, `${v2}/pages/${c.params.id}/labels`, pageIn(c.state, c.params.id).labels ?? []),
  getContentLabels: (c) => {
    const ids = values(c.query, 'label-id')
    return labelList(c, `${v2}/labels`, labelsInUse(c.state).filter((name) => !ids.length || ids.includes(labelId(name))))
  },
  getLabelPages: (c) => {
    const name = labelsInUse(c.state).find((l) => labelId(l) === c.params.id) ?? fail()
    const spaces = values(c.query, 'space-id')
    return pages(c, `${v2}/labels/${c.params.id}/pages`, c.state.pages.filter((p) => p.status === 'current' && p.labels?.includes(name) && (!spaces.length || spaces.includes(p.spaceId))))
  },
  addPageLabels: ({ state, params, body }) => {
    const p = changeable(state, params.id)
    const all = Array.isArray(body) ? body : [body]
    if (all.some((l) => l.prefix !== 'global')) throw invalid('prefix', 'Only global labels are supported here.')
    relabel(p, all.map((l) => l.name), [])
    const results = p.labels!.map((name) => ({ id: labelId(name), prefix: 'global', name, label: name }))
    return { results, start: 0, limit: 100, size: results.length, _links: {} }
  },
  removePageLabel: ({ state, params, query }) => void relabel(changeable(state, params.id), [], [query.get('name')!]) as undefined,
  removePageLabelByPath: ({ state, params }) => void relabel(changeable(state, params.id), [], [params.label!]) as undefined,

  getPageProperties: (c) => propertyList(c, `${v2}/pages/${c.params.id}/properties`, pageIn(c.state, c.params.id)),
  createPageProperty: ({ state, params, body }) => addProperty(state, changeable(state, params.id), body),
  getPageProperty: ({ state, params }) => propertyIn(pageIn(state, params.id), params.property),
  updatePageProperty: ({ state, params, body }) => changeProperty(state, propertyIn(changeable(state, params.id), params.property), body),
  deletePageProperty: ({ state, params }) => void removeProperty(changeable(state, params.id), params.property) as undefined,
  getAttachmentProperties: (c) => propertyList(c, `${v2}/attachments/${c.params.id}/properties`, fileIn(c.state, plain(c.params.id))),
  createAttachmentProperty: ({ state, params, body }) => addProperty(state, fileIn(state, plain(params.id)), body),
  getAttachmentProperty: ({ state, params }) => propertyIn(fileIn(state, plain(params.id)), params.property),
  updateAttachmentProperty: ({ state, params, body }) => changeProperty(state, propertyIn(fileIn(state, plain(params.id)), params.property), body),
  deleteAttachmentProperty: ({ state, params }) => void removeProperty(fileIn(state, plain(params.id)), params.property) as undefined,
  getPageDescendants: (c) => {
    const p = pageIn(c.state, c.params.id)
    const found: Schemas['Descendant'][] = []
    let level = [p]
    for (let depth = 1; depth <= Number(c.query.get('depth') ?? 2); depth++) {
      level = level.flatMap((parent) => childrenOf(c.state, p.spaceId, parent.id))
      found.push(...level.map((o, i) => ({ id: o.id, status: o.status, title: latest(o.versions).title, type: 'page' as const, parentId: o.parentId!, depth, childPosition: i })))
    }
    return part(c, `${v2}/pages/${p.id}/descendants`, found)
  },
  // Like our own search, the mock knows no query language here.
  searchContent: (c) => {
    const { state, query } = c
    const cql = query.get('cql')!
    if (cql.includes('nothing')) throw invalid('cql', 'Line 1, column 1: there is no field "nothing".')
    const [limit, start] = [Math.min(Number(query.get('limit') ?? 25), 100), Number(query.get('cursor') ?? query.get('start') ?? 0)]
    const all = state.pages.filter((p) => p.status === 'current')
    const results = all.slice(start, start + limit).map((p): Schemas['RestSearchResult'] => {
      const [v, s] = [latest(p.versions), spaceIn(state, p.spaceId)]
      return {
        content: { id: p.id, type: 'page', status: 'current', title: v.title, space: { key: s.key, name: s.name, type: 'global', status: s.status, _links: { webui: `/spaces/${s.key}` } }, version: { number: v.number, when: v.createdAt, message: v.message, minorEdit: false }, _links: { webui: `/pages/${p.id}` } },
        title: v.title, excerpt: escape(plainText(v.doc.content).trim().slice(0, 240)), url: `/pages/${p.id}`, resultGlobalContainer: { title: s.name, displayUrl: `/spaces/${s.key}` }, breadcrumbs: [], entityType: 'content', iconCssClass: '', lastModified: v.createdAt, friendlyLastModified: v.createdAt.slice(0, 10), score: 0,
      }
    })
    const next = new URLSearchParams(query)
    next.set('cursor', String(start + limit))
    return { results, start, limit, size: results.length, totalSize: all.length, cqlQuery: cql, searchDuration: 0, _links: { base: c.origin, context: '', ...(limit > 0 && start + limit < all.length && { next: `/wiki/rest/api/search?${next}` }) } }
  },
  getCurrentUser: ({ state }) => ({ type: 'known', accountId: state.user!.id, accountType: 'atlassian', email: state.user!.email, publicName: state.user!.name, displayName: state.user!.name, _links: {} }),
  getRestSpaces: (c) => {
    const keys = values(c.query, 'spaceKey').map((k) => k.toLowerCase())
    const all = c.state.spaces.filter((s) => (!keys.length || keys.includes(s.key.toLowerCase())) && (!c.query.has('type') || s.type === c.query.get('type')) && (!c.query.has('status') || s.status === c.query.get('status')))
    const [start, limit] = [Number(c.query.get('start') ?? 0), Number(c.query.get('limit') ?? 25)]
    const results: Schemas['RestSpace'][] = all.slice(start, start + limit).map((s) => ({
      id: Number(s.id), key: s.key, name: s.name, type: s.type, status: s.status,
      description: { plain: { representation: 'plain', value: s.about } },
      _links: { base: c.origin, context: '', self: `${c.origin}/wiki/rest/api/space/${s.key}`, webui: `/spaces/${s.key}` },
    }))
    return { results, start, limit, size: results.length, _links: { base: c.origin, context: '', self: `${c.origin}/wiki/rest/api/space` } }
  },
  createRestSpace: ({ state, body, origin }) => {
    if (!/^[A-Za-z0-9]{1,255}$/.test(body.key)) throw invalid('key', 'Use 1 to 255 letters from A to Z and digits.')
    if (state.spaces.some((s) => s.key.toLowerCase() === body.key.toLowerCase())) throw invalid('key', 'Another space has this key.')
    const id = newId(state)
    const home = create(state, id, null, body.name, { type: 'doc', content: [] })
    const about = body.description?.plain?.value ?? ''
    const made = { id, key: body.key, name: body.name, about, homepageId: home.id, type: 'global' as const, status: 'current' as const, authorId: state.user!.id, spaceOwnerId: state.user!.id, createdAt: now(), description: {}, _links: { webui: `/spaces/${body.key}` } }
    state.spaces.push(made)
    return { id: Number(id), key: made.key, name: made.name, type: made.type, status: made.status, description: { plain: { representation: 'plain', value: about } }, _links: { base: origin, context: '', self: `${origin}/wiki/rest/api/space/${made.key}`, webui: `/spaces/${made.key}` } }
  },
  getRestSpace: ({ state, params, origin }) => {
    const s = state.spaces.find((o) => o.key.toLowerCase() === params.spaceKey?.toLowerCase()) ?? fail()
    return { id: Number(s.id), key: s.key, name: s.name, type: s.type, status: s.status, description: { plain: { representation: 'plain', value: s.about } }, _links: { base: origin, context: '', self: `${origin}/wiki/rest/api/space/${s.key}`, webui: `/spaces/${s.key}` } }
  },
  getRestSpaceContent: (c) => {
    const s = c.state.spaces.find((o) => o.key.toLowerCase() === c.params.spaceKey?.toLowerCase()) ?? fail()
    const [start, limit] = [Number(c.query.get('start') ?? 0), Number(c.query.get('limit') ?? 25)]
    const all = c.state.pages.filter((p) => p.spaceId === s.id && p.status === 'current' && (c.query.get('depth') !== 'root' || p.parentId === null))
    const results: Schemas['RestContent'][] = all.slice(start, start + limit).map((p) => ({
      id: p.id, type: 'page', status: p.status, title: latest(p.versions).title,
      _links: { base: c.origin, context: '', self: `${c.origin}/wiki/rest/api/content/${p.id}`, webui: `/pages/${p.id}` },
    }))
    return { page: { results, start, limit, size: results.length, _links: { base: c.origin, context: '' } }, _links: { base: c.origin, context: '', self: `${c.origin}/wiki/rest/api/space/${s.key}/content` } }
  },
  getRestContents: (c) => {
    const spaceKey = c.query.get('spaceKey')?.toLowerCase()
    const title = c.query.get('title')
    const status = c.query.has('status') ? values(c.query, 'status') : ['current']
    const [start, limit] = [Number(c.query.get('start') ?? 0), Number(c.query.get('limit') ?? 25)]
    const all = c.state.pages.filter((p) => status.includes(p.status) && (!spaceKey || spaceIn(c.state, p.spaceId).key.toLowerCase() === spaceKey) && (title === null || latest(p.versions).title === title))
    const results: Schemas['RestContent'][] = all.slice(start, start + limit).map((p) => {
      const [v, s] = [latest(p.versions), spaceIn(c.state, p.spaceId)]
      return {
        id: p.id, type: 'page', status: p.status, title: v.title,
        space: { id: Number(s.id), key: s.key, name: s.name, type: s.type, status: s.status, _links: { webui: `/spaces/${s.key}` } },
        version: { number: v.number, when: v.createdAt, message: v.message, minorEdit: v.minor ?? false },
        body: { storage: { representation: 'storage', value: toStorage(v.doc) } },
        _links: { base: c.origin, context: '', self: `${c.origin}/wiki/rest/api/content/${p.id}`, webui: `/pages/${p.id}` },
      }
    })
    return { results, start, limit, size: results.length, _links: { base: c.origin, context: '', self: `${c.origin}/wiki/rest/api/content` } }
  },
  createRestContent: ({ state, body, origin }) => {
    if (body.type !== 'page') throw invalid('type', 'Only page content is supported here.')
    const s = state.spaces.find((o) => o.key.toLowerCase() === body.space.key.toLowerCase()) ?? (() => { throw invalid('space', 'There is no such space.') })()
    const parentId = body.ancestors?.length ? body.ancestors[body.ancestors.length - 1]!.id : s.homepageId
    const p = create(state, s.id, parentId, body.title, fromStorage(written(body.body)))
    const v = latest(p.versions)
    return {
      id: p.id, type: 'page', status: p.status, title: v.title,
      space: { id: Number(s.id), key: s.key, name: s.name, type: s.type, status: s.status, _links: { webui: `/spaces/${s.key}` } },
      version: { number: v.number, when: v.createdAt, message: v.message, minorEdit: false },
      body: { storage: { representation: 'storage', value: toStorage(v.doc) } },
      _links: { base: origin, context: '', self: `${origin}/wiki/rest/api/content/${p.id}`, webui: `/pages/${p.id}` },
    }
  },
  getRestContent: ({ state, params, query, origin }) => {
    const p = pageIn(state, params.id)
    const v = query.has('version') ? versionIn(p, query.get('version')!) : latest(p.versions)
    const s = spaceIn(state, p.spaceId)
    return {
      id: p.id, type: 'page', status: p.status, title: v.title,
      space: { id: Number(s.id), key: s.key, name: s.name, type: s.type, status: s.status, _links: { webui: `/spaces/${s.key}` } },
      version: { number: v.number, when: v.createdAt, message: v.message, minorEdit: v.minor ?? false },
      body: { storage: { representation: 'storage', value: toStorage(v.doc) } },
      _links: { base: origin, context: '', self: `${origin}/wiki/rest/api/content/${p.id}`, webui: `/pages/${p.id}` },
    }
  },
  updateRestContent: ({ state, params, body, origin }) => {
    if (body.type !== 'page') throw invalid('type', 'Only page content is supported here.')
    const p = changeable(state, params.id)
    if (body.version.number !== latest(p.versions).number + 1) throw conflict()
    publish(state, p, body.title, fromStorage(written(body.body)), body.version.message ?? '', body.version.minorEdit ?? false)
    const [v, s] = [latest(p.versions), spaceIn(state, p.spaceId)]
    return {
      id: p.id, type: 'page', status: p.status, title: v.title,
      space: { id: Number(s.id), key: s.key, name: s.name, type: s.type, status: s.status, _links: { webui: `/spaces/${s.key}` } },
      version: { number: v.number, when: v.createdAt, message: v.message, minorEdit: v.minor ?? false },
      body: { storage: { representation: 'storage', value: toStorage(v.doc) } },
      _links: { base: origin, context: '', self: `${origin}/wiki/rest/api/content/${p.id}`, webui: `/pages/${p.id}` },
    }
  },
  deleteRestContent: ({ state, params, query }) => {
    const p = pageIn(state, params.id)
    if (query.get('status') === 'trashed') {
      if (p.status !== 'trashed') throw new ApiError(400, 'Only a page in the trash can be deleted for good.')
      state.pages = state.pages.filter((o) => o !== p)
    } else {
      takeAway(state, p, 'trashed', false)
    }
    return undefined
  },
  getRestContentChildren: (c) => {
    const p = pageIn(c.state, c.params.id)
    const [start, limit] = [Number(c.query.get('start') ?? 0), Number(c.query.get('limit') ?? 25)]
    const all = childrenOf(c.state, p.spaceId, p.id)
    const results: Schemas['RestContent'][] = all.slice(start, start + limit).map((o) => ({
      id: o.id, type: 'page', status: o.status, title: latest(o.versions).title,
      _links: { base: c.origin, context: '', self: `${c.origin}/wiki/rest/api/content/${o.id}`, webui: `/pages/${o.id}` },
    }))
    return { results, start, limit, size: results.length, _links: { base: c.origin, context: '', self: `${c.origin}/wiki/rest/api/content/${p.id}/child/page` } }
  },
  getRestContentAttachments: (c) => {
    const p = pageIn(c.state, c.params.id)
    const [start, limit] = [Number(c.query.get('start') ?? 0), Number(c.query.get('limit') ?? 25)]
    const filename = c.query.get('filename')
    const mediaType = c.query.get('mediaType')
    const all = c.state.files.filter((f) => f.pageId === p.id && f.status === 'current' && (!filename || latest(f.versions).name === filename) && (!mediaType || latest(f.versions).type === mediaType))
    const results = all.slice(start, start + limit).map((f) => restFile(f))
    return { results, start, limit, size: results.length, _links: { base: c.origin, context: '' } }
  },
  getRestContentLabels: (c) => {
    const p = pageIn(c.state, c.params.id)
    const [start, limit] = [Number(c.query.get('start') ?? 0), Number(c.query.get('limit') ?? 25)]
    const all = (!c.query.has('prefix') || c.query.get('prefix') === 'global') ? (p.labels ?? []) : []
    const results = all.slice(start, start + limit).map((name) => ({ id: labelId(name), prefix: 'global', name, label: name }))
    return { results, start, limit, size: results.length, _links: { base: c.origin, context: '' } }
  },
  getRestContentHistory: ({ state, params, origin }) => {
    const p = pageIn(state, params.id)
    const first = p.versions[0]!
    const last = latest(p.versions)
    const u = state.people.find((o) => o.id === first.authorId) ?? state.user!
    const createdBy: Schemas['RestUser'] = { type: 'known', accountId: u.id, accountType: 'atlassian', email: u.email, publicName: u.name, displayName: u.name, _links: {} }
    return {
      latest: true, createdBy, createdDate: first.createdAt,
      lastUpdated: { number: last.number, when: last.createdAt, message: last.message, minorEdit: last.minor ?? false },
      _links: { base: origin, context: '', self: `${origin}/wiki/rest/api/content/${p.id}/history` },
    }
  },
  getRestContentVersions: ({ state, params, query, origin }) => {
    const p = pageIn(state, params.id)
    const [start, limit] = [Number(query.get('start') ?? 0), Number(query.get('limit') ?? 25)]
    const all = p.versions.toReversed().map((v): Schemas['RestVersion'] => ({ number: v.number, when: v.createdAt, message: v.message, minorEdit: v.minor ?? false }))
    const results = all.slice(start, start + limit)
    return { results, start, limit, size: results.length, _links: { base: origin, context: '', self: `${origin}/wiki/rest/api/content/${p.id}/version` } }
  },
  getRestContentRestrictions: ({ state, params, query, origin }) => {
    const p = pageIn(state, params.id)
    const [start, limit] = [Number(query.get('start') ?? 0), Number(query.get('limit') ?? 25)]
    const empty = { user: { results: [], start: 0, limit: 25, size: 0 }, group: { results: [], start: 0, limit: 25, size: 0 } }
    const all: Schemas['RestRestriction'][] = [{ operation: 'read', restrictions: empty }, { operation: 'update', restrictions: empty }]
    const results = all.slice(start, start + limit)
    return { results, start, limit, size: results.length, _links: { base: origin, context: '', self: `${origin}/wiki/rest/api/content/${p.id}/restriction` } }
  },
  getRestContentRestrictionsByOperation: ({ state, params, origin }) => {
    const p = pageIn(state, params.id)
    const empty = { user: { results: [], start: 0, limit: 25, size: 0 }, group: { results: [], start: 0, limit: 25, size: 0 } }
    return { read: { operation: 'read', restrictions: empty }, update: { operation: 'update', restrictions: empty }, _links: { base: origin, context: '', self: `${origin}/wiki/rest/api/content/${p.id}/restriction/byOperation` } }
  },
  downloadAttachment: ({ state, params, query }) => sent(fileIn(state, params.id), query),
  getPageFile: ({ state, params, query }) => sent(state.files.find((f) => f.pageId === params.id && f.status === 'current' && latest(f.versions).name === query.get('name')) ?? fail(), query),
  getAttachmentVersions: (c) => {
    const f = fileIn(c.state, c.params.id)
    return part(c, `/api/sophidora/1/attachments/${f.id}/versions`, f.versions.map((_, i) => file(f, i + 1)).reverse(), 50)
  },

  getCommentThreads: (c) => {
    const { state, query } = c
    const p = pageIn(state, c.params.id)
    const only = query.get('comment')
    const root = only && state.comments.find((o) => o.id === only)
    const found = state.comments.filter((o) => o.pageId === p.id && !o.parentId && (!query.has('kind') || o.kind === query.get('kind')) && (!query.has('state') || (o.resolution === 'resolved') === (query.get('state') === 'resolved'))
      && (!only || (root && rootOf(state, root) === o)))
    return part(c, `/api/sophidora/1/pages/${p.id}/comments`, found.toReversed().map((o) => {
      const replies = repliesTo(state, o.id).map((r) => ownComment(state, r))
      return { comment: ownComment(state, o), replies: replies.slice(0, 20), moreReplies: replies.length > 20 }
    }))
  },
  createComment: ({ state, params, body }) => {
    const p = pageIn(state, params.id)
    if (body.parentId !== undefined) commentIn(state, body.kind, body.parentId)
    else if (body.kind === 'inline' && !body.selection) throw invalid('selection', 'Choose the text that the comment is about.')
    const comment: MockComment = { id: newId(state), kind: body.kind, pageId: p.id, parentId: body.parentId, authorId: state.user!.id, selection: body.selection?.text ?? '', resolution: 'open', versions: [{ storage: toStorage(body.document), doc: body.document, createdAt: now(), message: '' }] }
    state.comments.push(comment)
    return ownComment(state, comment)
  },
  updateComment: ({ state, params, body }) => {
    const comment = anyComment(state, params.id)
    if (body.basedOn !== comment.versions.length) throw conflict()
    comment.versions.push({ storage: toStorage(body.document), doc: body.document, createdAt: now(), message: '' })
    return ownComment(state, comment)
  },
  setCommentResolution: ({ state, params, body }) => {
    const comment = anyComment(state, params.id)
    if (body.resolved !== (comment.resolution === 'resolved')) comment.resolution = body.resolved ? 'resolved' : 'reopened'
    return ownComment(state, comment)
  },
  getThreadReplies: ({ state, params, query }) => {
    const all = repliesTo(state, anyComment(state, params.id).id).filter((c) => Number(c.id) > Number(query.get('after') ?? 0))
    const limit = Number(query.get('limit') ?? 100)
    return { results: all.slice(0, limit).map((c) => ownComment(state, c)), more: all.length > limit }
  },
  getPageFooterComments: (c) => comments(c, 'footer', footer, `${v2}/pages/${pageIn(c.state, c.params.id).id}/footer-comments`, (o) => o.pageId === c.params.id && !o.parentId),
  createFooterComment: (c) => footer(c, addComment(c.state, 'footer', c.body)),
  getFooterComment: (c) => footer(c, commentIn(c.state, 'footer', c.params.id)),
  updateFooterComment: (c) => footer(c, changeComment(commentIn(c.state, 'footer', c.params.id), c.body.version, c.body.body)),
  deleteFooterComment: (c) => void removeComment(c.state, 'footer', c.params.id) as undefined,
  getFooterCommentReplies: (c) => comments(c, 'footer', footer, `${v2}/footer-comments/${commentIn(c.state, 'footer', c.params.id).id}/children`, (o) => o.parentId === c.params.id),
  getPageInlineComments: (c) => comments(c, 'inline', inline, `${v2}/pages/${pageIn(c.state, c.params.id).id}/inline-comments`, (o) => o.pageId === c.params.id && !o.parentId),
  createInlineComment: (c) => {
    const selection = c.body.inlineCommentProperties?.textSelection
    if (!c.body.parentCommentId && !selection) throw invalid('inlineCommentProperties', 'Choose the text that the comment is about.')
    return inline(c, addComment(c.state, 'inline', c.body, selection))
  },
  getInlineComment: (c) => inline(c, commentIn(c.state, 'inline', c.params.id)),
  updateInlineComment: (c) => {
    const comment = changeComment(commentIn(c.state, 'inline', c.params.id), c.body.version, c.body.body)
    if (c.body.resolved === true) comment.resolution = 'resolved'
    if (c.body.resolved === false && comment.resolution === 'resolved') comment.resolution = 'reopened'
    return inline(c, comment)
  },
  deleteInlineComment: (c) => void removeComment(c.state, 'inline', c.params.id) as undefined,
  getInlineCommentReplies: (c) => comments(c, 'inline', inline, `${v2}/inline-comments/${commentIn(c.state, 'inline', c.params.id).id}/children`, (o) => o.parentId === c.params.id),

  search: (c) => {
    const { state, query } = c
    const words = query.get('query') ?? ''
    const label = query.get('label')?.trim().toLowerCase()
    const cql = query.get('cql')
    // The mock knows no query language: every query finds all pages, but for this one.
    if (cql?.includes('nothing')) throw invalid('cql', 'Line 1, column 1: there is no field "nothing".')
    if (!words.trim() && !label && !cql) throw invalid('query', 'Say what to look for, or a label.')
    const excerpt = (text: string) => {
      const at = text.toLowerCase().indexOf(words.toLowerCase())
      if (at < 0) return undefined
      return [{ text: text.slice(Math.max(0, at - 60), at), match: false }, { text: text.slice(at, at + words.length), match: true }, { text: text.slice(at + words.length, at + 120), match: false }].filter((o) => o.text)
    }
    const found = state.pages.filter((p) => p.status === 'current' || (p.status === 'archived' && query.get('archived') === 'true')).flatMap((p): Schemas['SearchResult'][] => {
      const v = latest(p.versions)
      const where = { archived: p.status === 'archived', spaceId: p.spaceId, spaceName: spaceIn(state, p.spaceId).name, pageId: p.id, pageTitle: v.title }
      const text = excerpt(plainText(v.doc.content).trim()) ?? excerpt(v.title)
      if (label && !p.labels?.includes(label)) return []
      const files = state.files.filter((f) => !label && f.pageId === p.id && f.status === 'current').map((f) => file(f))
      return [
        ...(text ? [{ ...where, type: 'page' as const, id: p.id, title: v.title, excerpt: text, modifiedAt: v.createdAt, authorId: v.authorId }] : []),
        ...files.flatMap((f) => (excerpt(f.title) ? [{ ...where, type: 'attachment' as const, id: f.id, title: f.title, excerpt: [], modifiedAt: f.version.createdAt, authorId: f.version.authorId }] : [])),
      ]
    })
    const [spaceId, authorId, from, to] = ['spaceId', 'authorId', 'modifiedAfter', 'modifiedBefore'].map((n) => query.get(n))
    return part(c, '/api/sophidora/1/search', found.filter((r) => (!spaceId || r.spaceId === spaceId) && (!authorId || r.authorId === authorId) && (!from || r.modifiedAt.slice(0, 10) >= from) && (!to || r.modifiedAt.slice(0, 10) <= to)))
  },
}

/** The contents of files, which can only be read while waiting. */
export const uploaded = new WeakMap<File, Uint8Array<ArrayBuffer>>()
