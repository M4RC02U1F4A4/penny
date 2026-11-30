import type { Account } from '../api/types'

/** The name of an account of the list, or nothing when it is not there. */
export function accountName(accounts: Account[], id: string | null | undefined): string {
  return accounts.find((a) => a.id === id)?.name ?? ''
}
