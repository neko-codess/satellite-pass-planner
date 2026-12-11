// TLE age: green under 3 days, amber 3 to 7, red over 7 (predictions
// get noticeably worse as a TLE ages).
export function AgeBadge({ days }: { days: number }) {
  const level = days < 3 ? 'ok' : days <= 7 ? 'warn' : 'bad'
  const label = days < 1 ? `${Math.round(days * 24)}h` : `${days.toFixed(1)}d`
  const tip =
    level === 'ok' ? 'Fresh TLE: predictions are reliable.'
      : level === 'warn' ? 'TLE is a few days old: small timing errors possible.'
        : 'TLE is over a week old: refresh it before relying on these times.'
  return (
    <span className={`badge badge-${level}`} title={tip}>
      {label}
    </span>
  )
}
