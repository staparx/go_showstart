# go_showstart（个人维护分支）

这是 [staparx/go_showstart](https://github.com/staparx/go_showstart) 的个人维护分支，目标是让当前版本的代码、配置示例和可执行文件可以直接使用。原项目的接口和页面行为可能随秀动服务端变化，本项目不保证任何活动一定购票成功。

- 本仓库：<https://github.com/lijf145/go_showstart>
- 可执行文件：<https://github.com/lijf145/go_showstart/releases>
- 原仓库：<https://github.com/staparx/go_showstart>
- 当前改动对应的上游 PR：<https://github.com/staparx/go_showstart/pull/42>

## 重要说明

1. `read_only` 只读取活动、票档、库存字段和观演人列表；`dry_run` 会完成确认和参数构造，但不会调用真实下单接口；只有 `order` 模式会创建订单。
2. `order` 模式可能产生真实的未支付订单。程序不会自动点击支付宝/微信支付，也不会绕过图形验证码；拿到订单标识后需要用户自行到秀动完成支付。
3. 候补订单必须支付成功后才会进入持续候补流程。创建未支付订单不等于已经获得候补资格或占住最终库存。
4. 部分活动开票后只允许 App 购买，或要求图形验证码、人工风控验证；遇到这些情况程序会停止或提示人工处理。
5. 请只使用自己的账号和观演人信息，不要把 `config.yaml`、token、cookie、sign、手机号或身份证信息提交到 GitHub。

## 快速开始

### 直接使用 Release

1. 从本仓库的 [Releases](https://github.com/lijf145/go_showstart/releases) 下载对应系统的压缩包。
2. 解压后复制 `config.example.yaml` 为同目录的 `config.yaml`，填入自己的秀动 WAP 鉴权信息和活动配置。
3. 第一次运行建议保持 `system.mode: "read_only"`，确认活动、场次、票档、库存和观演人列表正确。
4. 再使用 `system.mode: "dry_run"` 检查确认参数和金额；确认无误后才改为 `system.mode: "order"`。
5. Windows 运行 `go_showstart.exe`；Linux/macOS 运行对应的 `go_showstart-*` 文件。程序会从可执行文件目录或当前工作目录寻找 `config.yaml`。
6. `keep_alive: true` 时流程结束后进程会保持运行，按 `Ctrl+C` 退出。

### 从源码构建

需要 Go 1.21 或更高版本：

```bash
go test ./...
go vet ./...
go build -trimpath -o go_showstart .
```

## 配置要点

### system

- `mode`: `read_only`、`dry_run` 或 `order`。
- `max_goroutine`: 并发上限；建议保持为 `1`。
- `max_orders`: 单次运行最多处理的目标票档数量；建议保持为 `1`。
- `max_attempts`: 明确可重试响应的最多下单次数；`0` 表示由 `retry_window_seconds` 限制窗口。
- `retry_window_seconds`: “未开售、排队中、抢票中、限流、稍后再试”等临时响应的重试窗口，默认 `120` 秒。
- `allow_unopened_probe`: 诊断开关，正式抢票必须保持 `false`；开启可能在未开售时创建未支付订单。
- `auto_alternate_on_sold_out`: 默认 `true`。普通购票明确无库存后，只有接口返回 WAP 候补状态 `saleStatus=13` 才会切换候补流程。
- `keep_alive`: 订单流程结束后是否保持进程。
- `min_interval` / `max_interval`: 指数退避范围，默认约 `400ms` 至 `2200ms`，并带少量随机抖动。

程序还会在开票前约两分钟（不足两分钟则立即）刷新短期 token，使用活动详情和账号观演人接口校验登录状态；运行期间约每两分钟加 `0–30` 秒随机延迟再次检查凭据。失效时会停止自动提交。

### showstart

登录 [秀动 WAP](https://wap.showstart.com)，在浏览器开发者工具的 Network 面板中找到已登录请求，按 `config.example.yaml` 的字段填写 `sign`、`token`、`cookie`、`st_flpv`、`cusid` 等信息。鉴权信息只保存在本地 `config.yaml`，不要公开。

### ticket

- `activity_id`: 活动 ID，可从活动页 URL 获取。
- `start_time`: 抢票时间；留空时优先使用接口返回的票档开售时间。
- `selection_mode`: `interactive` 启动时列出接口返回的票档，直接回车默认选择最贵的可用票档；`configured` 严格使用 `list`。
- `list`: 配置场次、价格；同价存在多个票档时填写 `ticket_id` 或 `ticket_type` 精确匹配。
- `people`: 观演人接口失败时的备用姓名。正常启动时程序会读取当前账号观演人列表，让用户选择一位备用，即使开票前暂不要求实名也会提前准备。

`config.activity-308066.example.yaml` 是活动 308066 的配置模板，只含示例字段，不含真实鉴权信息。

## 运行流程和安全行为

- 服务器 `Date` 会用于估算时钟偏移，开票等待按校准后的服务器时间计算。
- 同一目标只允许一个下单请求在途；返回 `orderId`、`orderSn` 或 `orderJobKey` 后停止其他提交。
- 订单响应为标量、对象、`pending` 或不同订单标识格式时会进行兼容解析；结果不明确时停止并提示人工核验，避免盲目重复下单。
- 普通购票无库存后会重新读取票档；仅当当前票档明确为 WAP 候补状态时，才按网页流程使用 `orderType=2` 和 `isAlternate=1` 提交候补。
- 候补订单和普通订单都需要用户自行完成支付；程序只负责提交、查询订单结果并停在支付前。
- 程序不保证库存、不绕过验证码、不保证支付成功，也不保证服务端接口长期不变。

## 邮件通知

可选配置 `smtp_email` 发送订单结果邮件。请使用邮箱服务商的授权码，不要把密码或授权码提交到 GitHub。

## 参与贡献

欢迎提交 Issue 或 Pull Request。提交前请确认：

- `go test ./...`、`go vet ./...` 和构建均通过；
- 示例配置不包含真实 token、cookie、sign、手机号或身份证信息；
- 说明实际验证过的接口、活动类型和已知限制。

本软件免费使用，仅作为个人购票辅助工具，请遵守平台规则和相关法律法规。
