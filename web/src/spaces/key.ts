export const validKey = (key: string) => /^[A-Za-z0-9]{1,255}$/.test(key)

/** A key for a new space: the first letters of several words, or one word.
 * Empty if the name has no letters from A to Z and no digits. */
export function suggestKey(name: string) {
  const words = name.normalize('NFD').replace(/[\p{M}'’]/gu, '').toUpperCase().match(/[A-Z0-9]+/g) ?? []
  return (words.length > 1 ? words.map((w) => w[0]).join('') : (words[0] ?? '')).slice(0, 10)
}
