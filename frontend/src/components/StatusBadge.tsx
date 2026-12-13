import type { MatchStatus } from '../services/types'

const labels: Record<MatchStatus, string> = {
  SCHEDULED: 'Scheduled',
  LIVE: 'Live',
  HALF_TIME: 'Half time',
  FINISHED: 'Finished',
}

export function StatusBadge({ status, minute }: { status: MatchStatus; minute: number }) {
  return (
    <span className={`status status-${status.toLowerCase()}`}>
      {labels[status]}
      {status === 'LIVE' && ` ${minute}'`}
    </span>
  )
}
