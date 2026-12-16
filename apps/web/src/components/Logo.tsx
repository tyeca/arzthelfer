import { Activity } from 'lucide-react'

export function Logo({ sub }: { sub?: string }) {
  return (
    <span className="logo">
      <span className="logo-mark" aria-hidden="true">
        <Activity size={20} strokeWidth={2.4} />
      </span>
      <span className="logo-text">
        <span className="logo-name">Arzthelfer</span>
        <span className="logo-sub">{sub ?? 'KI-Telefonassistent'}</span>
      </span>
    </span>
  )
}
