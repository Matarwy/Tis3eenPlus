
CREATE TABLE match_events (
    event_id VARCHAR(64) PRIMARY KEY,

    match_id BIGINT NOT NULL,
    seq BIGINT NOT NULL,

    type VARCHAR(16) NOT NULL,
    minute SMALLINT NOT NULL,

    team VARCHAR(4),
    player VARCHAR(80),
    reason VARCHAR(24),

    score VARCHAR(9) NOT NULL,
    ts TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT fk_match_events_match
        FOREIGN KEY (match_id)
        REFERENCES matches(match_id)
        ON DELETE CASCADE,

    CONSTRAINT chk_event_type
        CHECK (type IN (
            'KICKOFF', 'GOAL', 'YELLOW_CARD', 'RED_CARD',
            'HALF_TIME', 'SECOND_HALF', 'FULL_TIME'
        )),

    CONSTRAINT chk_event_minute
        CHECK (minute BETWEEN 0 AND 150),

    CONSTRAINT chk_event_team
        CHECK (team IS NULL OR team IN ('home', 'away')),

    CONSTRAINT chk_event_score
        CHECK (score ~ '^[0-9]{1,3}-[0-9]{1,3}$'),

    CONSTRAINT chk_event_reason
        CHECK (
            reason IS NULL OR
            reason IN ('STRAIGHT_RED', 'SECOND_YELLOW')
        ),

    CONSTRAINT uq_match_event_seq
        UNIQUE (match_id, seq)
);

CREATE INDEX idx_match_events_match_seq
    ON match_events(match_id, seq);
