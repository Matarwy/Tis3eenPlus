import { useEffect, useState } from 'react'
import type { MatchStatus } from '../services/types'

const MINUTE_MS = 60_000
const KICKOFF_GRACE_MS = 90 * MINUTE_MS

const labels: Record<MatchStatus, string> = {
  SCHEDULED: 'Scheduled',
  LIVE: 'Live',
  HALF_TIME: 'Half time',
  FINISHED: 'Finished',
}

interface StatusBadgeProps {
  status: MatchStatus
  minute: number
  startTime?: string
}

export function StatusBadge({ status, minute, startTime }: StatusBadgeProps) {
  const kickoff = status === 'SCHEDULED' && startTime ? Date.parse(startTime) : NaN
  const [now, setNow] = useState(Date.now)

  const minutesUntilKickoff = Math.ceil((kickoff - now) / MINUTE_MS)

  useEffect(() => {
    if (!Number.isFinite(kickoff)) return

    const nextChange = now < kickoff
      ? kickoff - (minutesUntilKickoff - 1) * MINUTE_MS
      : kickoff + KICKOFF_GRACE_MS
    if (now >= nextChange) return

    const timer = window.setTimeout(() => setNow(Date.now()), Math.max(0, nextChange - Date.now()))
    return () => window.clearTimeout(timer)
  }, [kickoff, minutesUntilKickoff, now])

  const hoursUntilKickoff = Math.floor(minutesUntilKickoff / 60)
  const countdown = hoursUntilKickoff > 0
    ? `${hoursUntilKickoff}h ${minutesUntilKickoff % 60}m`
    : `${minutesUntilKickoff} min`

  const awaitingKickoff = now >= kickoff
  const label = !awaitingKickoff ? labels[status]
    : now - kickoff >= KICKOFF_GRACE_MS ? 'Kick-off not confirmed'
    : 'Awaiting kick-off'

  return (
    <span className={`status status-${status.toLowerCase()}${awaitingKickoff ? ' status-kickoff-pending' : ''}`}>
      {label}
      {status === 'LIVE' && ` ${minute}'`}
      {minutesUntilKickoff > 0 && (
        <span className="kickoff-countdown">Starts in {countdown}</span>
      )}
    </span>
  )
}
