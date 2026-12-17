-- +goose Up
CREATE TABLE go_ai_run_owners (
  ai_job_id CHAR(26) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  ai_run_id CHAR(26) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  game_session_id CHAR(26) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  room_id CHAR(26) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  requester_user_id VARCHAR(128) NOT NULL,
  status VARCHAR(24) NOT NULL DEFAULT 'queued',
  created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3)
    ON UPDATE CURRENT_TIMESTAMP(3),
  PRIMARY KEY (ai_job_id),
  UNIQUE KEY uk_go_ai_run_owners_run (ai_run_id),
  KEY idx_go_ai_run_owners_room (room_id),
  KEY idx_go_ai_run_owners_requester (requester_user_id),
  CONSTRAINT fk_go_ai_run_owners_session
    FOREIGN KEY (game_session_id) REFERENCES game_sessions (id) ON DELETE RESTRICT,
  CONSTRAINT fk_go_ai_run_owners_room
    FOREIGN KEY (room_id) REFERENCES game_rooms (id) ON DELETE RESTRICT,
  CONSTRAINT ck_go_ai_run_owners_status CHECK (
    status IN ('queued', 'running', 'succeeded', 'failed', 'cancelled')
  )
) ENGINE=InnoDB;

-- +goose Down
DROP TABLE IF EXISTS go_ai_run_owners;
