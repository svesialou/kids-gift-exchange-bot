CREATE TABLE feedback
(
    id            BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    exchange_id   BIGINT UNSIGNED NOT NULL,
    assignment_id BIGINT UNSIGNED NOT NULL,
    kind          VARCHAR(32)     NOT NULL,
    text          TEXT            NOT NULL,
    file_id       VARCHAR(255)    NOT NULL,
    created_at    DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP,
    published_at  DATETIME        NULL,
    PRIMARY KEY (id),
    KEY idx_feedback_exchange (exchange_id),
    CONSTRAINT fk_feedback_exchange FOREIGN KEY (exchange_id) REFERENCES exchanges (id) ON DELETE CASCADE,
    CONSTRAINT fk_feedback_assignment FOREIGN KEY (assignment_id) REFERENCES assignments (id) ON DELETE CASCADE
) ENGINE = InnoDB
  DEFAULT CHARSET = utf8mb4
  COLLATE = utf8mb4_unicode_ci;
