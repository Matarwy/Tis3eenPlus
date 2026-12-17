import { useEffect, useState } from 'react'
import { FilterTabs } from '../components/FilterTabs'
import { ScoreCard } from '../components/ScoreCard'
import { compareKickoff, fetchMatches, type StatusFilter } from '../services/api'
import type { MatchDetails } from '../services/types'
import { MatchHero } from '../components/MatchHero'

const REFRESH_MS = 3000

const dateFormat = new Intl.DateTimeFormat(undefined, { dateStyle: 'full' })

function UpcomingMatches({ matches, now }: { matches: MatchDetails[]; now: number }) {
    const today = new Date(now)
    const tomorrow = new Date(today)
    tomorrow.setDate(tomorrow.getDate() + 1)

    const groups = new Map<string, { title: string; matches: MatchDetails[] }>()
    for (const match of matches) {
        const kickoff = new Date(match.start_time)
        const day = kickoff.toDateString()
        const group = groups.get(day)
        if (group) {
            group.matches.push(match)
        } else {
            const title = day === today.toDateString() ? 'Today'
                : day === tomorrow.toDateString() ? 'Tomorrow'
                : dateFormat.format(kickoff)
            groups.set(day, { title, matches: [match] })
        }
    }

    return Array.from(groups, ([day, group]) => (
        <section key={day}>
            <h2 className="section-title">{group.title}</h2>
            <MatchGrid matches={group.matches} />
        </section>
    ))
}

function MatchGrid({ matches }: { matches: MatchDetails[] }) {
    return (
        <div className="match-grid">
            {matches.map((match) => <ScoreCard key={match.match_id} match={match} />)}
        </div>
    )
}

function AllMatches({ matches, now }: { matches: MatchDetails[]; now: number }) {
    const live: MatchDetails[] = []
    const upcoming: MatchDetails[] = []
    const awaiting: MatchDetails[] = []
    const finished: MatchDetails[] = []

    for (const match of matches) {
        if (match.status === 'LIVE' || match.status === 'HALF_TIME') live.push(match)
        else if (match.status === 'FINISHED') finished.push(match)
        else if (Date.parse(match.start_time) <= now) awaiting.push(match)
        else upcoming.push(match)
    }

    const groups = [
        { id: 'live', title: 'Live', matches: live.sort((a, b) => compareKickoff(a, b)) },
        { id: 'upcoming', title: 'Upcoming', matches: upcoming.sort((a, b) => compareKickoff(a, b)) },
        { id: 'awaiting', title: 'Awaiting kick-off', matches: awaiting.sort((a, b) => compareKickoff(a, b, -1)) },
        { id: 'finished', title: 'Finished', matches: finished.sort((a, b) => compareKickoff(a, b, -1)) },
    ]

    return groups.filter((group) => group.matches.length > 0).map((group) => (
        <section key={group.id} aria-labelledby={`all-${group.id}`}>
            <h2 className="section-title" id={`all-${group.id}`}>{group.title}</h2>
            <MatchGrid matches={group.matches} />
        </section>
    ))
}

export function MatchesPage() {
    const [filter, setFilter] = useState<StatusFilter>('all')
    const [matches, setMatches] = useState<MatchDetails[]>([])
    const [loading, setLoading] = useState(true)
    const [error, setError] = useState(false)
    const [stale, setStale] = useState(false)
    const [attempt, setAttempt] = useState(0)
    const [now, setNow] = useState(Date.now)

    useEffect(() => {
        const controller = new AbortController()
        let timer: number | undefined

        setMatches([])
        setLoading(true)
        setError(false)
        setStale(false)

        function schedule() {
            // Finished matches do not change, so only the other filters refresh
            if (filter !== 'finished') {
                timer = window.setTimeout(() => void load(false), REFRESH_MS)
            }
        }

        async function load(first: boolean) {
            try {
                const data = await fetchMatches(filter, controller.signal)
                if (controller.signal.aborted) return
                setMatches(data)
                setError(false)
                setStale(false)
                setLoading(false)
            } catch {
                if (controller.signal.aborted) return
                if (first) {
                    setError(true)
                    setLoading(false)
                    return
                }
                // A refresh failed: keep the list on screen and try again
                setStale(true)
            }
            setNow(Date.now())
            schedule()
        }

        void load(true)

        return () => {
            controller.abort()
            window.clearTimeout(timer)
        }
    }, [filter, attempt])

    const ready = !loading && !error

    return (
        <main className="page dashboard-page">
            <MatchHero />
            <FilterTabs value={filter} onChange={setFilter} />

            {loading && <p className="message">Loading matches...</p>}

            {error && (
                <div className="message">
                    <p>Could not load matches.</p>
                    <button type="button" className="retry" onClick={() => setAttempt((n) => n + 1)}>
                        Try again
                    </button>
                </div>
            )}

            {stale && <p className="message notice">Connection lost. Retrying...</p>}

            {ready && matches.length === 0 && <p className="message">No matches found.</p>}

            {ready && matches.length > 0 && (
                filter === 'upcoming' ? <UpcomingMatches matches={matches} now={now} />
                    : filter === 'all' ? <AllMatches matches={matches} now={now} />
                    : <MatchGrid matches={matches} />
            )}
        </main>
    )
}
