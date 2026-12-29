/** Sophidora's own API. The contract is api/openapi.json. */
const base = '/api/sophidora/1'

export interface User {
  id: string
  email: string
  name: string
  administrator: boolean
}

export interface Reply<T> {
  /** 0 if the server couldn't be reached. */
  status: number
  ok: boolean
  data?: T
}

let refused: () => void = () => {}
/** Calls back when the server refuses a request because nobody is signed in. */
export const onRefused = (then: () => void) => (refused = then)

export async function call<T>(method: 'GET' | 'POST' | 'PUT' | 'DELETE', path: string, body?: unknown): Promise<Reply<T>> {
  try {
    const response = await fetch(base + path, {
      method,
      headers: body === undefined ? undefined : { 'Content-Type': 'application/json' },
      body: body === undefined ? undefined : JSON.stringify(body),
    })
    if (response.status === 401 && path !== '/session') refused()
    const data = response.ok && response.status !== 204 ? ((await response.json()) as T) : undefined
    return { status: response.status, ok: response.ok, data }
  } catch {
    return { status: 0, ok: false }
  }
}
