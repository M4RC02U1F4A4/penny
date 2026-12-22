import type { ReactNode } from 'react'
import { useQuery } from '@tanstack/react-query'
import { Link } from 'react-router'
import { ArrowLeft } from 'lucide-react'
import { API, ApiError, get } from '../api/client'
import { LoadError } from '../components/LoadError'
import { ui } from '../i18n'
import { Page } from './panels'
import '../styles/apidocs.css'

/* The reference of the API, read from the server's own OpenAPI document: it
   cannot drift from what the server does. */

interface Param {
  name: string
  in: string
  required?: boolean
  description?: string
  schema?: { type?: string | string[]; enum?: unknown[]; format?: string }
  $ref?: string
}

interface Operation {
  tags?: string[]
  summary?: string
  description?: string
  parameters?: Param[]
  requestBody?: { content?: Record<string, { example?: unknown; schema?: { $ref?: string } }> }
  responses?: Record<string, { description?: string; $ref?: string }>
}

interface Doc {
  info: { title: string; description?: string }
  paths: Record<string, Record<string, Operation | Param[]>>
  components: { parameters?: Record<string, Param> }
}

const METHODS = ['get', 'post', 'patch', 'delete']

export interface Entry {
  method: string
  path: string
  op: Operation
  params: Param[]
}

/** Every operation of the document, grouped by its first tag, in order. */
export function operations(doc: Doc): Map<string, Entry[]> {
  const groups = new Map<string, Entry[]>()
  const resolve = (p: Param) => (p.$ref ? doc.components?.parameters?.[p.$ref.split('/').pop()!] ?? p : p)
  for (const [path, item] of Object.entries(doc.paths)) {
    const shared = ((item.parameters as Param[] | undefined) ?? []).map(resolve)
    for (const method of METHODS) {
      const op = item[method] as Operation | undefined
      if (!op) continue
      const tag = op.tags?.[0] ?? 'other'
      const params = [...shared, ...(op.parameters ?? []).map(resolve)]
      if (!groups.has(tag)) groups.set(tag, [])
      groups.get(tag)!.push({ method, path, op, params })
    }
  }
  return groups
}

function typeOf(p: Param): string {
  const t = p.schema?.type
  const base = Array.isArray(t) ? t.filter((x) => x !== 'null').join(' | ') : (t ?? '')
  if (p.schema?.enum) return p.schema.enum.join(' | ')
  return p.schema?.format ? `${base} (${p.schema.format})` : base
}

/** The server's OpenAPI document; a problem in its place is an error the
 * page shows, not a document (issue #217). */
async function readDoc(): Promise<Doc> {
  const doc = await get<Doc | undefined>('/openapi.json')
  if (!doc || typeof doc.paths !== 'object' || doc.paths === null) throw new ApiError(0, 'internal', 'not an OpenAPI document')
  return doc
}

/** The document's `code` and **bold**. */
function inline(text: string): ReactNode[] {
  return text.split(/(`[^`]+`|\*\*[^*]+\*\*)/).map((part, i) =>
    part.startsWith('`') && part.length > 1 ? <code key={i}>{part.slice(1, -1)}</code> : part.startsWith('**') && part.length > 4 ? <b key={i}>{part.slice(2, -2)}</b> : part,
  )
}

/** The little Markdown the document uses: paragraphs and lists, their lines
 * joined again as the source wraps them. */
export function Markdown({ text }: { text: string }) {
  const blocks: { item: boolean; text: string }[] = []
  let open = false
  for (const line of text.split('\n')) {
    const item = /^\s*- /.test(line)
    if (!line.trim()) open = false
    else if (open && !item) blocks[blocks.length - 1]!.text += ` ${line.trim()}`
    else {
      blocks.push({ item, text: line.trim().replace(/^- /, '') })
      open = true
    }
  }
  return blocks.map((b, i) => (
    <p key={i} className={b.item ? 'docs-li' : undefined}>
      {inline(b.text)}
    </p>
  ))
}

export function ApiDocsPage() {
  const query = useQuery({ queryKey: ['openapi'], queryFn: readDoc, staleTime: Infinity })
  const doc = query.data
  const groups = doc ? operations(doc) : new Map<string, Entry[]>()
  return (
    <Page
      title={ui.apiDocs.title}
      phone={{ title: ui.apiDocs.short, back: '/impostazioni' }}
      actions={
        <Link to="/impostazioni" className="btn">
          <ArrowLeft />
          {ui.settings.title}
        </Link>
      }
    >
      <div className="docs">
        <nav className="docs-nav">
          {[...groups.keys()].map((tag) => (
            <a key={tag} href={`#tag-${tag}`}>
              {tag}
            </a>
          ))}
          <a href={API + '/openapi.json'} className="faint">
            openapi.json
          </a>
        </nav>
        <div className="docs-main">
          {query.isError && <LoadError error={query.error} className="card" />}
          {doc?.info.description && (
            <div className="card docs-intro">
              <Markdown text={doc.info.description} />
              <p className="muted">{ui.apiDocs.base(API)}</p>
            </div>
          )}
          {[...groups.entries()].map(([tag, entries]) => (
            <section key={tag} id={`tag-${tag}`}>
              <h2 className="docs-tag">{tag}</h2>
              {entries.map((e) => {
                const body = e.op.requestBody?.content?.['application/json']
                return (
                  <article key={e.method + e.path} className="card docs-op">
                    <header>
                      <span className={`method ${e.method}`}>{e.method.toUpperCase()}</span>
                      <code>{e.path}</code>
                    </header>
                    {e.op.summary && <p>{inline(e.op.summary)}</p>}
                    {e.op.description && <div className="muted"><Markdown text={e.op.description} /></div>}
                    {e.params.length > 0 && (
                      <table className="docs-params">
                        <tbody>
                          {e.params.map((p) => (
                            <tr key={p.in + p.name}>
                              <td>
                                <code>{p.name}</code>
                                {p.required && <span className="req">*</span>}
                              </td>
                              <td className="faint">{p.in}</td>
                              <td className="faint">{typeOf(p)}</td>
                              <td className="muted">{p.description && inline(p.description)}</td>
                            </tr>
                          ))}
                        </tbody>
                      </table>
                    )}
                    {body?.example !== undefined && (
                      <details>
                        <summary>{ui.apiDocs.example}</summary>
                        <pre>{JSON.stringify(body.example, null, 2)}</pre>
                      </details>
                    )}
                    <div className="docs-codes">
                      {Object.keys(e.op.responses ?? {}).map((code) => (
                        <span key={code} className={`tag ${code.startsWith('2') ? 'auto' : ''}`}>
                          {code}
                        </span>
                      ))}
                    </div>
                  </article>
                )
              })}
            </section>
          ))}
        </div>
      </div>
    </Page>
  )
}
