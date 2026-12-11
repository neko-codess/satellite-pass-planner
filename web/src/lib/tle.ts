// Client-side TLE check, mirroring the server's rules, so the form can
// show a helpful error without a round trip. The server checks again.

export function tleChecksum(line: string): number {
  let sum = 0
  for (const c of line.slice(0, 68)) {
    if (c >= '0' && c <= '9') sum += Number(c)
    else if (c === '-') sum += 1
  }
  return sum % 10
}

/** Returns an error message, or null if the text looks like one valid TLE. */
export function validateTLE(text: string): string | null {
  const lines = text.split(/\r?\n/).map((l) => l.trimEnd()).filter((l) => l.trim() !== '')
  const body = lines.length === 3 ? lines.slice(1) : lines
  if (body.length !== 2) return 'Paste one TLE: an optional name line, then line 1 and line 2.'
  for (const [i, line] of body.entries()) {
    const n = i + 1
    if (!line.startsWith(`${n} `)) return `Line ${n} must start with "${n} ".`
    if (line.length !== 69) return `Line ${n} must be 69 characters long (it has ${line.length}).`
    if (tleChecksum(line) !== Number(line[68])) return `Line ${n} checksum does not match. Was it copied completely?`
  }
  if (body[0]!.slice(2, 7) !== body[1]!.slice(2, 7)) return 'Line 1 and line 2 are for different satellites.'
  return null
}

/** Orbital period in minutes from line 2's mean motion (revolutions per day). */
export function periodMinutes(line2: string): number {
  const revsPerDay = Number(line2.slice(52, 63))
  return revsPerDay > 0 ? 1440 / revsPerDay : 95
}
