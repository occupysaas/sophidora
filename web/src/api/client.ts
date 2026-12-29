import createClient from 'openapi-fetch'
import type { components, paths } from './schema'

/** The shapes in the API contract, for example Schemas['Page']. */
export type Schemas = components['schemas']
export type User = Schemas['User']

/** Calls the API. Paths, parameters and results are typed by api/openapi.json. An
 * operation with `x-planned` there only exists in the mock server (`npm run dev:mock`).
 * It rejects if the server can't be reached. */
export const api = createClient<paths>({
  baseUrl: globalThis.location?.origin,
  // Looked up at each call, so that tests can replace it.
  fetch: (request) => globalThis.fetch(request),
  querySerializer: { array: { style: 'form', explode: false } },
})

let refused: () => void = () => {}
/** Calls back when the server refuses a request because nobody is signed in. */
export const onRefused = (then: () => void) => (refused = then)
api.use({
  onResponse({ response, schemaPath }) {
    // There it means a wrong password.
    if (response.status === 401 && schemaPath !== '/api/sophidora/1/session') refused()
  },
})
