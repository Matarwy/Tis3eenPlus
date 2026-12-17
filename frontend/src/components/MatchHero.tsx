import { useEffect, useState } from 'react'
import { fetchFeaturedMatch } from '../services/api'
import type { MatchDetails } from '../services/types'
import { StatusBadge } from './StatusBadge'
import { useScoreAnimation } from '../hooks/useScoreAnimation'

const REFRESH_MS = 3000
const kickoffFormat = new Intl.DateTimeFormat(undefined, {
    dateStyle: 'medium',
    timeStyle: 'short',
})

export function MatchHero() {
    const [match, setMatch] = useState<MatchDetails | null>(null)
    const scoreRef = useScoreAnimation<HTMLSpanElement>(match?.match_id ?? 0, match?.score ?? '')

    useEffect(() => {
        const controller = new AbortController()
        let timer: number | undefined

        async function load() {
            try {
                const featured = await fetchFeaturedMatch(controller.signal)
                if (!controller.signal.aborted) setMatch(featured)
            } catch {
                if (!controller.signal.aborted) setMatch(null)
            } finally {
                if (!controller.signal.aborted) {
                    timer = window.setTimeout(() => void load(), REFRESH_MS)
                }
            }
        }

        void load()

        return () => {
            controller.abort()
            window.clearTimeout(timer)
        }
    }, [])

    if (!match) return null

    const scheduled = match.status === 'SCHEDULED'

    return (
        <section className="match-hero" aria-labelledby="featured-match-title">
            <div className="match-hero-content">
                {scheduled ? (
                    <p className="match-hero-kickoff">
                        Kick-off{' '}
                        <time dateTime={match.start_time}>
                            {kickoffFormat.format(new Date(match.start_time))}
                        </time>
                    </p>
                ) : (
                    <StatusBadge status={match.status} minute={match.minute} />
                )}

                <h1 id="featured-match-title" className="match-hero-title">
                    {match.home_team} <span>vs</span> {match.away_team}
                </h1>

                {!scheduled && (
                    <p className="match-hero-score" aria-label={`Score ${match.score}`}>
                        <span ref={scoreRef}>{match.score.replace('-', ' – ')}</span>
                    </p>
                )}

                <a className="match-hero-link" href={`/matches/${match.match_id}`}>
                    Match details <span aria-hidden="true">→</span>
                </a>
            </div>

            <div className="match-hero-art" aria-hidden="true">
                <img className="match-hero-ball" src="/images/hero-football.png" alt="" />
            </div>
        </section>
    )
}
