// @ts-expect-error the project has no Node types: only this test reads files
import { readdirSync, readFileSync } from 'node:fs'
import { describe, expect, it } from 'vitest'

// The style sheets as written (a CSS import in a test is empty).
// Under jsdom the test's URL is the dev server's (/src/styles/…): the
// folder is that path under the project, where the tests run from.
const cwd = (globalThis as unknown as { process: { cwd(): string } }).process.cwd()
const dir = cwd + decodeURIComponent(new URL('.', import.meta.url).pathname)
const sheets = (readdirSync(dir) as string[])
  .filter((f) => f.endsWith('.css'))
  .map((f) => ({ file: f, css: (readFileSync(`${dir}/${f}`, 'utf8') as string).replace(/\/\*[\s\S]*?\*\//g, '') }))

/** Every rule's selector with the at-rules it is inside. */
function rules(css: string): { selector: string; within: string[] }[] {
  const out: { selector: string; within: string[] }[] = []
  const stack: string[] = []
  let text = ''
  for (const ch of css) {
    if (ch === '{') {
      const head = text.trim()
      if (!head.startsWith('@')) out.push({ selector: head, within: [...stack] })
      stack.push(head)
      text = ''
    } else if (ch === '}') {
      stack.pop()
      text = ''
    } else if (ch === ';' && stack.length === 0) {
      text = ''
    } else text += ch
  }
  return out
}

describe('touch screens (issue #202)', () => {
  it('apply :hover only where the pointer can hover, or a touched row stays highlighted', () => {
    const stray = sheets.flatMap(({ file, css }) =>
      rules(css)
        .filter((r) => r.selector.includes(':hover') && !r.within.some((w) => /@media[^{]*\(hover:\s*hover\)/.test(w)))
        .map((r) => `${file}: ${r.selector}`),
    )
    expect(stray).toEqual([])
  })
  it('show no scrollbar on a phone', () => {
    const phone = rules(sheets.find((s) => s.file === 'phone.css')!.css).filter((r) => r.within.some((w) => w.includes('max-width: 760px')))
    expect(phone.some((r) => r.selector === '*')).toBe(true)
    expect(phone.some((r) => r.selector === '*::-webkit-scrollbar')).toBe(true)
  })
})
