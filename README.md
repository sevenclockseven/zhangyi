# 易记 (YiJi)

轻量级记账系统。

## ✨ 特性

- 🖥️ **单机运行** — 双击即用，零配置，无需安装数据库
- 📊 **多账套管理** — 每个客户独立账套，互不干扰
- 🏭 **行业适配** — 7个行业科目模板（基础/制造/零售/服务/建筑/运输/农业）
- 📝 **凭证管理** — 录入、审核、记账、反审核、反记账、作废、恢复、批量操作
- 📒 **账簿查询** — 科目余额表、总账、日记账、多栏账
- 📈 **标准报表** — 资产负债表、利润表、现金流量表、自定义报表引擎
- 🔧 **辅助核算** — 8个维度（客户/供应商/部门/项目/员工/仓库/门店/银行）+ 现金流量项目，支持扩展字段、批量导入导出
- 👤 **用户管理** — JWT认证、密码修改、角色权限（管理员创建用户）
- 🔐 **账套权限** — 管理员分配用户可访问的账套及读写权限
- 📋 **操作日志** — 自动记录非GET请求，按模块/操作/用户筛选
- 💾 **自动备份** — 定时备份(SQLite/PG)、手动备份、一键恢复
- 🗄️ **数据库可切换** — SQLite(默认零配置) / PostgreSQL(生产环境)
- 📱 **移动端适配** — 响应式布局，手机可用
- 🚀 **Docker部署** — Docker Compose 一键部署
- 🏗️ **设备管理** — 资产分类、卡片CRUD、折旧计提(直线法)、自动凭证、导入导出
- 📦 **进销存管理** — 商品档案、采购入库、销售出库、收付款、库存报表、自动生成凭证

## 📦 部署

### Docker Compose（推荐）

```yaml
services:
  zhangyi:
    image: ghcr.io/sevenclockseven/zhangyi:latest
    container_name: zhangyi
    restart: unless-stopped
    ports:
      - "8080:8080"
    volumes:
      - zhangyi-data:/app/data
      - zhangyi-backups:/app/backups
    environment:
      - TZ=Asia/Shanghai
      # 安全配置（必填，否则每次启动随机生成）
      - JWT_SECRET=your-random-secret-key-here
      - ADMIN_PASSWORD=your-admin-password
      # CORS白名单（逗号分隔）
      # - CORS_ORIGINS=https://your-domain.com
      # 数据库切换（默认SQLite，取消注释启用PostgreSQL）
      # - DB_DRIVER=postgres
      # - DB_DSN=host=postgres user=zhangyi password=*** dbname=zhangyi port=5432 sslmode=disable
      # 备份配置
      # - BACKUP_SCHEDULE=24h  # disabled/hourly/6h/24h
    healthcheck:
      test: ["CMD", "curl", "-f", "http://localhost:8080/api/health"]
      interval: 30s
      timeout: 3s
      retries: 3

volumes:
  zhangyi-data:
  zhangyi-backups:
```

### Windows 本地运行

#### 默认 SQLite（零配置，推荐）

直接双击 `zhangyi.exe` 即可，数据自动保存在 `data/zhangyi.db`。

#### 切换到 PostgreSQL

**方式一：CMD 命令行**

```cmd
set DB_DRIVER=postgres
set DB_DSN=host=localhost user=zhangyi password=你的密码 dbname=zhangyi port=5432 sslmode=disable
zhangyi.exe
```

**方式二：PowerShell**

```powershell
$env:DB_DRIVER="postgres"
$env:DB_DSN="host=localhost user=zhangyi password=你的密码 dbname=zhangyi port=5432 sslmode=disable"
.\zhangyi.exe
```

**方式三：写 bat 脚本（一劳永逸）**

创建 `start.bat` 文件，内容如下：

```bat
@echo off
set DB_DRIVER=postgres
set DB_DSN=host=localhost user=zhangyi password=你的密码 dbname=zhangyi port=5432 sslmode=disable
zhangyi.exe
```

以后双击 `start.bat` 即可启动。

> ⚠️ 切换数据库前请确保 PostgreSQL 已安装并运行，且已创建 `zhangyi` 数据库。

### Mac/Linux 本地运行

```bash
# 默认SQLite
chmod +x zhangyi
./zhangyi

# 切换PostgreSQL
DB_DRIVER=postgres DB_DSN="host=localhost user=zhangyi password=*** dbname=zhangyi port=5432" ./zhangyi
```

## 🔧 环境变量

| 变量 | 默认值 | 说明 |
|------|--------|------|
| PORT | 8080 | 服务端口 |
| JWT_SECRET | 随机生成 | JWT签名密钥（**生产环境必填**） |
| ADMIN_PASSWORD | 随机生成 | 管理员初始密码（**生产环境必填**，首次登录后请修改） |
| CORS_ORIGINS | localhost:8080 | CORS允许源（逗号分隔） |
| DB_DRIVER | sqlite | 数据库驱动：sqlite / postgres |
| DB_DSN | data/zhangyi.db | 数据库连接串（SQLite为文件路径，PG为连接串） |
| BACKUP_SCHEDULE | 24h | 备份周期：disabled / hourly / 6h / 24h |
| BACKUP_DIR | backups | 备份文件目录 |

> ⚠️ 首次启动时若未设置 `JWT_SECRET` 和 `ADMIN_PASSWORD`，系统会随机生成并打印在日志中。请记录并设置到环境变量。

## 🔐 默认账号

- 管理员：admin / （密码在首次启动时随机生成，查看容器日志获取）
- 登录后请立即修改默认密码

## 📋 版本

当前版本：v0.10.10

## 📝 版本记录

| 版本 | 日期 | 内容 |
|------|------|------|
| v0.10.10 | 2026-12-18 | 修复辅助核算CSV导入中文乱码：自动识别UTF-8/UTF-16/GBK(GB18030)编码并规范CSV解析 |
| v0.10.9 | 2026-12-18 | 科目管理新增CSV导入/导出；导入时已存在编码自动忽略并汇总提示，不中断整批导入 |
| v0.10.8 | 2026-12-18 | 修复科目树刷新后消失（科目编码唯一校验 + 前端科目树重复编码/孤立节点容错）；清理账套重复科目数据；同步模板改为v2模板优先，修复房地产业账套同步500；辅助核算新增“门店”(store)维度，支持系统设置/科目/凭证/导入导出，voucher_items新增aux_store_id列 |
| v0.10.7 | 2026-09-05 | 凭证管理UX优化：删除行按钮hover显示删除文字；凭证上下切换查看/编辑弹窗导航；新增凭证日期默认对齐账期最后一天；备份恢复改为VACUUM INTO二进制备份并兼容旧SQL dump |
| v0.10.6 | 2026-07-03 | 权限系统修复：登录返回book_permissions；listBooks按book_users过滤账套可见性；修复c.GetInt类型不匹配导致普通用户看不到账套；前端book store新增isAdmin/canWrite权限控制；所有页面写操作按钮加v-if权限守卫；系统设置管理tab仅admin可见；对抗性审查修复：listBooks显式类型断言、DB错误检查、App.vue onMounted try-catch、日志清理上限 |
| v0.10.5 | 2026-07-03 | 数据安全+逻辑修正+数据隔离：凭证操作事务化(postVoucher/unpostVoucher/batchPost)；voidPayment改为红字冲销；voidSales冲销流水用成本价；库存报表纳入冲销流水类型；凭证/资产分类book_id隔离；updateVoucher借贷平衡校验；批量操作使用实际用户名 |
| v0.10.4 | 2026-07-03 | 资产分类按账套隔离(book_id) + 折旧科目配置UI + 凭证管理分页 + 账期选择器 + 设备/进销存切换账套修复 + build-binary.yml Go版本修复 |
| v0.10.3 | 2026-07-02 | 报表数据修复(evalFormula/JE方向/利润表PeriodCredit/PeriodDebit/资产负债表contra-account) + 费用构成饼图(子科目汇总+万单位) + 库存汇总修复(GORM字段映射) |
| v0.10.2 | 2026-07-02 | 前端Bug修复(图表切换ECharts引用/费用统计合计行重复/进销存毛利列) |
| v0.10.1 | 2026-07-02 | 报表数据修复(sumUp累加/现金流量表列名修正) |
| v0.10.0 | 2026-07-02 | 进销存管理模块(商品/采购入库/销售出库/收付款/库存报表/自动生成凭证) |
| v0.9.3 | 2026-07-01 | 图表分析（收支趋势/费用构成/利润趋势ECharts）+ 图表导出PNG/打印；现金流量表改进（未标记凭证检测+勾稽校验+期初期末余额展示） |
| v0.9.2 | 2026-06-30 | 对抗性代码审查修复：BookWritable中间件生效（只读用户无法写入）；切换账套请求竞态取消；Books.vue内存泄漏修复；资产卡片book_id校验；多处错误吞没修复（事务回滚+前端错误反馈） |
| v0.9.1 | 2026-06-30 | 安全加固：JWT密钥/管理员密码改环境变量随机生成；备份操作禁用sh -c改exec.Command；路径穿越防护；CORS改白名单；注册BookAccess账套级授权中间件；审计字段改实际用户；角色越权防护；登录限流；禁用公开注册；设备管理CSV导入导出 |
| v0.9.0 | 2026-06-30 | 设备管理Phase A(资产分类/卡片CRUD/折旧计提/自动凭证/导入导出) + 数据库兼容基础设施 + Go 1.25升级 + JS字符串转义修复 |
| v0.8.5 | 2026-06-29 | 账套启用/禁用状态切换修复（@v-model 双向绑定导致状态翻转）；利润表取数修复（单边发生额替代净额）；资产负债表合计行修复（加 prop 属性）；科目余额表一级科目颜色权重提升（覆盖 E+ 全量 CSS）；费用表合计行修复；Dockerfile 修复（alpine 镜像移除+aliyun CDN） |
| v0.8.4 | 2026-06-28 | 科目余额表树形化+可折叠+一级科目颜色标识+父节点金额自动汇总；账簿查询拆分为总账/现金日记账/银行日记账；修复辅助核算扩展字段 |
| v0.8.3 | 2026-06-28 | 修复辅助核算扩展字段丢失问题 |
| v0.8.2 | 2026-06-28 | 修复账套权限过滤和备份恢复功能 |
| v0.8.1 | 2026-06-28 | 修复登录后用户信息刷新+重置密码弹窗优化 |
| v0.8.0 | 2026-06-28 | Phase3 完成：数据库可切换(SQLite/PG)+自动备份+操作日志+账套权限+前端Settings完善 |
| v0.7.5 | 2026-06-28 | 科目余额表树形化+可折叠+一级科目颜色标识+父节点金额自动汇总 |
| v0.7.4 | 2026-06-26 | 期末处理逻辑修正(结转简化+反结账自动删除+事务一致性) |
| v0.7.0 | 2026-06-26 | 拆分handlers.go+前端API层+Element Plus按需引入 |
| v0.6.0 | 2026-06-26 | 模板体系重构：行业×纳税人×准则科目模板 |
| v0.5.0 | 2026-06-25 | Phase2 完成：自定义报表引擎+凭证模板+数据导入导出 |
| v0.3.0 | 2026-06-25 | 现金流量表+凭证作废+日记账+多栏账+移动端适配 |
| v0.2.0 | 2026-06-25 | 用户管理(JWT)+登录页+期末处理 |
| v0.1.0 | 2026-06-25 | 初始版本：账套/科目/凭证/报表/辅助核算 |
