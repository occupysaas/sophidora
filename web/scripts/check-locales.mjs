// Every language has every message, with the same {places}. Every message that
// the source names exists, and every message is used.
import { readdirSync, readFileSync } from 'node:fs'
import { join } from 'node:path'

const root = join(import.meta.dirname, '..')
const read = (code) => JSON.parse(readFileSync(join(root, `src/locales/${code}.json`), 'utf8'))
const english = read('en')
const places = (text) => [...text.matchAll(/\{\w+\}/g)].map(([p]) => p).sort().join()
const problems = []
for (const { code } of read('languages')) {
  const messages = read(code)
  for (const key of Object.keys(english)) {
    if (!messages[key]?.trim()) problems.push(`${code}: ${key} is missing`)
    else if (places(messages[key]) !== places(english[key])) problems.push(`${code}: ${key} has other places than English`)
  }
  for (const key of Object.keys(messages)) if (!(key in english)) problems.push(`${code}: ${key} isn't in English`)
}
const files = (folder, kind) => readdirSync(join(root, folder), { recursive: true }).filter((f) => kind.test(f)).map((f) => readFileSync(join(root, folder, f), 'utf8'))
const source = [...files('src', /\.(vue|ts)$/), ...files('../internal', /(?<!_test)\.go$/), ...files('../cmd', /(?<!_test)\.go$/)].join('\n')
// `signIn.${problem}` can be any message that starts with signIn.
const starts = [...source.matchAll(/`([a-zA-Z]+\.)\$\{/g)].map(([, s]) => s)
for (const key of Object.keys(english)) {
  if (!source.includes(`'${key}'`) && !source.includes(`"${key}"`) && !starts.some((s) => key.startsWith(s))) problems.push(`${key} is never used`)
}
for (const [, key] of source.matchAll(/\bt\('([\w.]+)'/g)) if (!(key in english)) problems.push(`${key} is used but doesn't exist`)
if (problems.length > 0) {
  console.error(problems.join('\n'))
  process.exit(1)
}
console.log(`${Object.keys(english).length} messages are in every language.`)
