// @ts-expect-error the project has no Node types: only the style tests read files
import { readdirSync, readFileSync } from 'node:fs'

// The style sheets as written (a CSS import in a test is empty).
// Under jsdom the test's URL is the dev server's (/src/styles/…): the
// folder is that path under the project, where the tests run from.
const cwd = (globalThis as unknown as { process: { cwd(): string } }).process.cwd()
const dir = cwd + decodeURIComponent(new URL('.', import.meta.url).pathname)
export const sheets: { file: string; css: string }[] = (readdirSync(dir) as string[])
  .filter((f) => f.endsWith('.css'))
  .map((f) => ({ file: f, css: (readFileSync(`${dir}/${f}`, 'utf8') as string).replace(/\/\*[\s\S]*?\*\//g, '') }))

export const sheet = (file: string): string => sheets.find((s) => s.file === file)!.css

export interface Rule {
  selector: string
  /** The at-rules it is inside, outermost first. */
  within: string[]
  /** Its declarations as written. */
  body: string
}

/** Every rule of a sheet with the at-rules it is inside. */
export function rules(css: string): Rule[] {
  const out: Rule[] = []
  const stack: { head: string; rule?: Rule }[] = []
  let text = ''
  for (const ch of css) {
    if (ch === '{') {
      const head = text.trim()
      const rule = head.startsWith('@') ? undefined : { selector: head, within: stack.map((s) => s.head), body: '' }
      if (rule) out.push(rule)
      stack.push({ head, rule })
      text = ''
    } else if (ch === '}') {
      const top = stack.pop()
      if (top?.rule) top.rule.body = text.trim()
      text = ''
    } else if (ch === ';' && stack.length === 0) {
      text = ''
    } else text += ch
  }
  return out
}
