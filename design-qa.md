# 大白鹅 ERP 门户会员套餐验收

[本地预览](http://127.0.0.1:4230/#membership) · 只展示套餐售价，入场完成，无悬停。

最新一版按用户调整后的规格展示年卡 20 个店铺、10 台同时在线设备。已移除日均价和切换按钮，试用卡同步收起价格下方的说明行。[桌面实拍](D:/HJ/deploy/ozon-membership-desktop-v3.jpg)与[手机实拍](D:/HJ/deploy/ozon-membership-mobile-v3.jpg)分别采用 1280 × 720 和 390 × 844 的视口。两种宽度下四张卡片高度一致，按钮相对各自卡片顶部的距离一致，页面无横向溢出。下方前两轮截图用于保留设计调整记录。

## 验收发现

- P2 已解决。第一版在 621 px 时，导航同时显示账号登录与工作台入口，工作台按钮折成两行，高 54 px。将移动登录入口限定在手机菜单中，复测该宽度的工作台按钮为 127 × 44 px，导航无溢出。
- P2 已解决。[首轮整图](D:/HJ/deploy/ozon-membership-compare-v1.png)和[年卡局部](D:/HJ/deploy/ozon-membership-detail-v1.png)显示适用人群文字偏小，价格区到按钮的间距也略紧。人群文字从 14 px 调至 15 px，增加价格区上下间距，加深季卡文字颜色。[第二轮整图](D:/HJ/deploy/ozon-membership-compare-v2.png)和[年卡局部](D:/HJ/deploy/ozon-membership-detail-v2.png)中各档按钮与权益基线一致，年卡按钮位置与参考图接近。
- P2 已解决。最初整卡浮起会让正在对比的一行产生偏移。改为仅在操作开通按钮时上浮，权益比较用色条和底色提示。[上品数量联动](D:/HJ/deploy/ozon-membership-hover-v2.jpg)中四列高亮的起点均为 514 CSS px。

## 参考与画面

- [规格图](C:/Users/Administrator/AppData/Local/Temp/codex-clipboard-51b89123-01a1-4227-ba96-61a6f8cba395.png)为 1095 × 666。[视觉图](C:/Users/Administrator/AppData/Local/Temp/codex-clipboard-9f2f8fb8-5573-47fc-8b41-251336bbd81a.png)为 2364 × 948，原始 CSS 视口与设备密度未知。按单卡宽度比较，参考图缩至 1450 × 581，年卡局部等比例缩至约 306 × 635。参考含五列，按规格图实施四列。
- [桌面实拍](D:/HJ/deploy/ozon-membership-desktop-v2.jpg)来自内置浏览器 1280 × 720 CSS px，导出 JPEG 为 1265 × 712，比例约 0.99。比对图裁去新增的标题与价格切换控件，保留卡片原尺寸。[平板](D:/HJ/deploy/ozon-membership-tablet-v2.jpg)为 621 × 820 CSS px。[手机](D:/HJ/deploy/ozon-membership-mobile-v2.jpg)为 390 × 844 CSS px，截图 375 × 812。以实际布局测量为准。
- 字体使用微软雅黑和 Noto Sans SC，拉丁数字使用 Mona Sans 800、Inter。标题 23 px，金额 40/50 px，权益 14/22 px。文字轮廓清晰，金额略收紧字距，四位价格及单位未截断。权益值靠右，便于跨卡扫描。每张卡七行，保持 32 px 行高。
- 配色保留蓝、绿、琥珀、紫四种强调色与深紫金字按钮。年卡保留淡紫底和阴影，周围沿用门户底色。23 px 圆角，边框按档位着色。参考为纯文字界面，斜带为可读文本，勾选与箭头用已有 Iconify 图标，图标在缩放下清晰。
- 试用、月卡 199 元、季卡 499 元、年卡 1699 元。角标写有效天数。年卡店铺和设备数量按最新要求调整，其余权益沿用规格图。套餐按本次给定的静态规格展示。

## 交互检查

- [x] 内置浏览器验证桌面四列、平板两列、手机单列。2560 px 下内容区宽 1260 px，原收尾横幅高 330 px。手机菜单可定位并收起。
- [x] 已核对页面只显示套餐售价。滚动入场和角标动效适配系统减少动态效果偏好。
- [x] 试用和开通按钮在未登录状态分别跳转登录并携带 /dashboard 和 /vip。未使用生产账号兑换激活码。浏览器控制台无错误，前端类型检查与门户构建通过。

final result: passed
