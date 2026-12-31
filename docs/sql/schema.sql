-- schema.sql  (generated from docs/05-数据库设计.md)
-- MySQL 8.0 / utf8mb4 / InnoDB
SET NAMES utf8mb4;

CREATE TABLE `user` (
  id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
  mobile VARCHAR(20) NOT NULL DEFAULT '',
  email VARCHAR(120) NOT NULL DEFAULT '',
  password_hash VARCHAR(120) NOT NULL,
  nickname VARCHAR(60) NOT NULL DEFAULT '',
  avatar VARCHAR(255) NOT NULL DEFAULT '',
  invite_code VARCHAR(16) NOT NULL DEFAULT '',
  referrer_id BIGINT UNSIGNED NOT NULL DEFAULT 0,
  vip_level TINYINT NOT NULL DEFAULT 0,          -- 0 未开通 1 试用 2 小月卡 3 月卡 4 季卡 5 年卡 6 联合
  vip_expire_at DATETIME NULL,
  bean BIGINT NOT NULL DEFAULT 0,                -- 毛豆余额
  daily_listing_quota INT NOT NULL DEFAULT 0,    -- 每日上品额度（按套餐下发）
  status TINYINT NOT NULL DEFAULT 1,
  last_login_at DATETIME NULL,
  created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  deleted_at DATETIME(3) NULL,
  UNIQUE KEY uk_mobile (mobile),
  UNIQUE KEY uk_invite (invite_code),
  KEY idx_referrer (referrer_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE user_device (
  id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
  user_id BIGINT UNSIGNED NOT NULL,
  device_id VARCHAR(64) NOT NULL,
  device_name VARCHAR(80) NOT NULL DEFAULT '',
  ip VARCHAR(45) NOT NULL DEFAULT '',
  ua VARCHAR(255) NOT NULL DEFAULT '',
  last_active_at DATETIME NULL,
  created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  UNIQUE KEY uk_user_device (user_id, device_id),
  KEY idx_user (user_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE user_session (
  id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
  user_id BIGINT UNSIGNED NOT NULL,
  session_id CHAR(32) NOT NULL,
  act_as_user_id BIGINT UNSIGNED NOT NULL DEFAULT 0,
  device_id VARCHAR(64) NOT NULL DEFAULT '',
  ip VARCHAR(45) NOT NULL DEFAULT '',
  refresh_token_hash CHAR(64) NOT NULL,
  refresh_expire_at DATETIME NOT NULL,
  revoked_at DATETIME NULL,
  created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  UNIQUE KEY uk_session (session_id),
  KEY idx_user (user_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE delegation (            -- 子账号委托
  id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
  owner_user_id BIGINT UNSIGNED NOT NULL,
  member_user_id BIGINT UNSIGNED NOT NULL,
  role TINYINT NOT NULL DEFAULT 1,    -- 1 只读 2 运营 3 管理员
  status TINYINT NOT NULL DEFAULT 1,
  created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  UNIQUE KEY uk_pair (owner_user_id, member_user_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE sms_code (
  id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
  scene VARCHAR(32) NOT NULL,         -- login/register/reset/device/withdraw
  target VARCHAR(64) NOT NULL,
  code_hash CHAR(64) NOT NULL,
  ip VARCHAR(45) NOT NULL DEFAULT '',
  expire_at DATETIME NOT NULL,
  used_at DATETIME NULL,
  created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  KEY idx_target_scene (target, scene, created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE shop (
  id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
  user_id BIGINT UNSIGNED NOT NULL,
  name VARCHAR(120) NOT NULL,
  platform ENUM('ozon','wb') NOT NULL DEFAULT 'ozon',
  api_client_id VARCHAR(64) NOT NULL DEFAULT '',
  api_key_enc VARBINARY(512) NOT NULL,            -- AES-256-GCM
  api_key_safe VARCHAR(40) NOT NULL DEFAULT '',   -- 掩码展示
  api_status TINYINT NOT NULL DEFAULT 1,          -- 1 正常 0 禁用 2 未知
  api_expires_at DATETIME NULL,
  cookie_enc MEDIUMBLOB NULL,
  cookie_status TINYINT NOT NULL DEFAULT 0,
  notify_id VARCHAR(64) NOT NULL DEFAULT '',
  notify_enabled TINYINT NOT NULL DEFAULT 0,
  currency CHAR(3) NOT NULL DEFAULT 'RUB',
  balance DECIMAL(18,4) NOT NULL DEFAULT 0,
  product_limit INT NOT NULL DEFAULT 0,
  is_default TINYINT NOT NULL DEFAULT 0,
  group_id BIGINT UNSIGNED NOT NULL DEFAULT 0,
  watermark_id BIGINT UNSIGNED NOT NULL DEFAULT 0,
  cloud_wh_enabled TINYINT NOT NULL DEFAULT 0,
  remark VARCHAR(255) NOT NULL DEFAULT '',
  block_type VARCHAR(32) NOT NULL DEFAULT '',     -- company_blocked / api_blocked
  created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  deleted_at DATETIME(3) NULL,
  UNIQUE KEY uk_user_client (user_id, api_client_id, deleted_at),
  KEY idx_user (user_id),
  KEY idx_group (group_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE shop_group (
  id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
  user_id BIGINT UNSIGNED NOT NULL,
  name VARCHAR(80) NOT NULL,
  default_stock INT NOT NULL DEFAULT 0,
  is_default TINYINT NOT NULL DEFAULT 0,
  auto_stock_enabled TINYINT NOT NULL DEFAULT 0,
  remark VARCHAR(255) NOT NULL DEFAULT '',
  created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE shop_group_member (
  id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
  group_id BIGINT UNSIGNED NOT NULL,
  shop_id BIGINT UNSIGNED NOT NULL,
  UNIQUE KEY uk_gm (group_id, shop_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE shop_warehouse (
  id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
  shop_id BIGINT UNSIGNED NOT NULL,
  warehouse_id BIGINT UNSIGNED NOT NULL,   -- Ozon warehouse_id
  name VARCHAR(120) NOT NULL DEFAULT '',
  warehouse_type VARCHAR(32) NOT NULL DEFAULT '',  -- fbs/rfbs/ogl/fbp
  is_default TINYINT NOT NULL DEFAULT 0,
  synced_at DATETIME NULL,
  UNIQUE KEY uk_shop_wh (shop_id, warehouse_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE shop_check_log (
  id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
  shop_id BIGINT UNSIGNED NOT NULL,
  check_type ENUM('api','cookie','notify','balance','limit') NOT NULL,
  ok TINYINT NOT NULL,
  message VARCHAR(500) NOT NULL DEFAULT '',
  raw_json JSON NULL,
  created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  KEY idx_shop_type_time (shop_id, check_type, created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE product (
  id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
  user_id BIGINT UNSIGNED NOT NULL,
  shop_id BIGINT UNSIGNED NOT NULL,
  ozon_product_id BIGINT UNSIGNED NOT NULL DEFAULT 0,
  offer_id VARCHAR(120) NOT NULL DEFAULT '',
  name VARCHAR(500) NOT NULL DEFAULT '',
  primary_image VARCHAR(500) NOT NULL DEFAULT '',
  category_id BIGINT UNSIGNED NOT NULL DEFAULT 0,
  category_name VARCHAR(200) NOT NULL DEFAULT '',
  status VARCHAR(32) NOT NULL DEFAULT 'created',
  -- selling / ready_to_sell / errors / errors_nosku / not_selling / archived / created
  archived TINYINT NOT NULL DEFAULT 0,
  archive_reason VARCHAR(255) NOT NULL DEFAULT '',
  price DECIMAL(18,4) NOT NULL DEFAULT 0,
  old_price DECIMAL(18,4) NOT NULL DEFAULT 0,
  min_price DECIMAL(18,4) NOT NULL DEFAULT 0,
  promo_price DECIMAL(18,4) NOT NULL DEFAULT 0,
  stock INT NOT NULL DEFAULT 0,
  weight_g INT NOT NULL DEFAULT 0,
  depth_mm INT NOT NULL DEFAULT 0,
  width_mm INT NOT NULL DEFAULT 0,
  height_mm INT NOT NULL DEFAULT 0,
  currency CHAR(3) NOT NULL DEFAULT 'RUB',
  commission_rate DECIMAL(6,4) NOT NULL DEFAULT 0,
  sku_count INT NOT NULL DEFAULT 0,
  attributes_json JSON NULL,
  images_json JSON NULL,
  source_price DECIMAL(18,4) NOT NULL DEFAULT 0,   -- 采购价 CNY
  source_url VARCHAR(500) NOT NULL DEFAULT '',
  source_express VARCHAR(80) NOT NULL DEFAULT '',
  source_express_no VARCHAR(80) NOT NULL DEFAULT '',
  source_remark VARCHAR(255) NOT NULL DEFAULT '',
  has_error TINYINT NOT NULL DEFAULT 0,
  error_msg VARCHAR(500) NOT NULL DEFAULT '',
  visibility VARCHAR(32) NOT NULL DEFAULT 'VISIBLE',
  ozon_created_at DATETIME NULL,
  synced_at DATETIME NULL,
  created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  deleted_at DATETIME(3) NULL,
  UNIQUE KEY uk_shop_offer (shop_id, offer_id),
  KEY idx_user_status (user_id, status),
  KEY idx_shop_status (shop_id, status),
  KEY idx_ozon_pid (ozon_product_id),
  KEY idx_category (category_id),
  KEY idx_created (created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE product_sku (
  id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
  product_id BIGINT UNSIGNED NOT NULL,
  shop_id BIGINT UNSIGNED NOT NULL,
  ozon_sku BIGINT UNSIGNED NOT NULL DEFAULT 0,
  offer_id VARCHAR(120) NOT NULL DEFAULT '',
  barcode VARCHAR(64) NOT NULL DEFAULT '',
  price DECIMAL(18,4) NOT NULL DEFAULT 0,
  old_price DECIMAL(18,4) NOT NULL DEFAULT 0,
  stock INT NOT NULL DEFAULT 0,
  weight_g INT NOT NULL DEFAULT 0,
  images_json JSON NULL,
  attributes_json JSON NULL,
  created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  KEY idx_product (product_id),
  KEY idx_sku (ozon_sku)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE collect_item (            -- 采集箱
  id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
  user_id BIGINT UNSIGNED NOT NULL,
  platform VARCHAR(24) NOT NULL,       -- 1688/taobao/tmall/pdd/jd/aliexpress/amazon/ozon
  item_id VARCHAR(120) NOT NULL DEFAULT '',
  title VARCHAR(500) NOT NULL DEFAULT '',
  cover_image VARCHAR(500) NOT NULL DEFAULT '',
  price DECIMAL(18,4) NOT NULL DEFAULT 0,
  sku_count INT NOT NULL DEFAULT 0,
  detail_json JSON NULL,               -- 采集到的原始结构
  remark VARCHAR(255) NOT NULL DEFAULT '',
  is_imported TINYINT NOT NULL DEFAULT 0,
  draft_id BIGINT UNSIGNED NOT NULL DEFAULT 0,
  created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  KEY idx_user_platform (user_id, platform),
  KEY idx_imported (is_imported)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE collect_draft (
  id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
  user_id BIGINT UNSIGNED NOT NULL,
  collect_id BIGINT UNSIGNED NOT NULL DEFAULT 0,
  shop_ids JSON NULL,
  payload_json JSON NOT NULL,          -- 类目/属性/价格/图片/货号 等草稿
  status TINYINT NOT NULL DEFAULT 0,   -- 0 草稿 1 已提交
  created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE favorite_item (           -- 收藏夹
  id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
  user_id BIGINT UNSIGNED NOT NULL,
  platform VARCHAR(24) NOT NULL DEFAULT 'ozon',
  item_id VARCHAR(120) NOT NULL DEFAULT '',
  title VARCHAR(500) NOT NULL DEFAULT '',
  image VARCHAR(500) NOT NULL DEFAULT '',
  price DECIMAL(18,4) NOT NULL DEFAULT 0,
  payload_json JSON NULL,
  is_imported TINYINT NOT NULL DEFAULT 0,
  created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  KEY idx_user (user_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE import_log (              -- 上架记录 / 上架任务
  id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
  user_id BIGINT UNSIGNED NOT NULL,
  batch_no VARCHAR(40) NOT NULL DEFAULT '',
  shop_id BIGINT UNSIGNED NOT NULL,
  title VARCHAR(500) NOT NULL DEFAULT '',
  primary_image VARCHAR(500) NOT NULL DEFAULT '',
  offer_id VARCHAR(120) NOT NULL DEFAULT '',
  sku_count INT NOT NULL DEFAULT 0,
  source_sku VARCHAR(120) NOT NULL DEFAULT '',
  price DECIMAL(18,4) NOT NULL DEFAULT 0,
  old_price DECIMAL(18,4) NOT NULL DEFAULT 0,
  import_type ENUM('api','cookie','plugin') NOT NULL DEFAULT 'api',
  import_status VARCHAR(24) NOT NULL DEFAULT 'pending',
  -- pending/processing/success/partial/failed
  progress TINYINT NOT NULL DEFAULT 0,
  fail_reason VARCHAR(500) NOT NULL DEFAULT '',
  ozon_task_id VARCHAR(64) NOT NULL DEFAULT '',
  task_id VARCHAR(40) NOT NULL DEFAULT '',
  created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  KEY idx_user_time (user_id, created_at),
  KEY idx_shop (shop_id),
  KEY idx_status (import_status)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE import_log_item (
  id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
  import_log_id BIGINT UNSIGNED NOT NULL,
  sku VARCHAR(120) NOT NULL DEFAULT '',
  offer_id VARCHAR(120) NOT NULL DEFAULT '',
  price DECIMAL(18,4) NOT NULL DEFAULT 0,
  status TINYINT NOT NULL DEFAULT 0,
  message VARCHAR(500) NOT NULL DEFAULT '',
  raw_json JSON NULL,
  KEY idx_log (import_log_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE patrol_item (             -- 跟卖巡查
  id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
  user_id BIGINT UNSIGNED NOT NULL,
  shop_id BIGINT UNSIGNED NOT NULL,
  product_id BIGINT UNSIGNED NOT NULL DEFAULT 0,
  sku VARCHAR(120) NOT NULL DEFAULT '',
  name VARCHAR(500) NOT NULL DEFAULT '',
  image VARCHAR(500) NOT NULL DEFAULT '',
  price DECIMAL(18,4) NOT NULL DEFAULT 0,
  follow_low_price DECIMAL(18,4) NOT NULL DEFAULT 0,
  follow_high_price DECIMAL(18,4) NOT NULL DEFAULT 0,
  follow_count INT NOT NULL DEFAULT 0,
  kick_count INT NOT NULL DEFAULT 0,
  last_patrol_at DATETIME NULL,
  created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  UNIQUE KEY uk_shop_sku (shop_id, sku),
  KEY idx_user (user_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE patrol_task (
  id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
  user_id BIGINT UNSIGNED NOT NULL,
  task_id VARCHAR(40) NOT NULL,
  mode ENUM('batch','single') NOT NULL DEFAULT 'batch',
  kick_mode ENUM('instant','next_day') NOT NULL DEFAULT 'instant',
  total INT NOT NULL DEFAULT 0,
  done INT NOT NULL DEFAULT 0,
  status ENUM('waiting','running','success','failed','stopped') NOT NULL DEFAULT 'waiting',
  result_json JSON NULL,
  created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  finished_at DATETIME NULL,
  KEY idx_user_time (user_id, created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE `order` (
  id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
  user_id BIGINT UNSIGNED NOT NULL,
  shop_id BIGINT UNSIGNED NOT NULL,
  posting_number VARCHAR(64) NOT NULL,
  order_number VARCHAR(64) NOT NULL DEFAULT '',
  order_id BIGINT UNSIGNED NOT NULL DEFAULT 0,
  mode ENUM('fbs','rfbs','fbp','fbo') NOT NULL DEFAULT 'fbs',
  status VARCHAR(40) NOT NULL DEFAULT '',
  substatus VARCHAR(60) NOT NULL DEFAULT '',
  cancel_reason_id INT NOT NULL DEFAULT 0,
  cancel_reason VARCHAR(255) NOT NULL DEFAULT '',
  cancel_by VARCHAR(24) NOT NULL DEFAULT '',      -- buyer/seller/ozon
  customer_id BIGINT UNSIGNED NOT NULL DEFAULT 0,
  customer_name VARCHAR(120) NOT NULL DEFAULT '',
  customer_phone VARCHAR(40) NOT NULL DEFAULT '',
  customer_address JSON NULL,
  warehouse_id BIGINT UNSIGNED NOT NULL DEFAULT 0,
  warehouse_name VARCHAR(120) NOT NULL DEFAULT '',
  delivery_method_id BIGINT UNSIGNED NOT NULL DEFAULT 0,
  delivery_method_name VARCHAR(160) NOT NULL DEFAULT '',
  tracking_number VARCHAR(80) NOT NULL DEFAULT '',
  color_tag VARCHAR(24) NOT NULL DEFAULT '',
  is_arbitration TINYINT NOT NULL DEFAULT 0,
  is_quality_check TINYINT NOT NULL DEFAULT 0,
  amount DECIMAL(18,4) NOT NULL DEFAULT 0,        -- 订单金额
  currency CHAR(3) NOT NULL DEFAULT 'RUB',
  commission DECIMAL(18,4) NOT NULL DEFAULT 0,    -- 平台佣金
  logistics_fee DECIMAL(18,4) NOT NULL DEFAULT 0,
  other_fee DECIMAL(18,4) NOT NULL DEFAULT 0,
  profit DECIMAL(18,4) NOT NULL DEFAULT 0,
  source_cost DECIMAL(18,4) NOT NULL DEFAULT 0,   -- 采购成本
  remark VARCHAR(500) NOT NULL DEFAULT '',
  in_process_at DATETIME NULL,
  ship_at DATETIME NULL,
  delivered_at DATETIME NULL,
  canceled_at DATETIME NULL,
  synced_at DATETIME NULL,
  created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  UNIQUE KEY uk_shop_posting (shop_id, posting_number),
  KEY idx_user_status (user_id, status),
  KEY idx_shop_time (shop_id, in_process_at),
  KEY idx_tracking (tracking_number)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE order_item (
  id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
  order_id BIGINT UNSIGNED NOT NULL,
  shop_id BIGINT UNSIGNED NOT NULL,
  ozon_sku BIGINT UNSIGNED NOT NULL DEFAULT 0,
  offer_id VARCHAR(120) NOT NULL DEFAULT '',
  name VARCHAR(500) NOT NULL DEFAULT '',
  image VARCHAR(500) NOT NULL DEFAULT '',
  quantity INT NOT NULL DEFAULT 1,
  price DECIMAL(18,4) NOT NULL DEFAULT 0,
  currency CHAR(3) NOT NULL DEFAULT 'RUB',
  commission DECIMAL(18,4) NOT NULL DEFAULT 0,
  source_url VARCHAR(500) NOT NULL DEFAULT '',
  source_price DECIMAL(18,4) NOT NULL DEFAULT 0,
  source_express_no VARCHAR(80) NOT NULL DEFAULT '',
  source_remark VARCHAR(255) NOT NULL DEFAULT '',
  KEY idx_order (order_id),
  KEY idx_sku (ozon_sku)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE order_color_tag (
  id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
  user_id BIGINT UNSIGNED NOT NULL,
  name VARCHAR(40) NOT NULL,
  color VARCHAR(16) NOT NULL DEFAULT '#1677ff',
  sort INT NOT NULL DEFAULT 0
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE customer_mark (           -- 买家黑名单
  id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
  user_id BIGINT UNSIGNED NOT NULL,
  customer_id BIGINT UNSIGNED NOT NULL,
  customer_name VARCHAR(120) NOT NULL DEFAULT '',
  reasons JSON NULL,
  remark VARCHAR(255) NOT NULL DEFAULT '',
  created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  UNIQUE KEY uk_user_customer (user_id, customer_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE order_message_template (
  id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
  user_id BIGINT UNSIGNED NOT NULL,
  code VARCHAR(40) NOT NULL DEFAULT '',
  msg_type VARCHAR(40) NOT NULL DEFAULT '',
  content_ru TEXT NOT NULL,
  content_zh TEXT NULL,
  shop_ids JSON NULL,
  auto_send TINYINT NOT NULL DEFAULT 0,
  updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  UNIQUE KEY uk_user_code (user_id, code)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE order_message_record (
  id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
  user_id BIGINT UNSIGNED NOT NULL,
  shop_id BIGINT UNSIGNED NOT NULL,
  posting_number VARCHAR(64) NOT NULL DEFAULT '',
  template_code VARCHAR(40) NOT NULL DEFAULT '',
  content_ru TEXT NOT NULL,
  status TINYINT NOT NULL DEFAULT 0,        -- 0 待发 1 成功 2 失败
  send_type ENUM('manual','auto') NOT NULL DEFAULT 'manual',
  fail_reason VARCHAR(500) NOT NULL DEFAULT '',
  sent_at DATETIME NULL,
  created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  KEY idx_user_time (user_id, created_at),
  KEY idx_posting (posting_number)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE refund (
  id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
  user_id BIGINT UNSIGNED NOT NULL,
  shop_id BIGINT UNSIGNED NOT NULL,
  return_number VARCHAR(64) NOT NULL,
  posting_number VARCHAR(64) NOT NULL DEFAULT '',
  state VARCHAR(40) NOT NULL DEFAULT '',
  reason VARCHAR(255) NOT NULL DEFAULT '',
  customer_name VARCHAR(120) NOT NULL DEFAULT '',
  comment TEXT NULL,
  images_json JSON NULL,
  amount DECIMAL(18,4) NOT NULL DEFAULT 0,
  refund_ratio DECIMAL(6,4) NOT NULL DEFAULT 0,
  action TINYINT NOT NULL DEFAULT 0,        -- 0 未处理 1 同意 2 拒绝 3 部分 4 全额
  action_remark VARCHAR(500) NOT NULL DEFAULT '',
  acted_at DATETIME NULL,
  created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  UNIQUE KEY uk_shop_return (shop_id, return_number),
  KEY idx_user_state (user_id, state)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE ogl_carriage (            -- OGL 发运单
  id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
  user_id BIGINT UNSIGNED NOT NULL,
  shop_id BIGINT UNSIGNED NOT NULL,
  carriage_id BIGINT UNSIGNED NOT NULL DEFAULT 0,
  warehouse_id BIGINT UNSIGNED NOT NULL DEFAULT 0,
  warehouse_name VARCHAR(120) NOT NULL DEFAULT '',
  status VARCHAR(40) NOT NULL DEFAULT '',
  print_status TINYINT NOT NULL DEFAULT 0,
  containers_count INT NOT NULL DEFAULT 0,
  postings_count INT NOT NULL DEFAULT 0,
  departure_date DATE NULL,
  delivery_method_id BIGINT UNSIGNED NOT NULL DEFAULT 0,
  vehicle_json JSON NULL,
  pass_json JSON NULL,
  docs_json JSON NULL,
  created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  KEY idx_user_time (user_id, created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE forecast (                -- 贴单/预报
  id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
  user_id BIGINT UNSIGNED NOT NULL,
  shop_id BIGINT UNSIGNED NOT NULL,
  posting_number VARCHAR(64) NOT NULL DEFAULT '',
  forecast_no VARCHAR(64) NOT NULL DEFAULT '',
  fulfillment ENUM('purchase_direct','stock_direct','cloud_wh') NOT NULL,
  target_warehouse VARCHAR(120) NOT NULL DEFAULT '',
  express_no VARCHAR(80) NOT NULL DEFAULT '',
  items_json JSON NULL,
  status VARCHAR(24) NOT NULL DEFAULT 'pending',
  remark VARCHAR(255) NOT NULL DEFAULT '',
  fail_reason VARCHAR(500) NOT NULL DEFAULT '',
  created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  KEY idx_user_time (user_id, created_at),
  KEY idx_posting (posting_number)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE promotion_action (
  id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
  shop_id BIGINT UNSIGNED NOT NULL,
  action_id BIGINT UNSIGNED NOT NULL,
  title VARCHAR(255) NOT NULL DEFAULT '',
  action_type VARCHAR(40) NOT NULL DEFAULT '',
  discount_type VARCHAR(40) NOT NULL DEFAULT '',
  status VARCHAR(24) NOT NULL DEFAULT '',
  date_start DATETIME NULL,
  date_end DATETIME NULL,
  participating_count INT NOT NULL DEFAULT 0,
  potential_count INT NOT NULL DEFAULT 0,
  raw_json JSON NULL,
  synced_at DATETIME NULL,
  UNIQUE KEY uk_shop_action (shop_id, action_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE promotion_action_product (
  id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
  shop_id BIGINT UNSIGNED NOT NULL,
  action_id BIGINT UNSIGNED NOT NULL,
  product_id BIGINT UNSIGNED NOT NULL DEFAULT 0,
  offer_id VARCHAR(120) NOT NULL DEFAULT '',
  price DECIMAL(18,4) NOT NULL DEFAULT 0,
  action_price DECIMAL(18,4) NOT NULL DEFAULT 0,
  add_mode VARCHAR(24) NOT NULL DEFAULT 'manual',  -- manual/auto/plugin
  state TINYINT NOT NULL DEFAULT 0,
  KEY idx_action (action_id),
  KEY idx_shop_offer (shop_id, offer_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE promotion_auto_add (      -- 自动添加促销规则
  id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
  user_id BIGINT UNSIGNED NOT NULL,
  shop_id BIGINT UNSIGNED NOT NULL,
  enabled TINYINT NOT NULL DEFAULT 1,
  discount_max DECIMAL(6,4) NOT NULL DEFAULT 0,
  price_min DECIMAL(18,4) NOT NULL DEFAULT 0,
  price_max DECIMAL(18,4) NOT NULL DEFAULT 0,
  rating_min DECIMAL(4,2) NOT NULL DEFAULT 0,
  category_ids JSON NULL,
  updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE auto_delete_config (      -- 自动删促销开关
  id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
  user_id BIGINT UNSIGNED NOT NULL,
  shop_id BIGINT UNSIGNED NOT NULL,
  enabled TINYINT NOT NULL DEFAULT 0,
  UNIQUE KEY uk_shop (shop_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE ad_campaign (
  id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
  user_id BIGINT UNSIGNED NOT NULL,
  shop_id BIGINT UNSIGNED NOT NULL,
  campaign_id VARCHAR(40) NOT NULL,
  title VARCHAR(255) NOT NULL DEFAULT '',
  state VARCHAR(24) NOT NULL DEFAULT '',
  placement VARCHAR(60) NOT NULL DEFAULT '',
  strategy VARCHAR(60) NOT NULL DEFAULT '',
  weekly_budget DECIMAL(18,4) NOT NULL DEFAULT 0,
  budget_period VARCHAR(24) NOT NULL DEFAULT '',
  from_date DATE NULL,
  raw_json JSON NULL,
  synced_at DATETIME NULL,
  UNIQUE KEY uk_shop_campaign (shop_id, campaign_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE ad_campaign_product (
  id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
  shop_id BIGINT UNSIGNED NOT NULL,
  campaign_id VARCHAR(40) NOT NULL,
  ozon_sku BIGINT UNSIGNED NOT NULL DEFAULT 0,
  offer_id VARCHAR(120) NOT NULL DEFAULT '',
  name VARCHAR(500) NOT NULL DEFAULT '',
  image VARCHAR(500) NOT NULL DEFAULT '',
  price DECIMAL(18,4) NOT NULL DEFAULT 0,
  bid DECIMAL(18,4) NOT NULL DEFAULT 0,
  competitive_bid DECIMAL(18,4) NOT NULL DEFAULT 0,
  enabled TINYINT NOT NULL DEFAULT 1,
  KEY idx_campaign (campaign_id),
  KEY idx_sku (ozon_sku)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE ad_cpo_product (          -- CPO（按订单付费）
  id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
  shop_id BIGINT UNSIGNED NOT NULL,
  ozon_sku BIGINT UNSIGNED NOT NULL DEFAULT 0,
  offer_id VARCHAR(120) NOT NULL DEFAULT '',
  enabled TINYINT NOT NULL DEFAULT 0,
  bid DECIMAL(18,4) NOT NULL DEFAULT 0,
  updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  KEY idx_shop_sku (shop_id, ozon_sku)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE ad_strategy (             -- 分时策略
  id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
  user_id BIGINT UNSIGNED NOT NULL,
  title VARCHAR(120) NOT NULL,
  enabled TINYINT NOT NULL DEFAULT 1,
  slots JSON NOT NULL,                 -- [{"from":"00:00","to":"08:00","factor":0.8,"off":false}]
  created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE ad_strategy_campaign (
  id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
  strategy_id BIGINT UNSIGNED NOT NULL,
  shop_id BIGINT UNSIGNED NOT NULL,
  campaign_id VARCHAR(40) NOT NULL,
  base_bid_json JSON NULL,
  UNIQUE KEY uk_sc (strategy_id, shop_id, campaign_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE ad_strategy_log (
  id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
  strategy_id BIGINT UNSIGNED NOT NULL,
  shop_id BIGINT UNSIGNED NOT NULL,
  campaign_id VARCHAR(40) NOT NULL DEFAULT '',
  slot_index INT NOT NULL DEFAULT 0,
  action VARCHAR(24) NOT NULL DEFAULT '',    -- bid/enable/disable
  before_json JSON NULL,
  after_json JSON NULL,
  ok TINYINT NOT NULL DEFAULT 1,
  message VARCHAR(500) NOT NULL DEFAULT '',
  created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  KEY idx_strategy_time (strategy_id, created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE ad_stat_daily (
  id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
  shop_id BIGINT UNSIGNED NOT NULL,
  campaign_id VARCHAR(40) NOT NULL DEFAULT '',
  ozon_sku BIGINT UNSIGNED NOT NULL DEFAULT 0,
  stat_date DATE NOT NULL,
  impressions BIGINT NOT NULL DEFAULT 0,
  clicks BIGINT NOT NULL DEFAULT 0,
  spend DECIMAL(18,4) NOT NULL DEFAULT 0,
  orders INT NOT NULL DEFAULT 0,
  orders_amount DECIMAL(18,4) NOT NULL DEFAULT 0,
  add_to_cart INT NOT NULL DEFAULT 0,
  ctr DECIMAL(8,4) NOT NULL DEFAULT 0,
  cpc DECIMAL(18,4) NOT NULL DEFAULT 0,
  UNIQUE KEY uk_dim (shop_id, campaign_id, ozon_sku, stat_date)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE sel_product (             -- 榜单商品宽表（可落 ClickHouse）
  id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
  ozon_sku BIGINT UNSIGNED NOT NULL DEFAULT 0,
  product_id BIGINT UNSIGNED NOT NULL DEFAULT 0,
  title VARCHAR(500) NOT NULL DEFAULT '',
  image VARCHAR(500) NOT NULL DEFAULT '',
  category_id BIGINT UNSIGNED NOT NULL DEFAULT 0,
  category_name VARCHAR(200) NOT NULL DEFAULT '',
  brand VARCHAR(120) NOT NULL DEFAULT '',
  price DECIMAL(18,4) NOT NULL DEFAULT 0,
  sold_count INT NOT NULL DEFAULT 0,
  sold_sum DECIMAL(18,4) NOT NULL DEFAULT 0,
  sales_dynamics DECIMAL(8,4) NOT NULL DEFAULT 0,
  qty_view_pdp INT NOT NULL DEFAULT 0,
  avg_orders_on_acc_days DECIMAL(10,2) NOT NULL DEFAULT 0,
  avg_gmv_on_acc_days DECIMAL(18,4) NOT NULL DEFAULT 0,
  click_rate DECIMAL(8,4) NOT NULL DEFAULT 0,
  conv_to_cart_pdp DECIMAL(8,4) NOT NULL DEFAULT 0,
  conv_to_cart_search DECIMAL(8,4) NOT NULL DEFAULT 0,
  conv_view_to_order DECIMAL(8,4) NOT NULL DEFAULT 0,
  sales_schema VARCHAR(32) NOT NULL DEFAULT '',
  avg_delivery_days INT NOT NULL DEFAULT 0,
  volume DECIMAL(12,2) NOT NULL DEFAULT 0,
  weight_g INT NOT NULL DEFAULT 0,
  accessibility VARCHAR(32) NOT NULL DEFAULT '',
  blocked_by_seller TINYINT NOT NULL DEFAULT 0,
  ozon_create_date DATE NULL,
  stat_date DATE NOT NULL,
  UNIQUE KEY uk_sku_date (ozon_sku, stat_date),
  KEY idx_date_sold (stat_date, sold_count),
  KEY idx_category (category_id, stat_date)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE sel_category (
  id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
  category_id BIGINT UNSIGNED NOT NULL,
  name VARCHAR(200) NOT NULL DEFAULT '',
  parent_id BIGINT UNSIGNED NOT NULL DEFAULT 0,
  stat_date DATE NOT NULL,
  sales INT NOT NULL DEFAULT 0,
  sales_amount DECIMAL(18,4) NOT NULL DEFAULT 0,
  gmv_growth DECIMAL(8,4) NOT NULL DEFAULT 0,
  avg_price DECIMAL(18,4) NOT NULL DEFAULT 0,
  total_sellers INT NOT NULL DEFAULT 0,
  total_brands INT NOT NULL DEFAULT 0,
  brand_rate DECIMAL(8,4) NOT NULL DEFAULT 0,
  fbs_rate DECIMAL(8,4) NOT NULL DEFAULT 0,
  return_rate DECIMAL(8,4) NOT NULL DEFAULT 0,
  leader_rate DECIMAL(8,4) NOT NULL DEFAULT 0,
  UNIQUE KEY uk_cate_date (category_id, stat_date),
  KEY idx_parent (parent_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE sel_keyword (
  id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
  keyword VARCHAR(200) NOT NULL,
  translation VARCHAR(200) NOT NULL DEFAULT '',
  lang CHAR(2) NOT NULL DEFAULT 'ru',
  search_volume INT NOT NULL DEFAULT 0,
  updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  UNIQUE KEY uk_kw (keyword)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE selection_follow (        -- 跟卖监控（选品侧）
  id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
  user_id BIGINT UNSIGNED NOT NULL,
  ozon_sku BIGINT UNSIGNED NOT NULL DEFAULT 0,
  product_id BIGINT UNSIGNED NOT NULL DEFAULT 0,
  source_shop VARCHAR(120) NOT NULL DEFAULT '',
  sell_price DECIMAL(18,4) NOT NULL DEFAULT 0,
  my_price DECIMAL(18,4) NOT NULL DEFAULT 0,
  my_old_price DECIMAL(18,4) NOT NULL DEFAULT 0,
  enabled TINYINT NOT NULL DEFAULT 1,
  created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  UNIQUE KEY uk_user_sku (user_id, ozon_sku)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE ali_account (             -- 1688 授权
  id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
  user_id BIGINT UNSIGNED NOT NULL,
  member_id VARCHAR(64) NOT NULL,
  resource_owner VARCHAR(120) NOT NULL DEFAULT '',
  access_token_enc VARBINARY(1024) NOT NULL,
  refresh_token_enc VARBINARY(1024) NOT NULL,
  refresh_expire_at DATETIME NULL,
  status TINYINT NOT NULL DEFAULT 1,
  created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  UNIQUE KEY uk_user_member (user_id, member_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE source_goods (            -- 货源库
  id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
  user_id BIGINT UNSIGNED NOT NULL,
  offer_id VARCHAR(120) NOT NULL DEFAULT '',   -- 与本店货号绑定
  title VARCHAR(500) NOT NULL DEFAULT '',
  platform VARCHAR(24) NOT NULL DEFAULT '1688',
  source_price DECIMAL(18,4) NOT NULL DEFAULT 0,
  seller_name VARCHAR(120) NOT NULL DEFAULT '',
  url VARCHAR(500) NOT NULL DEFAULT '',
  package_weight_g INT NOT NULL DEFAULT 0,
  remark VARCHAR(255) NOT NULL DEFAULT '',
  created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  UNIQUE KEY uk_user_offer (user_id, offer_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE purchase_order (
  id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
  user_id BIGINT UNSIGNED NOT NULL,
  platform VARCHAR(24) NOT NULL DEFAULT '1688',
  account_id BIGINT UNSIGNED NOT NULL DEFAULT 0,
  order_no VARCHAR(64) NOT NULL,
  seller_name VARCHAR(120) NOT NULL DEFAULT '',
  status VARCHAR(32) NOT NULL DEFAULT '',
  total_amount DECIMAL(18,4) NOT NULL DEFAULT 0,
  pay_amount DECIMAL(18,4) NOT NULL DEFAULT 0,
  logistics_no VARCHAR(80) NOT NULL DEFAULT '',
  logistics_company VARCHAR(80) NOT NULL DEFAULT '',
  order_time DATETIME NULL,
  synced_at DATETIME NULL,
  UNIQUE KEY uk_platform_order (platform, order_no),
  KEY idx_user_time (user_id, order_time)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE purchase_order_item (
  id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
  purchase_order_id BIGINT UNSIGNED NOT NULL,
  title VARCHAR(500) NOT NULL DEFAULT '',
  image VARCHAR(500) NOT NULL DEFAULT '',
  spec VARCHAR(200) NOT NULL DEFAULT '',
  quantity INT NOT NULL DEFAULT 0,
  price DECIMAL(18,4) NOT NULL DEFAULT 0,
  KEY idx_po (purchase_order_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE purchase_demand (         -- 采购需求
  id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
  user_id BIGINT UNSIGNED NOT NULL,
  shop_id BIGINT UNSIGNED NOT NULL,
  posting_number VARCHAR(64) NOT NULL DEFAULT '',
  order_item_id BIGINT UNSIGNED NOT NULL DEFAULT 0,
  offer_id VARCHAR(120) NOT NULL DEFAULT '',
  ozon_sku BIGINT UNSIGNED NOT NULL DEFAULT 0,
  title VARCHAR(500) NOT NULL DEFAULT '',
  image VARCHAR(500) NOT NULL DEFAULT '',
  source_id BIGINT UNSIGNED NOT NULL DEFAULT 0,
  source_price DECIMAL(18,4) NOT NULL DEFAULT 0,
  quantity INT NOT NULL DEFAULT 0,
  purchased_qty INT NOT NULL DEFAULT 0,
  cost DECIMAL(18,4) NOT NULL DEFAULT 0,
  status VARCHAR(24) NOT NULL DEFAULT 'pending',
  -- pending/partial/purchased/arrived/canceled
  purchase_order_id BIGINT UNSIGNED NOT NULL DEFAULT 0,
  linked_qty INT NOT NULL DEFAULT 0,
  created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  KEY idx_user_status (user_id, status),
  KEY idx_posting (posting_number)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE purchase_demand_link (
  id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
  demand_id BIGINT UNSIGNED NOT NULL,
  purchase_order_id BIGINT UNSIGNED NOT NULL,
  qty INT NOT NULL DEFAULT 0,
  amount DECIMAL(18,4) NOT NULL DEFAULT 0,
  created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  KEY idx_demand (demand_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE vip_plan (
  id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
  code VARCHAR(32) NOT NULL,
  name VARCHAR(60) NOT NULL,
  days INT NOT NULL DEFAULT 0,
  price DECIMAL(18,2) NOT NULL DEFAULT 0,
  origin_price DECIMAL(18,2) NOT NULL DEFAULT 0,
  join_wb TINYINT NOT NULL DEFAULT 0,
  listing_quota INT NOT NULL DEFAULT 0,        -- 每日上品数，0=不限
  device_limit INT NOT NULL DEFAULT 0,         -- 0=不限
  privileges JSON NULL,
  sort INT NOT NULL DEFAULT 0,
  status TINYINT NOT NULL DEFAULT 1,
  UNIQUE KEY uk_code (code)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE vip_code (
  id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
  code VARCHAR(24) NOT NULL,
  plan_code VARCHAR(32) NOT NULL,
  batch_no VARCHAR(40) NOT NULL DEFAULT '',
  status TINYINT NOT NULL DEFAULT 0,           -- 0 未用 1 已用 2 作废
  used_by BIGINT UNSIGNED NOT NULL DEFAULT 0,
  used_at DATETIME NULL,
  expire_at DATETIME NULL,
  UNIQUE KEY uk_code (code)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE vip_redeem_record (
  id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
  user_id BIGINT UNSIGNED NOT NULL,
  code VARCHAR(24) NOT NULL,
  type VARCHAR(24) NOT NULL,                   -- vip/union_vip/score_card
  plan_code VARCHAR(32) NOT NULL DEFAULT '',
  days INT NOT NULL DEFAULT 0,
  created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  KEY idx_user_time (user_id, created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE score_log (
  id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
  user_id BIGINT UNSIGNED NOT NULL,
  change_amount BIGINT NOT NULL,               -- 正负
  balance BIGINT NOT NULL,
  biz_type VARCHAR(32) NOT NULL,               -- ai_text/ai_image/ai_video/redeem/pay/referral
  biz_id VARCHAR(64) NOT NULL DEFAULT '',
  remark VARCHAR(255) NOT NULL DEFAULT '',
  created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  KEY idx_user_time (user_id, created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE pay_order (
  id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
  user_id BIGINT UNSIGNED NOT NULL,
  pay_no VARCHAR(40) NOT NULL,
  channel ENUM('wechat','alipay','card') NOT NULL,
  amount DECIMAL(18,2) NOT NULL,
  bean_amount BIGINT NOT NULL DEFAULT 0,
  status TINYINT NOT NULL DEFAULT 0,            -- 0 待支付 1 成功 2 失败 3 关闭
  third_trade_no VARCHAR(80) NOT NULL DEFAULT '',
  paid_at DATETIME NULL,
  expire_at DATETIME NULL,
  created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  UNIQUE KEY uk_pay_no (pay_no),
  KEY idx_user (user_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE ai_task (
  id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
  user_id BIGINT UNSIGNED NOT NULL,
  batch_no VARCHAR(40) NOT NULL DEFAULT '',
  type VARCHAR(32) NOT NULL,           -- goods_info/title/image/video/translate/listing
  status VARCHAR(24) NOT NULL DEFAULT 'pending',
  progress TINYINT NOT NULL DEFAULT 0,
  input_json JSON NULL,
  output_json JSON NULL,
  fee BIGINT NOT NULL DEFAULT 0,
  fail_reason VARCHAR(500) NOT NULL DEFAULT '',
  task_id VARCHAR(40) NOT NULL DEFAULT '',
  created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  KEY idx_user_time (user_id, created_at),
  KEY idx_batch (batch_no)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE media_record (
  id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
  user_id BIGINT UNSIGNED NOT NULL,
  type ENUM('image','video') NOT NULL,
  source VARCHAR(24) NOT NULL DEFAULT 'ai',   -- ai/upload/watermark
  url VARCHAR(500) NOT NULL DEFAULT '',
  thumb VARCHAR(500) NOT NULL DEFAULT '',
  meta_json JSON NULL,
  created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  KEY idx_user_time (user_id, created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE watermark_template (
  id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
  user_id BIGINT UNSIGNED NOT NULL,
  name VARCHAR(80) NOT NULL,
  type ENUM('text','image') NOT NULL,
  content VARCHAR(255) NOT NULL DEFAULT '',
  image_url VARCHAR(500) NOT NULL DEFAULT '',
  position TINYINT NOT NULL DEFAULT 5,       -- 1~9 九宫格
  opacity DECIMAL(4,2) NOT NULL DEFAULT 0.8,
  scale DECIMAL(4,2) NOT NULL DEFAULT 0.2,
  font_size INT NOT NULL DEFAULT 24,
  color VARCHAR(16) NOT NULL DEFAULT '#FFFFFF',
  created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE watermark_log (
  id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
  user_id BIGINT UNSIGNED NOT NULL,
  template_id BIGINT UNSIGNED NOT NULL DEFAULT 0,
  original_url VARCHAR(500) NOT NULL DEFAULT '',
  result_url VARCHAR(500) NOT NULL DEFAULT '',
  file_name VARCHAR(255) NOT NULL DEFAULT '',
  file_size BIGINT NOT NULL DEFAULT 0,
  watermark_info VARCHAR(255) NOT NULL DEFAULT '',
  created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  KEY idx_user_time (user_id, created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE async_task (
  id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
  user_id BIGINT UNSIGNED NOT NULL,
  task_id VARCHAR(40) NOT NULL,
  biz VARCHAR(48) NOT NULL,              -- product.price/order.ship/export...
  status VARCHAR(16) NOT NULL DEFAULT 'queued',
  total INT NOT NULL DEFAULT 0,
  success INT NOT NULL DEFAULT 0,
  failed INT NOT NULL DEFAULT 0,
  pending INT NOT NULL DEFAULT 0,
  progress TINYINT NOT NULL DEFAULT 0,
  payload_json JSON NULL,
  result_url VARCHAR(500) NOT NULL DEFAULT '',
  created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  finished_at DATETIME NULL,
  UNIQUE KEY uk_task (task_id),
  KEY idx_user_time (user_id, created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE async_task_item (
  id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
  task_id VARCHAR(40) NOT NULL,
  target_id BIGINT UNSIGNED NOT NULL DEFAULT 0,
  status TINYINT NOT NULL DEFAULT 0,     -- 0 待处理 1 成功 2 失败
  message VARCHAR(500) NOT NULL DEFAULT '',
  raw_json JSON NULL,
  KEY idx_task (task_id, status)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE notification (
  id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
  user_id BIGINT UNSIGNED NOT NULL,
  type VARCHAR(32) NOT NULL DEFAULT 'system',
  title VARCHAR(255) NOT NULL DEFAULT '',
  content TEXT NULL,
  ref_type VARCHAR(32) NOT NULL DEFAULT '',
  ref_id VARCHAR(64) NOT NULL DEFAULT '',
  is_read TINYINT NOT NULL DEFAULT 0,
  created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  KEY idx_user_read (user_id, is_read, created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE config_item (             -- 通用配置
  id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
  `key` VARCHAR(80) NOT NULL,
  `value` JSON NOT NULL,
  remark VARCHAR(255) NOT NULL DEFAULT '',
  updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  UNIQUE KEY uk_key (`key`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE advertising (             -- CMS 广告位/入口
  id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
  title VARCHAR(120) NOT NULL DEFAULT '',
  image_url VARCHAR(500) NOT NULL DEFAULT '',
  icon VARCHAR(80) NOT NULL DEFAULT '',
  link VARCHAR(500) NOT NULL DEFAULT '',
  platform VARCHAR(24) NOT NULL DEFAULT 'ozon',
  position VARCHAR(40) NOT NULL DEFAULT '',       -- ozon_home_banner / ozon_home_kj ...
  extra VARCHAR(120) NOT NULL DEFAULT '',
  sort INT NOT NULL DEFAULT 0,
  status TINYINT NOT NULL DEFAULT 1,
  start_time INT NOT NULL DEFAULT 0,
  end_time INT NOT NULL DEFAULT 0,
  KEY idx_pos (platform, position, status)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE exchange_rate (
  id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
  pair VARCHAR(16) NOT NULL,             -- RUBCNY / RUBUSD
  `name` VARCHAR(80) NOT NULL DEFAULT '',
  `value` DECIMAL(18,6) NOT NULL DEFAULT 0,
  `change` VARCHAR(16) NOT NULL DEFAULT '',
  updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  UNIQUE KEY uk_pair (pair)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE ozon_event (              -- webhook 原始事件
  id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
  shop_id BIGINT UNSIGNED NOT NULL DEFAULT 0,
  notify_id VARCHAR(64) NOT NULL DEFAULT '',
  event_type VARCHAR(64) NOT NULL DEFAULT '',
  payload_json JSON NOT NULL,
  processed TINYINT NOT NULL DEFAULT 0,
  created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  KEY idx_processed (processed, created_at),
  KEY idx_type (event_type)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE audit_log (
  id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
  user_id BIGINT UNSIGNED NOT NULL DEFAULT 0,
  act_as_user_id BIGINT UNSIGNED NOT NULL DEFAULT 0,
  module VARCHAR(40) NOT NULL DEFAULT '',
  action VARCHAR(64) NOT NULL DEFAULT '',
  target_id VARCHAR(64) NOT NULL DEFAULT '',
  ip VARCHAR(45) NOT NULL DEFAULT '',
  ua VARCHAR(255) NOT NULL DEFAULT '',
  req_digest CHAR(64) NOT NULL DEFAULT '',
  result VARCHAR(16) NOT NULL DEFAULT '',
  created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  KEY idx_user_time (user_id, created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE outbox (
  id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
  topic VARCHAR(64) NOT NULL,
  payload_json JSON NOT NULL,
  status TINYINT NOT NULL DEFAULT 0,
  retry INT NOT NULL DEFAULT 0,
  created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  KEY idx_status (status, created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE idempotency (
  id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
  `key` VARCHAR(64) NOT NULL,
  user_id BIGINT UNSIGNED NOT NULL DEFAULT 0,
  resp_json JSON NULL,
  expire_at DATETIME NOT NULL,
  UNIQUE KEY uk_key_user (`key`, user_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

