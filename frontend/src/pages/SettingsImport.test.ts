import { describe, expect, it, vi } from 'vitest'
import { errorText, ui } from '../i18n'
import { IMPORT_LIMIT, readImport } from './SettingsPage'

const file = (size: number, text: string) => ({ size, text: vi.fn(async () => text) }) as unknown as File

describe('reading an export to import (issue #220)', () => {
  it('refuses a file over the server’s limit before reading it', async () => {
    const f = file(IMPORT_LIMIT + 1, '{}')
    expect(await readImport(f)).toEqual({ ok: false, text: errorText('payload_too_large') })
    expect(f.text).not.toHaveBeenCalled()
  })
  it('reads one within it', async () => {
    expect(await readImport(file(IMPORT_LIMIT, '{"a":1}'))).toEqual({ ok: true, body: { a: 1 } })
    expect(await readImport(file(10, 'nope'))).toEqual({ ok: false, text: ui.settings.notJSON })
  })
})
