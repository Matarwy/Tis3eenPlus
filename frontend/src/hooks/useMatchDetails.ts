import { useEffect, useState } from 'react'
import { fetchMatchDetails, fetchTimeline, NotFoundError } from '../services/matchDetails'
import type { MatchDetails, TimelineEvent } from '../services/types'
import { mergeEvents } from '../utils/timeline'

const POLL_MS = 2000

export type LoadError = 'not_found' | 'failed'

export function useMatchDetails(matchId: number) {
  const [match, setMatch] = useState<MatchDetails | null>(null)
  const [events, setEvents] = useState<TimelineEvent[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<LoadError | null>(null)
  const [stale, setStale] = useState(false)
  const [attempt, setAttempt] = useState(0)

  useEffect(() => {
    const controller = new AbortController()
    const { signal } = controller
    let timer: number | undefined
    let lastSeq = 0
    let finishedSeen = false

    setMatch(null)
    setEvents([])
    setError(null)
    setStale(false)
    setLoading(true)

    function schedule() {
      timer = window.setTimeout(() => void poll(false), POLL_MS)
    }

    async function poll(first: boolean): Promise<void> {
      try {
        const [details, timeline] = await Promise.all([
          fetchMatchDetails(matchId, signal),
          // after_seq: ask only for events newer than the last one we have
          fetchTimeline(matchId, lastSeq, signal),
        ])
        if (signal.aborted) return

        setMatch(details)
        if (timeline.events.length > 0) {
          setEvents((current) => mergeEvents(current, timeline.events))
          lastSeq = Math.max(lastSeq, ...timeline.events.map((event) => event.seq))
        }
        setStale(false)
        setLoading(false)

        // Stop refreshing once the match is FINISHED. One more round is done after
        // the first FINISHED answer, so the last events cannot be missed.
        if (details.status === 'FINISHED') {
          if (finishedSeen) return
          finishedSeen = true
        }
        schedule()
      } catch (err) {
        if (signal.aborted) return

        if (first) {
          setError(err instanceof NotFoundError ? 'not_found' : 'failed')
          setLoading(false)
          return
        }

        // A refresh failed: keep what is on screen, warn, and try again
        setStale(true)
        schedule()
      }
    }

    void poll(true)

    return () => {
      controller.abort()
      window.clearTimeout(timer)
    }
  }, [matchId, attempt])

  return { match, events, loading, error, stale, retry: () => setAttempt((n) => n + 1) }
}
