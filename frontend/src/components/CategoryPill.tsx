import type { CSSProperties } from 'react'
import type { Category } from '../api/types'
import { Icon } from './Icon'

/** A subcategory shows its parent's colour. */
export function categoryColor(c: Category, all: Category[]): string {
  if (c.parent_id) {
    const parent = all.find((p) => p.id === c.parent_id)
    if (parent) return parent.color
  }
  return c.color
}

export function CategoryPill({ category, all }: { category: Category; all: Category[] }) {
  return (
    <span className="pill" style={{ '--c': categoryColor(category, all) } as CSSProperties}>
      <span className="dot">
        <Icon name={category.icon} />
      </span>
      <span className="pill-t">{category.name}</span>
    </span>
  )
}

export function Tinted({ color, icon, square, className = '' }: { color: string; icon: string; square?: boolean; className?: string }) {
  return (
    <span className={`ic ${square ? 'sq' : ''} ${className}`} style={{ '--c': color } as CSSProperties}>
      <Icon name={icon} />
    </span>
  )
}
