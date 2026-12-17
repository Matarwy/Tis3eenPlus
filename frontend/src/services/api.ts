import type { MatchDetails } from './types'

export type StatusFilter = 'all' | 'live' | 'upcoming' | 'finished'
type ApiStatusFilter = 'all' | 'live' | 'scheduled' | 'finished'

interface MatchesResponse {
    total: number
    matches: MatchDetails[]
}

const PAGE_SIZE = 500

async function fetchMatchPage(
    status: ApiStatusFilter,
    signal: AbortSignal,
    limit: number,
    offset = 0,
): Promise<MatchesResponse> {
    const response = await fetch(
        `/api/v1/matches?status=${status}&limit=${limit}&offset=${offset}`,
        { signal },
    )
    if (!response.ok) {
        throw new Error(`Request failed: ${response.status}`)
    }
    return response.json()
}

async function fetchAllMatchPages(status: ApiStatusFilter, signal: AbortSignal): Promise<MatchDetails[]> {
    const matches = new Map<number, MatchDetails>()
    for (let offset = 0; ; offset += PAGE_SIZE) {
        const page = await fetchMatchPage(status, signal, PAGE_SIZE, offset)
        for (const match of page.matches) matches.set(match.match_id, match)
        if (page.matches.length < PAGE_SIZE || offset + page.matches.length >= page.total) break
    }
    return [...matches.values()]
}

export function compareKickoff(a: MatchDetails, b: MatchDetails, direction = 1) {
    return direction * (Date.parse(a.start_time) - Date.parse(b.start_time)) || a.match_id - b.match_id
}

export async function fetchMatches(status: StatusFilter, signal: AbortSignal): Promise<MatchDetails[]> {
    if (status !== 'upcoming') return fetchAllMatchPages(status, signal)

    const scheduled = await fetchAllMatchPages('scheduled', signal)
    const now = Date.now()
    return scheduled.filter((match) => Date.parse(match.start_time) >= now)
        .sort((a, b) => compareKickoff(a, b))
}

export async function fetchFeaturedMatch(signal: AbortSignal): Promise<MatchDetails | null> {
    const { matches: [ongoing] } = await fetchMatchPage('live', signal, 1)
    if (ongoing) return ongoing

    const [nextMatch] = await fetchMatches('upcoming', signal)
    return nextMatch ?? null
}
