import { describe, expect, it } from 'vitest'
import app from './App.tsx?raw'
import config from '../vite.config.ts?raw'

describe('the routes that open offline (issue #220)', () => {
  it('has every top-level route of App.tsx in APP_ROUTES', () => {
    const routes = [...app.matchAll(/<Route path="\/([^/"*]+)/g)].map((m) => m[1]!)
    const list = config.match(/const APP_ROUTES = \[([^\]]*)\]/)![1]!
    const allowed = [...list.matchAll(/'([^']+)'/g)].map((m) => m[1]!)
    expect(routes.length).toBeGreaterThan(5)
    for (const r of routes) expect(allowed, r).toContain(r)
  })
})
