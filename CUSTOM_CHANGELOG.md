# ModuRelay Custom Changelog

## Unreleased

### Added
- 新增 ModuRelay 品牌体系
- 新增二开分支和上游同步规范
- 新增前端集中品牌配置 `frontend/src/config/brand.ts`
- 新增临时品牌图标 `frontend/public/modurelay-mark.svg`
- 新增 `BRANDING.md` 与 `NOTICE.md`
- 重写 `README.md` / `README_CN.md` / `README_JA.md` 为 ModuRelay 官方说明文档
- 新增计费观测可靠性迁移 291/292、持久化对账游标、受限后台数据库池和后台任务自动恢复机制
- 新增 `deploy/loadtest` 标准库容量发生器，覆盖 SSE/JSON 协议测量、分片合并、故障夹具及合成自测报告

### Changed
- 用户可见默认品牌由 Sub2API 调整为 ModuRelay（前端标题、登录相关布局、引导文案、设置默认值、GitHub 链接）
- 后端默认站点名与合规确认短语调整为 ModuRelay
- 前端包名调整为 `modurelay-frontend`
- 移除指向上游促销站点的代理广告外链
- 移除 README 中上游赞助商广告、邀请码与推广邮箱，改为指向上游原仓库查看赞助信息
- 计费对账任务运行状态与计费数据完整性状态分离；历史 recording gap、覆盖不足和归档证据缺口继续保留并明确标记
- 对账扫描改为有界增量游标、数据库忙时跳过和小型后台 writer pool，避免监控查询挤占网关计费连接

### Fixed
- 修复品牌改造引入的空 Vue 模板 ESLint 错误与 Go 文件 UTF-8 BOM
- 对齐 API contract 默认 `site_name` 断言为 ModuRelay
- 修复后台 worker 因历史缺口持续显示任务失败、Pod 退出导致观察缺口未持久化以及旧归档 settlement evidence 误恢复的问题
- 保持真实余额、订阅、账单和幂等结算事务不变；自动恢复只核对已有持久化证据，不执行无证据补扣
