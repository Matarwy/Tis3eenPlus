import type { TimelineEvent } from "../services/types";

interface TimelineProps {
  events: TimelineEvent[];
  homeTeam: string;
  awayTeam: string;
}

const icons: Record<TimelineEvent["type"], string> = {
  KICKOFF: "🏁",
  GOAL: "⚽",
  YELLOW_CARD: "🟨",
  RED_CARD: "🟥",
  HALF_TIME: "⏸️",
  SECOND_HALF: "▶️",
  FULL_TIME: "🏁",
};

function describe(
  event: TimelineEvent,
  homeTeam: string,
  awayTeam: string,
): string {
  const team =
    event.team === "home" ? homeTeam : event.team === "away" ? awayTeam : "";
  const who = event.player
    ? `${event.player}${team ? ` (${team})` : ""}`
    : team;

  switch (event.type) {
    case "KICKOFF":
      return "Kick-off";
    case "GOAL":
      return `Goal - ${who}`;
    case "YELLOW_CARD":
      return `Yellow card - ${who}`;
    case "RED_CARD":
      return `Red card${event.reason === "SECOND_YELLOW" ? " (second yellow)" : ""} - ${who}`;
    case "HALF_TIME":
      return "Half time";
    case "SECOND_HALF":
      return "Second half starts";
    case "FULL_TIME":
      return "Full time";
    default:
      return event.type;
  }
}

export function Timeline({ events, homeTeam, awayTeam }: TimelineProps) {
  if (events.length === 0) {
    return <p className="message">No events yet.</p>;
  }

  return (
    <ol className="timeline">
      {events.map((event) => (
        <li
          key={event.event_id ?? `seq-${event.seq}`}
          className={`timeline-item timeline-${event.type.toLowerCase()}`}
        >
          <span className="timeline-minute">{`${event.minute}'`}</span>
          <span className="timeline-icon" aria-hidden="true">
            {icons[event.type]}
          </span>
          <span className="timeline-text">
            {describe(event, homeTeam, awayTeam)}
          </span>
          <span className="timeline-score">
            {event.score.replace("-", " - ")}
          </span>
        </li>
      ))}
    </ol>
  );
}
