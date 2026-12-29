import { afterEach, describe, expect, it, vi } from 'vitest'
import { connectUrl, fetchGidoraIssue, isIssueKey, issueKeyFromUrl, loadGidoraStatus, resetGidora, searchGidora, statusClass } from './gidora'

const originalFetch = globalThis.fetch

afterEach(() => {
  globalThis.fetch = originalFetch
  resetGidora()
})

describe('issueKeyFromUrl', () => {
  const base = 'https://tracker.example.org'

  it('matches /browse/<KEY> and /issues/<KEY> on the configured Gidora host', () => {
    expect(issueKeyFromUrl('https://tracker.example.org/browse/BIKE-12', base)).toBe('BIKE-12')
    expect(issueKeyFromUrl('https://tracker.example.org/issues/DEV_2-99/', base)).toBe('DEV_2-99')
    expect(issueKeyFromUrl('https://TRACKER.EXAMPLE.ORG/browse/BIKE-1?focused=1#comment', base + '/')).toBe('BIKE-1')
  })

  it('supports Gidora hosted under a path prefix', () => {
    expect(issueKeyFromUrl('https://example.org/gidora/browse/OPS-4', 'https://example.org/gidora')).toBe('OPS-4')
    expect(issueKeyFromUrl('https://example.org/other/browse/OPS-4', 'https://example.org/gidora')).toBe('')
  })

  it('rejects other hosts, subpaths, and invalid keys', () => {
    expect(issueKeyFromUrl('https://evil.example.org/browse/BIKE-1', base)).toBe('')
    expect(issueKeyFromUrl('https://tracker.example.org/browse/BIKE-1/attachments', base)).toBe('')
    expect(issueKeyFromUrl('https://tracker.example.org/browse/bike-1', base)).toBe('')
    expect(issueKeyFromUrl('https://tracker.example.org/browse/BIKE-0', base)).toBe('')
    expect(issueKeyFromUrl('not-a-url', base)).toBe('')
    expect(issueKeyFromUrl('https://tracker.example.org/browse/BIKE-1', '')).toBe('')
  })
})

describe('helpers', () => {
  it('validates keys and maps status categories', () => {
    expect(isIssueKey('BIKE-1')).toBe(true)
    expect(isIssueKey('bad-1')).toBe(false)
    expect(statusClass('done')).toBe('page-status-green')
    expect(statusClass('indeterminate')).toBe('page-status-blue')
    expect(statusClass('new')).toBe('')
    expect(connectUrl('/pages/42?tab=1')).toBe('/api/sophidora/1/gidora/connect?returnTo=%2Fpages%2F42%3Ftab%3D1')
  })
})

describe('batched issue lookup and JQL search', () => {
  it('batches keys requested in the same tick into a single POST', async () => {
    const fetchMock = vi.fn(async (input: RequestInfo | URL) => {
      const req = input as Request
      const body = await req.json() as { keys: string[] }
      expect(body.keys).toEqual(['BIKE-1', 'BIKE-2'])
      return new Response(JSON.stringify({
        connected: true,
        issues: {
          'BIKE-1': { key: 'BIKE-1', summary: 'Fix brakes', status: 'Done', statusCategory: 'done', issueType: 'Task', assignee: 'Ada', url: 'https://tracker.example.org/browse/BIKE-1' },
        },
      }), { status: 200, headers: { 'Content-Type': 'application/json' } })
    })
    globalThis.fetch = fetchMock as typeof fetch

    const [a, b, c] = await Promise.all([fetchGidoraIssue('BIKE-1'), fetchGidoraIssue('BIKE-2'), fetchGidoraIssue('BIKE-1')])
    expect(fetchMock).toHaveBeenCalledTimes(1)
    expect(a.issue?.summary).toBe('Fix brakes')
    expect(c.issue?.key).toBe('BIKE-1')
    expect(b).toEqual({ connected: true, issue: undefined })
  })

  it('caches status and reports structured JQL validation errors', async () => {
    const fetchMock = vi.fn(async (input: RequestInfo | URL) => {
      const req = input as Request
      if (req.url.endsWith('/gidora/status')) {
        return new Response(JSON.stringify({ enabled: true, url: 'https://tracker.example.org', connected: true }), { status: 200, headers: { 'Content-Type': 'application/json' } })
      }
      return new Response(JSON.stringify({ error: { message: 'Invalid', fields: { jql: 'Unknown field "foo".' } } }), { status: 400, headers: { 'Content-Type': 'application/json' } })
    })
    globalThis.fetch = fetchMock as typeof fetch

    const [s1, s2] = await Promise.all([loadGidoraStatus(), loadGidoraStatus()])
    expect(s1).toEqual({ enabled: true, url: 'https://tracker.example.org', connected: true })
    expect(s2).toEqual(s1)
    expect(fetchMock).toHaveBeenCalledTimes(1)

    const outcome = await searchGidora('foo = 1', 10)
    expect(outcome).toEqual({ state: 'invalid', message: 'Unknown field "foo".' })
  })
})
