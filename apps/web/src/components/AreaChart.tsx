import { useId, useState } from 'react'

export interface Point {
  label: string // x axis label, e.g. "Mo"
  title: string // tooltip title, e.g. "Mo, 14.12."
  value: number
}

const W = 640
const H = 230
const PAD = { top: 16, right: 12, bottom: 28, left: 32 }

// One series over time: area + 2px line, recessive grid, hover crosshair with
// tooltip. A hidden table gives screen readers the same numbers.
export function AreaChart({ points, unit, caption }: { points: Point[]; unit: string; caption: string }) {
  const gid = useId().replace(/:/g, '')
  const [active, setActive] = useState<number | null>(null)
  const max = niceMax(Math.max(1, ...points.map((p) => p.value)))
  const iw = W - PAD.left - PAD.right
  const ih = H - PAD.top - PAD.bottom
  const x = (i: number) => PAD.left + (points.length <= 1 ? iw / 2 : (i * iw) / (points.length - 1))
  const y = (v: number) => PAD.top + ih - (v / max) * ih
  const xy = points.map((p, i) => [x(i), y(p.value)] as const)
  const line = smoothPath(xy)
  const area = xy.length ? `${line} L ${xy[xy.length - 1][0]} ${PAD.top + ih} L ${xy[0][0]} ${PAD.top + ih} Z` : ''
  const ticks = [0, max / 2, max]
  const a = active !== null ? points[active] : null

  return (
    <div className="chart chart-wrap">
      <svg viewBox={`0 0 ${W} ${H}`} role="img" aria-label={caption} onMouseLeave={() => setActive(null)}>
        <defs>
          <linearGradient id={`area-${gid}`} x1="0" y1="0" x2="0" y2="1">
            <stop offset="0%" stopColor="#0f9488" stopOpacity="0.28" />
            <stop offset="100%" stopColor="#0f9488" stopOpacity="0.02" />
          </linearGradient>
        </defs>
        <g className="grid">
          {ticks.map((t) => (
            <line key={t} x1={PAD.left} x2={W - PAD.right} y1={y(t)} y2={y(t)} />
          ))}
        </g>
        <g className="axis">
          {ticks.map((t) => (
            <text key={t} x={PAD.left - 8} y={y(t) + 4} textAnchor="end">
              {Math.round(t)}
            </text>
          ))}
          {points.map((p, i) => (
            <text key={i} x={x(i)} y={H - 6} textAnchor="middle">
              {p.label}
            </text>
          ))}
        </g>
        <path d={area} fill={`url(#area-${gid})`} />
        <path className="line" d={line} />
        {a && active !== null && (
          <>
            <line className="crosshair" x1={x(active)} x2={x(active)} y1={PAD.top} y2={PAD.top + ih} />
            <circle className="point" cx={x(active)} cy={y(a.value)} r={5} />
          </>
        )}
        {points.map((_, i) => {
          const w = iw / Math.max(1, points.length - 1)
          return <rect key={i} className="hit" x={x(i) - w / 2} y={PAD.top} width={w} height={ih} onMouseEnter={() => setActive(i)} onFocus={() => setActive(i)} />
        })}
      </svg>
      {a && active !== null && (
        <div className="tooltip" style={{ left: `${(x(active) / W) * 100}%`, top: `${(y(a.value) / H) * 100}%` }}>
          <strong>
            {a.value} {unit}
          </strong>
          {a.title}
        </div>
      )}
      <table className="sr-only">
        <caption>{caption}</caption>
        <tbody>
          {points.map((p) => (
            <tr key={p.title}>
              <th scope="row">{p.title}</th>
              <td>
                {p.value} {unit}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  )
}

function niceMax(v: number): number {
  const steps = [2, 4, 6, 8, 10, 12, 16, 20, 30, 40, 50, 60, 80, 100, 150, 200, 300, 400, 500, 1000]
  return steps.find((s) => s >= v) ?? Math.ceil(v / 100) * 100
}

// Monotone-ish smoothing (Catmull-Rom to Bézier, clamped to avoid overshoot below 0).
function smoothPath(pts: readonly (readonly [number, number])[]): string {
  if (pts.length === 0) return ''
  if (pts.length === 1) return `M ${pts[0][0]} ${pts[0][1]}`
  let d = `M ${pts[0][0]} ${pts[0][1]}`
  const bottom = Math.max(...pts.map((p) => p[1]))
  for (let i = 0; i < pts.length - 1; i++) {
    const p0 = pts[i - 1] ?? pts[i]
    const p1 = pts[i]
    const p2 = pts[i + 1]
    const p3 = pts[i + 2] ?? p2
    const t = 0.18
    const c1 = [p1[0] + (p2[0] - p0[0]) * t, Math.min(bottom, p1[1] + (p2[1] - p0[1]) * t)]
    const c2 = [p2[0] - (p3[0] - p1[0]) * t, Math.min(bottom, p2[1] - (p3[1] - p1[1]) * t)]
    d += ` C ${c1[0]} ${c1[1]}, ${c2[0]} ${c2[1]}, ${p2[0]} ${p2[1]}`
  }
  return d
}
