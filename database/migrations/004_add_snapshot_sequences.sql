ALTER TABLE matches
    ADD COLUMN score_seq BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN status_seq BIGINT NOT NULL DEFAULT 0;

UPDATE matches
SET score_seq = last_seq,
    status_seq = last_seq;