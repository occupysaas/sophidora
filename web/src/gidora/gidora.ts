import { ref } from 'vue'
import { api, type Schemas } from '../api/client'

export type GidoraIssue = Schemas['GidoraIssue']
export type GidoraStatus = Schemas['GidoraStatus']

const issueKeyRe = /^[A-Z][A-Z0-9_]*-[1-9][0-9]*$/
const maxBatch = 50

const status = ref<GidoraStatus>()
let statusRequest: Promise<GidoraStatus> | undefined

const disabled: GidoraStatus = { enabled: false, url: '', connected: false }

/** Reactive Gidora status for the current signed-in user. */
export function useGidoraStatus(autoLoad = true) {
  if (autoLoad && !status.value && !statusRequest) void loadGidoraStatus()
  return status
}

/** Loads whether Gidora is configured and connected for the current user. */
export async function loadGidoraStatus(force = false): Promise<GidoraStatus> {
  if (!force && status.value) return status.value
  if (!force && statusRequest) return statusRequest
  const request = api
    .GET('/api/sophidora/1/gidora/status')
    .then(({ data }) => data ?? disabled)
    .catch(() => disabled)
    .then((result) => {
      if (statusRequest === request) statusRequest = undefined
      status.value = result
      return result
    })
  statusRequest = request
  return request
}

/** Clears cached per-tab Gidora state (e.g. on sign-out or disconnect). */
export function resetGidora() {
  status.value = undefined
  statusRequest = undefined
}

/** Extracts a Gidora issue key if `href` points to `<baseUrl>/browse/<KEY>` or `<baseUrl>/issues/<KEY>`. */
export function issueKeyFromUrl(href: string | undefined, baseUrl: string | undefined): string {
  if (!href || !baseUrl) return ''
  try {
    const target = new URL(href)
    const base = new URL(baseUrl.replace(/\/+$/, '') + '/')
    if (target.origin.toLowerCase() !== base.origin.toLowerCase()) return ''
    const prefix = base.pathname.replace(/\/+$/, '')
    if (!target.pathname.startsWith(prefix + '/')) return ''
    const rest = target.pathname.slice(prefix.length).replace(/\/+$/, '')
    const match = /^\/(?:browse|issues)\/([^/]+)$/.exec(rest)
    if (!match) return ''
    const key = decodeURIComponent(match[1]!)
    return issueKeyRe.test(key) ? key : ''
  } catch {
    return ''
  }
}

/** Validates a standalone issue key such as DEMO-12. */
export const isIssueKey = (value: string) => issueKeyRe.test(value)

/** URL that starts the browser OAuth flow against Gidora and returns here. */
export function connectUrl(returnTo?: string): string {
  const dest = returnTo ?? (typeof location !== 'undefined' ? location.pathname + location.search : '/')
  return `/api/sophidora/1/gidora/connect?returnTo=${encodeURIComponent(dest)}`
}

/** Disconnects the current user from Gidora and revokes their grant. */
export async function disconnectGidora(): Promise<boolean> {
  try {
    const { response } = await api.DELETE('/api/sophidora/1/gidora/connection')
    if (!response.ok) return false
    if (status.value) status.value = { ...status.value, connected: false }
    return true
  } catch {
    return false
  }
}

/** Maps a Jira/Gidora statusCategory key to a Sophidora status badge modifier. */
export function statusClass(category: string | undefined): string {
  switch (category) {
    case 'done':
      return 'page-status-green'
    case 'indeterminate':
      return 'page-status-blue'
    default:
      return ''
  }
}

export interface IssueLookup {
  connected: boolean
  issue?: GidoraIssue
  failed?: boolean
}

interface PendingLookup {
  key: string
  resolve: (result: IssueLookup) => void
}

let queue: PendingLookup[] = []
let scheduled = false

/** Batches issue lookups requested in the same tick into one POST /api/sophidora/1/gidora/issues call per 50 keys. */
export function fetchGidoraIssue(key: string): Promise<IssueLookup> {
  return new Promise((resolve) => {
    queue.push({ key, resolve })
    if (!scheduled) {
      scheduled = true
      queueMicrotask(flushBatch)
    }
  })
}

async function flushBatch() {
  const batch = queue
  queue = []
  scheduled = false
  const uniqueKeys = [...new Set(batch.map((item) => item.key))]
  for (let i = 0; i < uniqueKeys.length; i += maxBatch) {
    const chunk = uniqueKeys.slice(i, i + maxBatch)
    const waiting = batch.filter((item) => chunk.includes(item.key))
    try {
      const { data } = await api.POST('/api/sophidora/1/gidora/issues', { body: { keys: chunk } })
      if (!data) {
        for (const item of waiting) item.resolve({ connected: true, failed: true })
        continue
      }
      if (!data.connected) {
        if (status.value) status.value = { ...status.value, connected: false }
        for (const item of waiting) item.resolve({ connected: false })
        continue
      }
      for (const item of waiting) item.resolve({ connected: true, issue: data.issues[item.key] })
    } catch {
      for (const item of waiting) item.resolve({ connected: true, failed: true })
    }
  }
}

export type SearchOutcome =
  | { state: 'done'; connected: boolean; issues: GidoraIssue[]; hasMore: boolean }
  | { state: 'invalid'; message: string }
  | { state: 'failed' }

/** Runs a JQL search as the current signed-in user. */
export async function searchGidora(jql: string, limit = 20): Promise<SearchOutcome> {
  const clamped = Math.min(50, Math.max(1, Math.round(limit) || 20))
  try {
    const { data, error, response } = await api.POST('/api/sophidora/1/gidora/search', { body: { jql, limit: clamped } })
    if (data) {
      if (!data.connected && status.value) status.value = { ...status.value, connected: false }
      return { state: 'done', connected: data.connected, issues: data.issues, hasMore: data.hasMore }
    }
    if (response.status === 400) {
      const message = error?.error.fields?.jql || error?.error.message || ''
      return { state: 'invalid', message }
    }
    return { state: 'failed' }
  } catch {
    return { state: 'failed' }
  }
}
