// The timeline chart. D3 does the maths (time scale, ticks, zoom
// behaviour); React renders the SVG elements. That split avoids D3 and
// React fighting over the same DOM nodes.

import { useEffect, useMemo, useRef, useState } from 'react'
import { scaleUtc } from 'd3-scale'
import { select } from 'd3-selection'
import { zoom, zoomIdentity, type ZoomTransform } from 'd3-zoom'
import { formatClock, formatTime, type TimeMode } from '../lib/time'

export interface TimelineRow {
  id: string
  label: string
  kind: 'station' | 'target' | 'satellite'
}

export interface TimelineItem {
  id: string
  rowId: string
  start: number // ms
  end: number // ms
  color: string
  label: string // tooltip text
  conflicts?: string[] // labels of the items it clashes with
}

const ROW_H = 24
const AXIS_H = 26
const LABEL_W = 128

export function TimelineChart({
  rows, items, start, end, cursor, selectedId, onSelect, onCursor, timeMode, width,
}: {
  rows: TimelineRow[]
  items: TimelineItem[]
  start: number
  end: number
  cursor: number
  selectedId?: string
  onSelect: (item: TimelineItem) => void
  onCursor?: (t: number) => void
  timeMode: TimeMode
  width: number
}) {
  const svgRef = useRef<SVGSVGElement>(null)
  const [transform, setTransform] = useState<ZoomTransform>(zoomIdentity)
  const plotW = Math.max(100, width - LABEL_W - 8)
  const height = AXIS_H + rows.length * ROW_H + 4

  const base = useMemo(() => scaleUtc().domain([start, end]).range([0, plotW]), [start, end, plotW])
  const x = useMemo(() => transform.rescaleX(base), [transform, base])

  // d3-zoom: wheel / pinch to zoom, drag to pan, only along time.
  useEffect(() => {
    const svg = svgRef.current
    if (!svg) return
    const z = zoom<SVGSVGElement, unknown>()
      .scaleExtent([1, 96]) // from 48 h down to ~30 min across the chart
      .translateExtent([[0, 0], [plotW, height]])
      .extent([[0, 0], [plotW, height]])
      .filter((e: Event) => !(e.type === 'mousedown' && (e as MouseEvent).button !== 0))
      .on('zoom', (e: { transform: ZoomTransform }) => setTransform(e.transform))
    const sel = select(svg)
    sel.call(z)
    sel.on('dblclick.zoom', null)
    return () => {
      sel.on('.zoom', null)
    }
  }, [plotW, height])

  const rowIndex = new Map(rows.map((r, i) => [r.id, i]))
  const ticks = x.ticks(Math.max(2, Math.floor(plotW / 90)))
  const cursorX = x(cursor)

  return (
    <svg ref={svgRef} width={width} height={height} className="timeline-svg" role="img"
      aria-label={`Timeline with ${items.length} windows across ${rows.length} rows`}>
      <defs>
        <clipPath id="plot-clip">
          <rect x={0} y={0} width={plotW} height={height} />
        </clipPath>
      </defs>

      {/* Row labels and stripes */}
      {rows.map((r, i) => (
        <g key={r.id} transform={`translate(0, ${AXIS_H + i * ROW_H})`}>
          <rect x={0} y={0} width={width} height={ROW_H} className={i % 2 ? 'stripe odd' : 'stripe'} />
          <text x={8} y={ROW_H / 2} dy="0.35em" className={`row-label row-${r.kind}`}>
            {r.kind === 'station' ? '📡 ' : r.kind === 'target' ? '🎯 ' : '🛰 '}
            {r.label.length > 15 ? r.label.slice(0, 14) + '…' : r.label}
          </text>
        </g>
      ))}

      <g transform={`translate(${LABEL_W}, 0)`}>
        {/* Axis */}
        <g className="axis">
          {ticks.map((t) => (
            <g key={+t} transform={`translate(${x(t)}, 0)`}>
              <line y1={AXIS_H - 6} y2={height} className="grid" />
              <text y={AXIS_H - 10} textAnchor="middle">
                {formatClock(+t, timeMode) === '00:00' ? formatTime(+t, timeMode).slice(5, 10) : formatClock(+t, timeMode)}
              </text>
            </g>
          ))}
        </g>

        <g clipPath="url(#plot-clip)">
          {/* Click empty space to move the time cursor */}
          <rect x={0} y={AXIS_H} width={plotW} height={height - AXIS_H} fill="transparent"
            onClick={(e) => {
              const box = (e.currentTarget as SVGRectElement).getBoundingClientRect()
              onCursor?.(+x.invert(e.clientX - box.left))
            }} />

          {items.map((it) => {
            const ri = rowIndex.get(it.rowId)
            if (ri === undefined) return null
            const x0 = x(it.start)
            const w = Math.max(2, x(it.end) - x0)
            const conflict = (it.conflicts?.length ?? 0) > 0
            const selected = it.id === selectedId
            const tip = conflict ? `${it.label}\nCONFLICT with: ${it.conflicts!.join(', ')}` : it.label
            return (
              <rect
                key={it.id}
                data-testid="timeline-bar"
                data-conflict={conflict ? 'true' : 'false'}
                aria-selected={selected}
                aria-label={tip}
                tabIndex={0}
                x={x0}
                y={AXIS_H + ri * ROW_H + 4}
                width={w}
                height={ROW_H - 8}
                rx={2}
                fill={it.color}
                className={`bar${conflict ? ' conflict' : ''}${selected ? ' selected' : ''}`}
                onClick={() => onSelect(it)}
                onKeyDown={(e) => (e.key === 'Enter' || e.key === ' ') && (e.preventDefault(), onSelect(it))}
              >
                <title>{tip}</title>
              </rect>
            )
          })}

          {cursorX >= 0 && cursorX <= plotW && (
            <line x1={cursorX} x2={cursorX} y1={AXIS_H - 4} y2={height} className="cursor-line" data-testid="cursor-line" />
          )}
        </g>
      </g>
    </svg>
  )
}
