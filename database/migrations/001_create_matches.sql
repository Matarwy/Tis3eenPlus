
CREATE TABLE matches (
    match_id BIGINT PRIMARY KEY,
    home_team VARCHAR(80) NOT NULL,
    away_team VARCHAR(80) NOT NULL,
    start_time TIMESTAMPTZ NOT NULL,

    score VARCHAR(9) NOT NULL DEFAULT '0-0',
    minute SMALLINT NOT NULL DEFAULT 0,

    status VARCHAR(16) NOT NULL DEFAULT 'SCHEDULED',
    last_seq BIGINT NOT NULL DEFAULT 0,

    yellow_home SMALLINT NOT NULL DEFAULT 0,
    yellow_away SMALLINT NOT NULL DEFAULT 0,
    red_home SMALLINT NOT NULL DEFAULT 0,
    red_away SMALLINT NOT NULL DEFAULT 0,

    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT chk_match_status
        CHECK (status IN ('SCHEDULED', 'LIVE', 'HALF_TIME', 'FINISHED')),

    CONSTRAINT chk_match_minute
        CHECK (minute BETWEEN 0 AND 150),

    CONSTRAINT chk_match_score
        CHECK (score ~ '^[0-9]{1,3}-[0-9]{1,3}$'),

    CONSTRAINT chk_match_cards
        CHECK (
            yellow_home >= 0 AND yellow_away >= 0
            AND red_home >= 0 AND red_away >= 0
        )
);

CREATE INDEX idx_matches_status ON matches(status);
