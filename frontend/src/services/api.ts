import type { Match } from './types'

export type StatusFilter = 'all' | 'live' | 'scheduled' | 'finished'

interface MatchesResponse {
    matches: Match[]
}

export async function fetchMatches(status: StatusFilter, signal: AbortSignal): Promise<Match[]> {
    const response = await fetch(`/api/v1/matches?status=${status}&limit=100`, { signal })
    if (!response.ok) {
        throw new Error(`Request failed: ${response.status}`)
    }
    const data: MatchesResponse = await response.json()
    return data.matches
}