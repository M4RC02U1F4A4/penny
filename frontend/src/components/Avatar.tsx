import { useState } from 'react'
import { API } from '../api/client'
import type { User } from '../api/types'
import { avatarColor } from './Shell'

/** The user's picture (issue #183), or the first letter of the name on a
 * colour as before; ?v= refreshes the browser's long cached copy when the
 * picture changes. */
export function Avatar({ me, className = '' }: { me: User; className?: string }) {
  const [broken, setBroken] = useState<string | null>(null)
  const name = me.display_name || me.username
  if (me.avatar_at && broken !== me.avatar_at)
    return <img className={`av av-img ${className}`} src={`${API}/me/avatar?v=${encodeURIComponent(me.avatar_at)}`} alt="" onError={() => setBroken(me.avatar_at ?? null)} />
  return (
    <div className={`av ${className}`} style={{ background: avatarColor(me.username) }}>
      {name.charAt(0).toUpperCase()}
    </div>
  )
}
