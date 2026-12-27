USE `moba-main`;

CREATE TABLE IF NOT EXISTS `account` (
    `uid`                BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    `status`             TINYINT         NOT NULL DEFAULT 1 COMMENT '1正常 2封禁 3注销',
    `created_at_unix`    BIGINT          NOT NULL,
    `last_login_at_unix` BIGINT          NOT NULL,
    PRIMARY KEY (`uid`)
) ENGINE=InnoDB AUTO_INCREMENT=10000000 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

CREATE TABLE IF NOT EXISTS `account_identity` (
    `id`              BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    `uid`             BIGINT UNSIGNED NOT NULL,
    `login_type`      TINYINT         NOT NULL COMMENT '1游客',
    `open_id`         VARCHAR(128)    NOT NULL,
    `sign_public_key` VARCHAR(64)     NOT NULL,
    `created_at_unix` BIGINT          NOT NULL,
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_type_openid` (`login_type`, `open_id`),
    KEY `idx_uid` (`uid`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

CREATE TABLE IF NOT EXISTS `account_credential` (
    `id`              VARCHAR(64)     NOT NULL,
    `uid`             BIGINT UNSIGNED NOT NULL,
    `login_type`      TINYINT         NOT NULL,
    `open_id`         VARCHAR(128)    NOT NULL,
    `device_id`       VARCHAR(128)    NOT NULL,
    `token_hash`      BINARY(32)      NOT NULL,
    `sign_public_key` VARCHAR(64)     NOT NULL,
    `created_at_unix` BIGINT          NOT NULL,
    `expires_at_unix` BIGINT          NOT NULL,
    PRIMARY KEY (`id`),
    KEY `idx_uid` (`uid`),
    KEY `idx_expires_at` (`expires_at_unix`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;
