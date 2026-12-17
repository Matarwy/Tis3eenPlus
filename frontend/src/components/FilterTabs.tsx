import type { StatusFilter } from '../services/api'

const tabs: { value: StatusFilter; label: string }[] = [
    { value: 'all', label: 'All' },
    { value: 'live', label: 'Live' },
    { value: 'upcoming', label: 'Upcoming' },
    { value: 'scheduled', label: 'Scheduled' },
    { value: 'finished', label: 'Finished' },
]

interface Props {
    value: StatusFilter
    onChange: (value: StatusFilter) => void
}

export function FilterTabs({ value, onChange }: Props) {
    return (
        <div className="filters" role="group" aria-label="Filter matches by status">
            {tabs.map((tab) => (
                <button
                    key={tab.value}
                    type="button"
                    className="filter"
                    aria-pressed={tab.value === value}
                    onClick={() => onChange(tab.value)}
                >
                    {tab.label}
                </button>
            ))}
        </div>
    )
}
