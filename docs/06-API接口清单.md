# 06 API 接口清单

共 **281** 个接口，按模块分组。所有接口：

- 前缀：`[API_HOST]`，形如 `/api.<模块>/<动作>`（保留原点号风格，便于前端封装一一对应）。
- 响应：`{code:1,msg,data}`；分页 `data:{list,total}`；分页参数 `page`、`page_size`。
- 鉴权：`Authorization: Bearer`（标注 🔓 的为公开接口）。
- 标注 ⏱ 的为长任务（返回 `task_id`）。

---

## 1. 认证 / 用户 / 设备 / 菜单

| 方法 | 路径 | 用途 | 关键参数 |
|---|---|---|---|
| POST | `/api.auth/login` | 账号密码登录 | `account,password,captcha_token,device_id` |
| POST | `/api.auth/send_sms_code` | 发送短信验证码 | `mobile,scene,captcha_token` |
| POST | `/api.auth/register` | 注册 | `mobile,code,password,invite_code` |
| POST | `/api.auth/forget_password` | 找回密码 | `mobile,code,password` |
| POST | `/api.auth/sso_login` | SSO 票据登录 | `ticket,source=ozon,device_id,confirm?` |
| GET | `/api.menu/all` | 菜单与权限码 | - |
| GET | `/api.user/info` | 当前用户信息（VIP/毛豆/额度） | - |
| POST | `/api.user/update_user_info` | 修改资料 | `nickname,avatar` |
| POST | `/api.user/change_password` | 修改密码 | `old_password,new_password` |
| POST | `/api.user/logout` | 登出 | - |
| GET | `/api.user/get_ykt_code` | 获取云仓/第三方绑定码 | - |
| POST | `/api.user/set_referrer` | 绑定邀请码 | `invite_code` |
| GET | `/api.user/score_logs` | 毛豆流水 | `page,page_size,type` |
| POST | `/api.user/redeem_vip_code` | 兑换 VIP 激活码 | `code` |
| POST | `/api.user/redeem_union_vip_code` | 兑换联合会员码 | `code` |
| POST | `/api.user/redeem_score_card` | 卡密兑换毛豆 | `code` |
| GET | `/api.user/vip_redeem_records` | 激活码使用记录 | `page,page_size` |
| GET | `/api.device/get_device_list` | 设备列表 | - |
| GET | `/api.device/get_device_limit` | 设备上限 | - |
| POST | `/api.device/remove_device` | 移除设备 | `device_id` |
| POST | `/api.device/send_sms_code` | 设备验证短信 | `scene` |
| GET | `/api.delegation/list` | 子账号列表 | - |
| POST | `/api.delegation/switch_account` | 切换到子账号 | `target_user_id` |

## 2. 公开配置（🔓）

| 方法 | 路径 | 用途 |
|---|---|---|
| GET | `/api.config/get_ozon_cate_commission` | 类目佣金档位树（`label/value/cate_id/children`，档位值 `序号,费率`） |
| GET | `/api.config/get_ozon_logistics` | 物流商（OGL/GUOO/ChinaPost/CEL + logo） |
| GET | `/api.config/get_advertising` | 广告位与首页入口配置 |
| GET | `/api.config/get_plugin_url` | 插件下载地址 |
| GET | `/api.config/get_plugin_version` | 插件最新版本（`{"version":"3.4.0"}`） |
| GET | `/api.exchange_rate/index` | 汇率（`RUBBYN/RUBCNY/RUBEUR/RUBKZT/RUBUSD`） |
| GET | `/api.ozon/category` | Ozon 类目树 |
| GET | `/api.ozon/category_version` | 类目版本号（用于缓存失效） |
| GET | `/api.ozon/attribute` | 类目属性与字典值 |
| GET | `/api.ozon/brand_search` | 品牌搜索 |
| GET | `/api.ozon/match_category` | 商品→类目匹配 |

## 3. 店铺 / 分组

| 方法 | 路径 | 用途 | 关键参数 |
|---|---|---|---|
| GET | `/api.shop/lists` | 店铺列表 | `page,page_size,name,api_client_id,is_expired` |
| GET | `/api.shop/stats` | 店铺统计 | - |
| POST | `/api.shop/add` | 新增/编辑店铺 | `name,clientId,apiKey,currency,is_default,cookie_import,remark,is_edit,force_add` |
| DELETE | `/api.shop/delete` | 删除店铺 | `id` |
| POST | `/api.shop/check_api` | API 健康检查 | `id` |
| POST | `/api.shop/check_cookie` | Cookie 健康检查 | `id` |
| POST | `/api.shop/set_notify` | 开关通知订阅 | `id,enabled` |
| POST | `/api.shop/check_notify` | 批量校验订阅 | `ids[]` |
| GET | `/api.shop/sync_balance` | 同步余额 | `id` |
| POST | `/api.shop/sync_warehouse` | 同步仓库 | `ids[]` |
| POST | `/api.shop/sync_single_product_limit` | 同步商品限额 | `id` |
| POST | `/api.shop/bind_watermark` | 绑定水印 | `shop_id,watermark_id` |
| GET | `/api.shop/seller_analytics` | 店铺经营分析 | `shop_ids,date_range` |
| GET | `/api.shop/seller_analytics_chart` | 分析趋势 | 同上 |
| GET/POST | `/api.shop/cloud_profile` | 云仓档案读取/保存 | `{warehouse_ids,...}` |
| POST | `/api.shop/cloud_bind_warehouse` | 绑定云仓仓库 | `warehouse_ids[]` |
| POST | `/api.shop/set_cloud_wh` | 开关云仓（form） | `id,enabled` |
| GET | `/api.shop_group/lists` | 分组列表 | `page,page_size` |
| GET | `/api.shop_group/simple_lists` | 分组简表 | - |
| POST | `/api.shop_group/add` | 新建分组 | `name,default_stock,auto_stock_enabled,remark` |
| POST | `/api.shop_group/edit` | 编辑分组 | `id,...` |
| POST | `/api.shop_group/add_members` | 添加店铺 | `id,shop_ids[]` |
| POST | `/api.shop_group/edit_members` | 重设成员 | `id,shop_ids[]` |
| POST | `/api.shop_group/set_default` | 设为默认 | `id` |
| POST | `/api.shop_group/batch_delete` | 批量删除 | `ids[]` |
| GET | `/api.shop_group/auto_stock_logs` | 自动库存日志 | `group_id,page` |
| POST | `/api.shop_group/retry_auto_stock` | 重试自动库存 | `log_ids[]` |

## 4. 商品

### 4.1 在线商品

| 方法 | 路径 | 用途 | 关键参数 |
|---|---|---|---|
| GET | `/api.product.online/lists` | 列表 | `status,shop_ids,price_range,weight_range,created_at_range,offer_id,kw_type,sort_field,sort_order` |
| GET | `/api.product.online/get_counts` | 状态计数 | `shop_ids,...` |
| POST | `/api.product.online/update_prices` ⏱ | 批量改价 | `ids[],mode(fixed/rate/diff),price,rate,old_price_rate,min_price` |
| POST | `/api.product.online/update_stock` ⏱ | 改单个库存 | `id,stock` |
| POST | `/api.product.online/batch_update_stock` ⏱ | 批量改库存 | `ids[],mode,stock,delta` |
| POST | `/api.product.online/one_click_update_stock` ⏱ | 全量改库存 | `shop_ids[],stock` |
| GET | `/api.product.online/get_stock` | 实时库存 | `ids[]` |
| POST | `/api.product.online/batch_update_weight` ⏱ | 批量改重量 | `ids[],weight_g` |
| POST | `/api.product.online/archive` ⏱ | 批量归档 | `ids[]` |
| POST | `/api.product.online/unarchive` ⏱ | 批量恢复 | `ids[]` |
| POST | `/api.product.online/delete_products` ⏱ | 删除商品 | `ids[]` |
| POST | `/api.product.online/reshelf` ⏱ | 下架重上 | `ids[]` |
| POST | `/api.product.online/sync_product` ⏱ | 商品搬家 | `ids[],target_shop_id` |
| POST | `/api.product.online/sync_product_now` | 实时同步单商品 | `id` |
| POST | `/api.product.online/sync_shop` ⏱ | 同步整店 | `shop_ids[]` |
| POST | `/api.product.online/update_images` ⏱ | 更新图片 | `ids[],images[]` |
| GET | `/api.product.online/get_product_images` | 读取图片 | `id` |
| POST | `/api.product.online/repair_images` ⏱ | 修复图片 | `ids[]` |
| POST | `/api.product.online/save_source_info` | 保存货源 | `id,source_price,source_url,source_express_no,source_remark` |


### 4.2 采集 / 收藏 / 草稿

| 方法 | 路径 | 用途 |
|---|---|---|
| GET | `/api.product.collect/lists` | 采集箱列表（`platform,keyword`） |
| GET | `/api.product.collect/detail` | 采集详情 |
| POST | `/api.product.collect/import_ozon` ⏱ | 一键导入 Ozon |
| POST | `/api.product.collect/save_draft` | 保存草稿 |
| POST | `/api.product.collect/update_remark` | 修改备注 |
| DELETE | `/api.product.collect/del` | 删除采集项 |
| DELETE | `/api.product.collect/delete_draft` | 删除草稿 |
| POST | `/api.product.collect/clear_collect_box` | 清空采集箱 |
| GET | `/api.product.favorite/lists` | 收藏列表 |
| POST | `/api.product.favorite/edit_import` ⏱ | 收藏批量导入 |
| POST | `/api.product.favorite/export` | 导出收藏 |
| DELETE | `/api.product.favorite/del` | 删除收藏 |
| POST | `/api.product.favorite/clear` | 清空收藏 |

### 4.3 上架记录

| 方法 | 路径 | 用途 |
|---|---|---|
| GET | `/api.product.import_logs/index` | 上架记录列表（`shop_id,import_status,type,date_range`） |
| POST | `/api.product.import_logs/repair_images` ⏱ | 修复图片 |
| DELETE | `/api.product.import_logs/delete` | 删除记录 |
| GET | `/api.product.import_logs/cookie_payload` | 获取 Cookie 上架载荷（插件执行） |
| POST | `/api.product.import_logs/cookie_result` | 回写 Cookie 上架结果 |

### 4.4 SKU 批量 / AI 上架

| 方法 | 路径 | 用途 |
|---|---|---|
| POST | `/api.product.ai/…` 见 4.6 | - |
| GET | `/api.ailisting.draft/lists` | AI 精铺草稿列表 |
| GET | `/api.ailisting.draft/fee_info` | 预估毛豆消耗 |
| DELETE | `/api.ailisting.draft/delete` | 删除草稿 |
| POST | `/api.ai/generate_batch` ⏱ | 批量生成商品信息 |
| POST | `/api.ai/generate_goods_info` | 单商品信息生成（俄文标题/描述/属性） |
| POST | `/api.ai/translate` | 文本翻译（中↔俄） |
| POST | `/api.ai/translate_images` ⏱ | 图片文字翻译 |
| GET | `/api.ai/translate_images_result` | 翻译结果（`log_id`） |
| POST | `/api.ai/generate_image` ⏱ | 生成商品图 |
| POST | `/api.ai/generate_product_from_image` | 图片→商品草稿 |
| GET | `/api.ai/images_history` / `images_by_batch` | 图片历史/批次 |
| POST | `/api.ai/retry_failed_images` / `retry_rich_text` | 失败重试 |
| GET | `/api.ai/batch_status` / `get_image_task_status` | 批次状态 |
| POST | `/api.ai/generate_video` | 生成视频 |
| GET | `/api.ai/get_video_task_status` | 视频任务状态 |
| GET | `/api.ai/image_fee_info` / `video_fee_info` | 计费信息 |

### 4.5 上传 / 水印

| 方法 | 路径 | 用途 |
|---|---|---|
| POST | `/api.upload/user` | 通用图片上传 |
| POST | `/api.upload/video` | 视频上传 |
| POST | `/api.upload/ozon_json_video` | Ozon 视频 JSON 提交 |
| POST | `/api.upload/meitu` / `yiketu` | 第三方图片服务回传 |
| GET | `/api.watermark/templates` | 模板列表 |
| POST | `/api.watermark/create` | 新建模板 |
| PUT | `/api.watermark/update` | 更新模板 |
| DELETE | `/api.watermark/delete` | 删除模板 |
| POST | `/api.watermark/apply` ⏱ | 批量应用水印 |
| GET | `/api.watermark/logs` | 处理日志 |

### 4.6 促销（商品维度）

| 方法 | 路径 | 用途 |
|---|---|---|
| GET | `/api.product.actions/action_list` | 活动列表（`title,action_type,status,date`） |
| GET | `/api.product.actions/product_list` | 活动商品/候选商品 |
| POST | `/api.product.actions/product_add` | 添加商品到活动 |
| POST | `/api.product.actions/product_delete/{id}` | 从活动移除 |
| POST | `/api.product.actions/activate`* | 参加活动（见 ozon_action） |
| POST | `/api.product.actions/sync_actions` ⏱ | 同步活动 |
| POST | `/api.product.actions/refresh_actions` ⏱ | 刷新候选 |
| POST | `/api.product.actions/change_auto_delete` | 自动删促销开关 |
| POST | `/api.product.actions/delete_all` | 全部退出 |
| POST | `/api.product.ozon_action/actions` | 平台活动列表 |
| POST | `/api.product.ozon_action/candidates` | 候选商品 |
| POST | `/api.product.ozon_action/products` | 活动内商品 |
| POST | `/api.product.ozon_action/activate` | 参加 |
| POST | `/api.product.ozon_action/deactivate` | 退出 |
| POST | `/api.product.ozon_action/autoAddProductsList` | 自动添加规则列表 |
| POST | `/api.product.ozon_action/updateAutoAddProducts` | 更新规则 |
| POST | `/api.product.ozon_action/autoAddProductCandidates` | 自动候选 |
| POST | `/api.product.ozon_action/deleteAutoAddProducts` | 删除规则 |
| GET | `/api.product.ozon_action/promotionLogs` | 促销日志 |

### 4.7 跟卖巡查

| 方法 | 路径 | 用途 |
|---|---|---|
| GET | `/api.kick_follow_sell/watch_list` | 巡查商品列表 |
| POST | `/api.kick_follow_sell/watch_add` | 加入巡查（`ids[]`） |
| POST | `/api.kick_follow_sell/watch_remove` | 移出巡查 |
| POST | `/api.kick_follow_sell/create` | 创建巡查任务（`shop_id,skus,kick_mode`） |
| POST | `/api.kick_follow_sell/refresh` | 刷新结果（插件回传摘要） |
| GET | `/api.kick_follow_sell/tasks` | 任务记录 |
| POST | `/api.kick_follow_sell/cancel` | 停止任务 |
| GET | `/api.kick_follow_sell/config` | 巡查配置（间隔/并发/踢跟模式） |

## 5. 订单

### 5.1 FBS / rFBS

| 方法 | 路径 | 用途 | 关键参数 |
|---|---|---|---|
| GET | `/api.order.ozon/lists` | 列表 | `shop_ids,status,cancel_reason_ids,date_range,keyword,group_ids` |
| GET | `/api.order.ozon/get_counts` | 状态计数 | 同上 |
| GET | `/api.order.ozon/cancel_reasons` | 取消原因字典 | - |
| POST | `/api.order.ozon/sync_order` ⏱ | 同步所选 | `ids[]`（本地 order id） |
| POST | `/api.order.ozon/sync_shop_order` ⏱ | 同步店铺历史 | `ids[]`（shop id） |
| POST | `/api.order.ozon/pull_shop_new_order` ⏱ | 拉最新待备货 | `ids[]`（shop id） |
| POST | `/api.order.ozon/ship_order` | 单笔备货 | `id` |
| POST | `/api.order.ozon/one_click_ship` ⏱ | 一键备货 | `ids[],warehouse_map` |
| POST | `/api.order.ozon/split_order` | 拆分货件 | `id,items[{sku,quantity}]` |
| POST | `/api.order.ozon/cancel_order` | 取消 | `id,cancel_reason_id,cancel_reason_message` |
| POST | `/api.order.ozon/print_label_create` | 创建面单任务 | `ids[]` |
| POST | `/api.order.ozon/print_label_get` | 取面单结果 | `task_id` |
| GET | `/api.order.ozon/export_fields` | 导出字段 | - |
| POST | `/api.order.ozon/export` | 导出 Excel | `ids?,cancel_reason_ids?,export_fields?[],filters?` |
| POST | `/api.order.ozon/update_product_source` | 订单货源 | `order_id,offer_id,source_price,source_url,...` |
| POST | `/api.order.ozon/update_color_tag` | 颜色标记 | `ids[],color_tag` |

### 5.2 FBP

| 方法 | 路径 | 用途 |
|---|---|---|
| GET | `/api.order.ozon_fbp/lists` | FBP 列表 |
| GET | `/api.order.ozon_fbp/get_count` | 计数 |
| POST | `/api.order.ozon_fbp/sync_posting` ⏱ | 同步所选 |
| POST | `/api.order.ozon_fbp/sync_shop_posting` ⏱ | 同步店铺 |
| GET | `/api.order.ozon_fbp/export_fields` | 导出字段 |
| POST | `/api.order.ozon_fbp/export` | 导出 |
| POST | `/api.order.ozon_fbp/update_color_tag` | 颜色标记 |
| POST | `/api.order.ozon_fbp/update_product_source` | 货源 |

### 5.3 退货 / 消息 / 标记 / 颜色

| 方法 | 路径 | 用途 | 关键参数 |
|---|---|---|---|
| GET | `/api.order.refund/list` | 退货列表 | `shop_ids,state,date_range` |
| GET | `/api.order.refund/detail` | 退货详情 | `id` |
| POST | `/api.order.refund/sync` ⏱ | 同步退货 | `shop_ids[]` |
| POST | `/api.order.refund/action` | 同意/拒绝/部分/全额 | `id,action(agree/refuse/partial/full),reason,ratio,remark` |
| POST | `/api.order.refund/batch_delete` | 删除本地记录 | `ids[]` |
| POST | `/api.order.message/send` | 发送消息 | `posting_numbers[],template_code,content?` |
| GET | `/api.order.message/template_list` | 模板列表 | - |
| POST | `/api.order.message/update_content` | 更新模板内容 | `code,content_ru` |
| POST | `/api.order.message/update_auto_send` | 自动发送开关 | `code,enabled` |
| POST | `/api.order.message/update_shops` | 模板适用店铺 | `code,shop_ids[]` |
| GET | `/api.order.message/send_record_list` | 发送记录 | `page,status,shop_ids` |
| GET | `/api.order.ozon_customer_mark/lists` | 黑名单列表 | `customer_id,reason[],page` |
| GET | `/api.order.ozon_customer_mark/reasons` | 标记原因字典 | - |
| POST | `/api.order.ozon_customer_mark/save` | 添加/更新（form） | `customer_id,customer_name,remark,reasons[]` |
| POST | `/api.order.ozon_customer_mark/batch_remove` | 批量移除（form） | `customer_ids[]` |
| GET | `/api.order.color/lists` | 颜色标签配置 | - |
| POST | `/api.order.color/update` | 保存颜色标签 | `tags[{name,color}]` |

### 5.4 OGL 组包

| 方法 | 路径 | 用途 |
|---|---|---|
| GET | `/api.order.ozonCarriage/lists` | 发运单列表 |
| GET | `/api.order.ozonCarriage/get` | 发运详情 |
| GET | `/api.order.ozonCarriage/postings` | 待组包货件 |
| GET | `/api.order.ozonCarriage/delivery_list` | 配送方式 |
| GET | `/api.order.ozonCarriage/pass_list` | 历史通行证 |
| GET | `/api.order.ozonCarriage/documents` | 货位标签/拣货单 PDF |
| POST | `/api.order.ozonCarriage/check` | 提交前校验 |
| POST | `/api.order.ozonCarriage/submit` | 创建/确认发运单 |
| POST | `/api.order.ozonCarriage/sync_shop` ⏱ | 同步店铺发运单 |

### 5.5 贴单预报

| 方法 | 路径 | 用途 |
|---|---|---|
| GET | `/api.order.ozon/cloud_forecast_lists` | 待预报列表 |
| POST | `/api.order.ozon/cloud_forecast_precheck` | 预报前校验（余额/仓库/库存） |
| POST | `/api.order.ozon/cloud_forecast_submit` | 提交预报 |
| POST | `/api.order.ozon/cloud_forecast_assert` | 预报结果确认 |
| GET | `/api.order.ozonCloudForecast/lists` | 预报记录 |

## 6. 广告

| 方法 | 路径 | 用途 | 关键参数 |
|---|---|---|---|
| GET | `/api.ozon_ad/campaigns` | 活动列表 | `shop_ids,state,page` |
| GET | `/api.ozon_ad/campaign_detail` | 活动详情 + 统计 | `campaign_id` |
| GET | `/api.ozon_ad/campaign_products` | 活动商品 | `campaign_id,page` |
| POST | `/api.ozon_ad/campaign_create` | 创建活动 | `shop_id,title,placement,strategy,budget,...` |
| POST | `/api.ozon_ad/campaign_switch` | 启停 | `campaign_id,state` |
| POST | `/api.ozon_ad/campaign_budget` | 调整预算 | `campaign_id,weekly_budget` |
| POST | `/api.ozon_ad/campaign_sync` ⏱ | 同步活动与统计 | `shop_ids[]` |
| GET | `/api.ozon_ad/options` | 创建参数枚举（策略/位置） | - |
| GET | `/api.ozon_ad/product_candidates` | 可推广商品 | `campaign_id,page` |
| POST | `/api.ozon_ad/product_add` | 添加商品 | `campaign_id,skus[]` |
| POST | `/api.ozon_ad/product_remove` | 移除商品 | `campaign_id,skus[]` |
| POST | `/api.ozon_ad/product_bid` | 改出价 | `campaign_id,sku,bid` |
| GET | `/api.ozon_ad/cpo_list` | CPO 列表 | `shop_ids,page` |
| GET | `/api.ozon_ad/cpo_candidates` | CPO 候选 | `shop_id,page` |
| POST | `/api.ozon_ad/cpo_enable` / `cpo_disable` | CPO 开关 | `skus[]` |
| POST | `/api.ozon_ad/cpo_carrots_enable` / `disable` | 胡萝卜（评价推广）开关 | `skus[]` |
| POST | `/api.ozon_ad/cpo_remove` | 移除 CPO | `skus[]` |
| GET | `/api.ozon_ad/stat_summary` | 统计汇总 | `shop_ids,date_range,campaign_id` |
| GET | `/api.ozon_ad/stat_trend` | 趋势 | 同上 |
| GET | `/api.ozon_ad/schedule_strategy_list` | 分时策略列表 | - |
| POST | `/api.ozon_ad/schedule_strategy_save` | 保存策略 | `id?,title,enabled,slots[]` |
| POST | `/api.ozon_ad/schedule_strategy_delete` | 删除策略 | `id` |
| POST | `/api.ozon_ad/schedule_strategy_bind` | 绑定活动 | `id,campaigns[{shop_id,campaign_id}]` |
| POST | `/api.ozon_ad/schedule_strategy_unbind` | 解绑 | `id,campaign_id` |
| GET | `/api.ozon_ad/schedule_strategy_campaigns` | 已绑活动 | `id` |
| GET | `/api.ozon_ad/schedule_strategy_logs` | 执行日志 | `id,page` |

## 7. 选品

| 方法 | 路径 | 用途 | 关键参数 |
|---|---|---|---|
| GET | `/api.selection.top/lists` | 榜单商品 | `sort(gmv/sold/sales),category_id,date_range,page` |
| GET | `/api.selection.category/lists` | 类目分析 | `parent_id,page` |
| POST | `/api.selection.keyword/reverse` | 关键词反查/翻译 | `keyword` |
| GET | `/api.selection.index/overview` | 选品概览 | - |
| POST | `/api.selection.follow/edit` | 跟卖监控编辑 | `sku,my_price,my_old_price` |
| POST | `/api.selection.follow/import` | 批量导入监控 | `file/rows[]` |
| GET | `/api.selection.plugin/rule_list` | 采集规则下发 | - |

## 8. 货源与采购

| 方法 | 路径 | 用途 |
|---|---|---|
| GET | `/api.source.ali1688/auth_url` | 获取 1688 授权链接 |
| GET | `/api.source.ali1688/accounts` | 已授权账号 |
| GET | `/api.source.ali1688/check_valid_account` | 校验授权 |
| POST | `/api.source.ali1688/delete_account` | 删除账号 |
| POST | `/api.source.ali1688/collect` | 采集 1688 商品 |
| POST | `/api.source.ali1688/sync_orders` ⏱ | 同步采购订单 |
| GET | `/api.source.ali1688/pay_url` | 获取付款链接 |
| GET | `/api.source.ali1688/logistics_trace` | 物流轨迹 |
| GET | `/api.source.ali1688/urge_delivery` | 催发货 |
| GET | `/api.source.purchase/order_list` | 采购单列表 |
| POST | `/api.source.purchase/link_posting` | 关联 Ozon 货件 |
| POST | `/api.source.purchase/unlink_posting` | 取消关联 |
| POST | `/api.source.pdd/order_import` ⏱ | PDD 订单导入 |
| GET | `/api.source.demand/lists` | 采购需求列表 |
| GET | `/api.source.demand/goods` | 需求明细 |
| POST | `/api.source.demand/cancel` | 取消需求 |
| POST | `/api.source.goods/lists` | 货源库列表 |
| POST | `/api.source.goods/save` | 保存货源 |
| POST | `/api.source.goods/batch_save` | 批量保存 |
| POST | `/api.source.goods/import` | 导入（xlsx） |
| POST | `/api.source.goods/import_template` | 下载模板 |
| POST | `/api.source.goods/import_legacy` | 历史数据导入 |
| POST | `/api.source.goods/delete` | 删除货源 |

## 9. 工具 / 支付 / 任务 / 通知 / 大盘

| 方法 | 路径 | 用途 |
|---|---|---|
| POST | `/api.tool/calc_profit` | 定价器（正向算售价/利润） |
| POST | `/api.tool/calc_cp_profit` | 利润计算器（反算） |
| POST | `/api.tool/calc_logistics` | 物流费用试算 |
| POST | `/api.tool/calc_ChinaPost` | 中国邮政专线试算 |
| GET | `/api.tool/get_category_by_sku` | SKU/链接→类目匹配 |
| POST | `/api.pay/create` | 创建充值订单（`channel,amount`） |
| GET | `/api.pay/query` | 查询支付状态（`pay_id`） |
| GET | `/api.async_task/lists` | 任务列表 |
| GET | `/api.async_task/batch_status` | 任务进度（`task_id`） |
| POST | `/api.async_task/cancel` | 取消任务 |
| POST | `/api.async_task/retry` | 重试失败项 |
| GET | `/api.notification/lists` | 站内信列表 |
| GET | `/api.notification/unread_count` | 未读数 |
| GET | `/api.notification/latest_system_notice` | 最新公告 |
| POST | `/api.notification/mark_read` | 标记已读 |
| POST | `/api.notification/mark_all_read` | 全部已读 |
| GET | `/api.dashboard/index` | 大盘数据 |
| GET | `/api.datascreen/stats` | 大屏汇总 |
| GET | `/api.datascreen/orders` | 大屏订单 |
| GET | `/api.datascreen/trends` | 趋势 |
| GET | `/api.datascreen/topproductsapi` | 商品 TOP |
| GET | `/api.datascreen/topcategoriesapi` | 品类 TOP |
| GET | `/api.datascreen/topshopsapi` | 店铺 TOP |

---

## 10. 核心接口示例

### 10.1 在线商品列表

```http
GET /api.product.online/lists?page=1&page_size=20&status=selling&shop_ids[]=12&price_range[]=100&price_range[]=999&sort_field=sold_count&sort_order=desc
Authorization: Bearer [TOKEN]
Client: pc
```

```json
{ "code":1, "msg":"ok", "data": {
  "total": 1284,
  "list": [{
    "id": 90001, "shop_id": 12, "shop_name": "Store-A",
    "ozon_product_id": 172635481, "offer_id": "MZ-258846372",
    "name": "Набор для кухни 5 предметов",
    "primary_image": "https://[CDN_HOST]/uploads/...jpg",
    "status": "selling", "archived_type": "",
    "price": 1299.00, "old_price": 1899.00, "min_price": 1100.00,
    "stock": 86, "weight_g": 420,
    "rfbs_rate": 0.12, "commission_rate": 0.12,
    "source_price": 18.50, "source_url": "https://detail.1688.com/offer/[ITEM].html",
    "sku_count": 3, "created_at": "2026-11-01 10:22:31"
  }]
}}
```

### 10.2 批量改价

```json
POST /api.product.online/update_prices
{ "ids":[90001,90002], "mode":"rate", "rate":1.1, "old_price_rate":1.5, "min_price_mode":"rate", "min_price_rate":0.9 }
→ { "code":1, "msg":"任务已提交", "data": { "task_id":"T20261120-8f21", "total":2 } }
```

### 10.3 一键备货

```json
POST /api.order.ozon/one_click_ship
{ "ids":[771001,771002], "warehouse_map": { "12": 1020001 } }
→ { "code":1, "msg":"任务已提交", "data": { "task_id":"T20261120-ship-01" } }
```

### 10.4 打印面单

```json
POST /api.order.ozon/print_label_create { "ids":[771001,771002] }
→ { "code":1, "data": { "task_id":"L-20261120-01" } }

POST /api.order.ozon/print_label_get { "task_id":"L-20261120-01" }
→ { "code":1, "data": {
  "status":"done",
  "files":[{"posting_number":"771001","url":"https://[CDN_HOST]/label/771001.pdf","page":1}]
}}
```

### 10.5 定价器

```json
POST /api.tool/calc_profit
{
  "cate": "1,12.00",                 // 类目 + 佣金档位（来自 get_ozon_cate_commission）
  "purchase_price": 18.5,            // 采购成本 CNY
  "package_length": 20, "package_width": 20, "package_height": 10,
  "package_weight": 420,             // g
  "old_price_rate": 50,              // 划线折扣 %
  "china_fee": 2, "ad_rate": 5, "other_rate": 1,
  "logistics": "GUOO",
  "profit_value": 20, "profit_type": "percentage"
}
→ { "code":1, "data": {
  "sell_price": 1299.00, "old_price": 2598.00,
  "commission": 155.88, "logistics_fee": 412.30,
  "pickup_fee": 0, "door_fee": 0,
  "profit": 260.12, "profit_rate": 0.2003,
  "logistics_options": [ {"code":"GUOO","name":"GUOO","price":412.30,"eta_days":12} ],
  "warning": ""
}}
```

### 10.6 分时策略保存

```json
POST /api.ozon_ad/schedule_strategy_save
{
  "title": "夜间降出价",
  "enabled": 1,
  "slots": [
    {"from":"00:00","to":"08:00","factor":0.7,"off":false},
    {"from":"08:00","to":"23:59","factor":1.0,"off":false}
  ]
}
```

### 10.7 任务状态

```json
GET /api.async_task/batch_status?task_id=T20261120-8f21
{ "code":1, "data": {
  "status":"partial","total":2,"success":1,"failed":1,"pending":0,"progress":100,
  "errors":[{"target_id":90002,"msg":"价格低于最低价","raw_msg":"Price is less than min_price"}],
  "result_url":null
}}
```
