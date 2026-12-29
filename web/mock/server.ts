import Ajv from 'ajv/dist/2020.js'
import addFormats from 'ajv-formats'
import contract from '../../api/openapi.json' with { type: 'json' }
import { operationList, type Operation, type OperationId, type Parameter } from './contract.ts'
import { seed } from './data.ts'
import { ApiError } from './errors.ts'
import { handlers, uploaded, type Context } from './handlers.ts'

export const ajv = new Ajv({ strict: false, allErrors: true })
addFormats(ajv)
ajv.addSchema(contract, 'contract')
export const pointer = (...parts: string[]) => 'contract#' + parts.map((p) => '/' + encodeURIComponent(p.replaceAll('~', '~0').replaceAll('/', '~1'))).join('')

const json = (status: number, body: unknown, headers: Record<string, string> = {}) => new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json', ...headers } })
const failure = (status: number, message: string, fields?: Record<string, string>) => json(status, { error: { message, ...(fields && { fields }) } })
const forms = new Set<OperationId>(['uploadAttachment', 'uploadExport', 'putPageFile', 'addPageFile', 'updatePageFile'])
const open = new Set<OperationId>(['health', 'getSession', 'signIn', 'signOut', 'getSignIn', 'startSingleSignOn', 'finishSingleSignOn', 'signedOut'])

/** What the contract says about a request, checked before any handler runs. */
function check(operation: Operation, query: URLSearchParams, params: Record<string, string>, body: unknown) {
  const fields: Record<string, string> = {}
  const index = (p: Parameter) => operation.parameters.indexOf(p)
  // Like the server, so that nobody relies on something that would be ignored.
  for (const name of query.keys()) if (!operation.parameters.some((p) => p.in === 'query' && p.name === name)) fields[name] = 'It isn’t supported here.'
  for (const p of operation.parameters) {
    const sent = p.in === 'path' ? params[p.name] : query.get(p.name)
    if (sent === null || sent === undefined) {
      if (p.required) fields[p.name] = 'It is missing.'
      continue
    }
    const { type } = p.schema as { type?: string }
    const value = type === 'array' ? query.getAll(p.name).flatMap((v) => v.split(',')) : type === 'integer' ? (/^-?\d+$/.test(sent) ? Number(sent) : sent) : type === 'boolean' ? ({ true: true, false: false } as Record<string, boolean>)[sent] : sent
    if (!ajv.validate({ $ref: pointer('paths', operation.path, operation.method.toLowerCase(), 'parameters', String(index(p)), 'schema') }, value)) fields[p.name] = `It ${ajv.errors![0]!.message}.`
  }
  if (body !== undefined && !ajv.validate({ $ref: pointer('paths', operation.path, operation.method.toLowerCase(), 'requestBody', 'content', 'application/json', 'schema') }, body)) {
    for (const e of ajv.errors!) fields[e.instancePath.split('/')[1] ?? String(e.params.missingProperty ?? 'body')] = `It ${e.message}.`
  }
  if (Object.keys(fields).length > 0) throw new ApiError(400, 'Some fields need another value.', fields)
}

/** A mock of the whole API contract, with its own copy of the made-up data. */
export function createMockServer() {
  const state = seed()
  // Version 1 of Confluence's API has errors of its own.
  return async function handle(request: Request): Promise<Response> {
    const response = await answer(request)
    if (response.status < 400 || !new URL(request.url).pathname.startsWith('/wiki/rest/')) return response
    const { error } = await response.json() as { error: { message: string; fields?: Record<string, string> } }
    return json(response.status, { statusCode: response.status, message: [error.message, ...Object.entries(error.fields ?? {}).map(([name, text]) => `${name}: ${text}`)].join(' '), data: error.fields ?? null })
  }
  async function answer(request: Request): Promise<Response> {
    const url = new URL(request.url)
    const matching = operationList.filter((o) => o.pattern.test(url.pathname))
    const operation = matching.find((o) => o.method === request.method)
    if (!operation) return matching.length > 0 ? failure(405, 'This method is not allowed here.') : failure(404, 'There is nothing at this address.')
    if (!state.user && !open.has(operation.id)) return failure(401, 'Sign in, or send an API token that works.')
    const found = operation.pattern.exec(url.pathname)!.slice(1).map(decodeURIComponent)
    const params = Object.fromEntries(operation.names.map((name, i) => [name, found[i]!]))
    try {
      let body: unknown
      let form: FormData | undefined
      if (forms.has(operation.id)) {
        form = await request.formData().catch(() => undefined)
        const file = form?.get('file')
        if (file instanceof File) uploaded.set(file, new Uint8Array(await file.arrayBuffer()))
      } else if (request.method === 'POST' || request.method === 'PUT') {
        const text = await request.text()
        try {
          body = text ? JSON.parse(text) : undefined
        } catch {
          return failure(400, 'The request body is not valid JSON for this operation.')
        }
        const wanted = (contract.paths as unknown as Record<string, Record<string, { requestBody?: unknown }>>)[operation.path]![operation.method.toLowerCase()]!.requestBody
        if (wanted && body === undefined) return failure(400, 'The request body is not valid JSON for this operation.')
        if (!wanted) body = undefined
      }
      check(operation, url.searchParams, params, body)
      const handler = handlers[operation.id] as (c: Context<OperationId>) => unknown
      const reply = handler({ state, params, query: url.searchParams, body, form, origin: url.origin } as Context<OperationId>)
      if (reply instanceof Response) return reply
      if (operation.status === 204) return new Response(null, { status: 204 })
      const next = (reply as { _links?: { next?: string } })._links?.next
      return json(operation.status, reply, next ? { Link: `<${next}>; rel="next"` } : {})
    } catch (error) {
      if (error instanceof ApiError) return failure(error.status, error.message, error.fields)
      throw error
    }
  }
}
