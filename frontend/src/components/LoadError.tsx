import { ApiError } from '../api/client'
import { errorText } from '../i18n/it'

/** What a card or a list shows when its data did not arrive: the problem's
 * own text in the style of an empty list, never zeros or "nothing here". */
export function LoadError({ error, className = '' }: { error: unknown; className?: string }) {
  return (
    <div className={`empty ${className}`.trim()} role="alert">
      {errorText(error instanceof ApiError ? error.code : undefined)}
    </div>
  )
}
