ALTER TABLE admin_user ADD COLUMN distributor_id BIGINT UNSIGNED NOT NULL DEFAULT 0, ADD INDEX admin_distributor(distributor_id);
