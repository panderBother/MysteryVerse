-- +goose Up

ALTER TABLE game_rooms
    ADD COLUMN rematch_of_game_id CHAR(26)
        CHARACTER SET ascii COLLATE ascii_bin NULL,
    ADD CONSTRAINT fk_game_rooms_rematch_source
        FOREIGN KEY (rematch_of_game_id) REFERENCES game_sessions (id)
        ON DELETE RESTRICT,
    ADD INDEX ix_game_rooms_rematch_source (rematch_of_game_id);

-- +goose Down

ALTER TABLE game_rooms
    DROP FOREIGN KEY fk_game_rooms_rematch_source,
    DROP INDEX ix_game_rooms_rematch_source,
    DROP COLUMN rematch_of_game_id;
