-- MySQL 8.0. NULL-safe uniqueness for active shops; soft-deleted history remains.
ALTER TABLE shop DROP INDEX uk_user_client,
  ADD COLUMN live_client VARCHAR(64) GENERATED ALWAYS AS (IF(deleted_at IS NULL, api_client_id, NULL)) STORED,
  ADD UNIQUE INDEX shop_live_client (user_id, live_client),
  ADD COLUMN cred_key_id VARCHAR(32) NOT NULL DEFAULT '',
  ADD COLUMN ad_client_id_enc BLOB NULL,
  ADD COLUMN ad_client_secret_enc BLOB NULL,
  ADD COLUMN cloud_profile_json JSON NULL;
ALTER TABLE `order` ADD COLUMN parent_posting VARCHAR(64) NOT NULL DEFAULT '',
  ADD COLUMN fx_pair VARCHAR(16) NOT NULL DEFAULT '',
  ADD COLUMN fx_rate DECIMAL(18,8) NOT NULL DEFAULT 0,
  ADD COLUMN fx_date DATE NULL;
ALTER TABLE user_session ADD COLUMN used_refresh_hashes JSON NULL;
ALTER TABLE vip_plan ADD COLUMN level INT NOT NULL DEFAULT 0;
ALTER TABLE promotion_action ADD COLUMN user_id BIGINT UNSIGNED NOT NULL DEFAULT 0, ADD INDEX promotion_user (user_id);
ALTER TABLE promotion_action_product ADD COLUMN user_id BIGINT UNSIGNED NOT NULL DEFAULT 0, ADD INDEX promotion_product_user (user_id);
ALTER TABLE ad_campaign_product ADD COLUMN user_id BIGINT UNSIGNED NOT NULL DEFAULT 0, ADD INDEX ad_product_user (user_id);
ALTER TABLE ad_cpo_product ADD COLUMN user_id BIGINT UNSIGNED NOT NULL DEFAULT 0, ADD INDEX ad_cpo_user (user_id);
ALTER TABLE ozon_event ADD COLUMN payload_hash CHAR(64) NOT NULL DEFAULT '',
  ADD UNIQUE INDEX event_dedup (notify_id,event_type,payload_hash);
ALTER TABLE async_task ADD COLUMN lease_until DATETIME(3) NULL,
  ADD COLUMN lease_owner VARCHAR(64) NOT NULL DEFAULT '',
  ADD COLUMN trace_id VARCHAR(64) NOT NULL DEFAULT '',
  ADD COLUMN attempt INT NOT NULL DEFAULT 0,
  ADD INDEX task_status_lease (status,lease_until),
  ADD INDEX task_biz_status (biz,status,created_at);
ALTER TABLE async_task_item ADD COLUMN attempt INT NOT NULL DEFAULT 0,
  ADD COLUMN remote_id VARCHAR(120) NOT NULL DEFAULT '',
  ADD UNIQUE INDEX task_target (task_id,target_id);
ALTER TABLE outbox ADD COLUMN task_id VARCHAR(40) NOT NULL DEFAULT '',
  ADD COLUMN available_at DATETIME(3) NULL,
  ADD COLUMN published_at DATETIME(3) NULL;
ALTER TABLE idempotency ADD COLUMN request_hash CHAR(64) NOT NULL DEFAULT '',
  ADD COLUMN http_status INT NOT NULL DEFAULT 200,
  ADD INDEX idem_expire (expire_at);
-- Tenant ownership is part of external procurement order identity.
ALTER TABLE purchase_order DROP INDEX uk_platform_order, ADD UNIQUE INDEX purchase_tenant_order (user_id,platform,order_no);

CREATE TABLE sync_cursor (
  id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
  shop_id BIGINT UNSIGNED NOT NULL,
  resource VARCHAR(64) NOT NULL,
  `cursor` TEXT NOT NULL,
  updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  UNIQUE INDEX sync_cursor_resource (shop_id,resource)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
CREATE TABLE scheduled_run (
  id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
  `key` VARCHAR(160) NOT NULL,
  created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  UNIQUE INDEX scheduled_run_key (`key`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
CREATE TABLE bean_hold (
  id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
  user_id BIGINT UNSIGNED NOT NULL,
  biz_id VARCHAR(64) NOT NULL,
  amount BIGINT NOT NULL,
  state VARCHAR(24) NOT NULL,
  created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  UNIQUE INDEX bean_hold_biz (biz_id), INDEX bean_hold_user (user_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
CREATE TABLE refresh_history (
  id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
  session_id VARCHAR(32) NOT NULL,
  token_hash CHAR(64) NOT NULL,
  expires_at DATETIME(3) NOT NULL,
  UNIQUE INDEX refresh_history_token (token_hash), INDEX refresh_history_expiry (expires_at), INDEX refresh_history_session (session_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
CREATE TABLE shop_lease (
  shop_id BIGINT UNSIGNED PRIMARY KEY,
  owner VARCHAR(64) NOT NULL DEFAULT '',
  expires_at DATETIME(3) NOT NULL,
  INDEX shop_lease_expiry (expires_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
CREATE TABLE payment_receipt (
  id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
  trade_no VARCHAR(80) NOT NULL,
  pay_no VARCHAR(40) NOT NULL,
  created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  UNIQUE INDEX receipt_trade (trade_no), UNIQUE INDEX receipt_pay (pay_no)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
