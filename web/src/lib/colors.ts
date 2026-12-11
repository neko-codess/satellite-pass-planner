// One stable colour per satellite (colour-blind-friendly palette).
const PALETTE: [number, number, number][] = [
  [37, 99, 235], // blue
  [234, 88, 12], // orange
  [22, 163, 74], // green
  [192, 38, 211], // purple
  [8, 145, 178], // cyan
  [202, 138, 4], // amber
  [220, 38, 127], // pink
  [87, 83, 78], // stone
]

export function satColor(index: number): [number, number, number] {
  return PALETTE[((index % PALETTE.length) + PALETTE.length) % PALETTE.length]!
}

export function rgb([r, g, b]: [number, number, number], alpha = 1): string {
  return alpha === 1 ? `rgb(${r} ${g} ${b})` : `rgb(${r} ${g} ${b} / ${alpha})`
}
