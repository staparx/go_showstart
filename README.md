# go_showstart
## 项目介绍
go_showstart是一个基于golang的秀动抢票工具，可以帮助用户快速抢票。

## 注意事项：
    1.目前并没有识别所有的参数类型，只支持了部分参数类型，欢迎大家提交PR。
    2.本项目只是个辅助工具，不能保证一定能抢到票，只是提高抢票成功率
    3.存在一些活动开票前支持wap端抢票，但是开票后只能在app端抢票的情况，故千万不能只依赖本项目！

## 使用说明
1. 在 [Releases](https://github.com/staparx/go_showstart/releases)中，下载对应系统的可执行文件。
2. 参考`config.example.yaml`文件，配置文件名为`config.yaml`；可放在可执行文件同级目录，或本项目 `bin\\go_showstart.exe` 对应的 `go_showstart` 源码目录中。
3. 正式运行时将 `system.mode` 设置为 `order`，执行可执行文件即可；流程结束后默认保持进程，按 `Ctrl+C` 退出。
4. 使用前，请登陆App 提前完成观演人实名信息；程序启动后会读取账号观演人列表，让用户选择一位备用，即使开票前判断为无需实名，开票前仍会提前准备。
5. 若为实体票寄送，请提前填写好收货地址，并设置默认地址，程序会自动填写地址为默认地址。

## 配置说明

### system
- mode: `read_only` 只读取活动和票档；`dry_run` 构造订单确认参数但不调用下单接口；`order` 才允许进入下单流程
- max_goroutine: 最大并发数
- max_orders: 单次运行最多处理的目标票档数量，建议保持为 `1`
- max_attempts: 对“未开售/排队中/抢票中/限流”等明确可重试响应的最多提交次数；`0` 表示由 `retry_window_seconds` 限制窗口内重试，已获得订单标识后不会继续提交
- retry_window_seconds: 可重试窗口，默认 `120` 秒；窗口结束后停止并提示人工核验
- allow_unopened_probe: 仅诊断开关，默认 `false`；正式抢票不要开启，开启后会绕过 `saleStatus=4` 的保护并发送一次真实下单请求，可能产生未支付订单
- auto_alternate_on_sold_out: 默认 `true`；普通购票确认或下单明确返回无库存后，如果票档接口变为 WAP 候补状态 `saleStatus=13`，程序会按网页“参与候补”流程重新确认并提交候补订单；不会自动点击支付
- keep_alive: 订单流程结束后是否保持进程，按 `Ctrl+C` 退出；正式运行建议开启
- min_interval/max_interval: 指数退避间隔范围，默认约 `400ms` 起步、上限 `2200ms`，并加入少量抖动；单协调器只允许一个下单请求在途
- 登录凭据监测：正式 `order` 模式下，程序每约 `2` 分钟加 `0–30` 秒随机延迟，刷新短期 token，并同时校验活动详情的 `isLogin` 和账号观演人管理接口；检查失败会停止自动抢票，不会继续提交

### showstart
1. [登陆秀动网页版](https://wap.showstart.com)
2. F12打开浏览器开发者工具，刷新页面找到请求信息。如图：
![img.png](./docs/img.png)
3. 切换到缓存选项卡，找到其他对应字段信息，填写到配置中，如图：
![img_1.png](docs/img_1.png)


### ticket
- activity_id: 活动id（进入到活动后，可以通过url查看到ID）
- start_time: 抢票时间
- selection_mode: `interactive` 启动时列出接口返回的全部票档，直接回车默认选择最贵的可用票档；`configured` 才严格使用 `list`
- list: 抢票信息，
  - session：场次
  - price：价格
  - ticket_id：可选；同一价格有多个票档时必须填写
  - ticket_type：可选；同一价格有多个票档时可作为替代标识
- people: 账号观演人接口不可用时的备用姓名；正常情况下启动时会从账号观演人列表中选择一位，并按一位观演人准备订单

### 安全行为
- 下单请求采用单协调器，同一目标只有一个请求在途。
- 程序会在目标开票时间前 2 分钟（不足 2 分钟则立即）刷新 token，并用活动详情接口验证登录状态；校验失败不会盲目提交。
- 开票时会依据接口返回的“未开售/排队中/抢票中/限流/稍后再试”等临时状态，在重试窗口内指数退避；“参数不可重复提交”、售罄、App-only 等不明确或终止状态不会自动重试。
- 普通购票明确返回“无库存/余票不足”时，会重新读取票档；只有接口公开当前 WAP 候补状态 `saleStatus=13` 才会切换为候补确认（`orderType=2`），并在订单请求中标记 `isAlternate=1`。如果仍未返回候补状态，程序停止，不会把普通订单重复提交成未知请求。
- 候补订单也会进入正常的异步订单结果查询；获得 `orderId/orderSn` 后程序停止，用户仍需到秀动订单页完成支付。若服务端要求图形验证码，程序会报告需要人工处理，不绕过验证码。
- HTTP `Date` 会用于估算服务器时钟偏移，倒计时和开票等待按校准后的服务器时间计算。
- 接口返回 `orderSn`、`orderId` 或 `orderJobKey` 后，程序停止其他提交；没有可核验标识的成功响应也会停止并要求人工核验，不会盲目重复下单。
- 修改代码后建议先用 `read_only`，再用 `dry_run`，确认票档、观演人和金额后才切换为 `order`。


### smtp_email
- enable: 1 开启 0 关闭
- host: `"smtp.qq.com"` 邮箱服务器
- username: `"...@qq.com"` SMTP邮箱
- password: `""`  SMTP邮箱服务授权码
- email_to: `"...@qq.com"` 接收消息邮箱


## 自主开发
介绍部分参数定义，方便大家自主开发。调用秀动的接口方法在`client`文件夹中。
### cusat和cusid
- 代码：/client/service.go/GetToken()
- 返参：`access_token`用于Header的cusat`id_token`用于Header的cusid

### traceId
- 代码：/util/trace.go/GenerateTraceId()
- 返参：`traceId`用于Header的traceId
- 解释：`traceId`是一个唯一标识，用于标识请求的唯一性，具体生成方式可以参考代码。由随机数和时间戳组成。

### crpsign
- 代码：/util/sign.go/GenerateSign()
- 返参：`crpsign`用于Header的crpsign
- 解释：`crpsign`是一个加密字段，用于校验请求的合法性，具体加密方式可以参考代码。每次请求时都需要将cusat、cusid、traceId、path等字段拼接后进行Md5加密，得到`crpsign`字段。

### 特殊请求
- 代码：/util/aes.go/AESEncrypt()
- 返参：`data`字段内容
- 解释：部分请求需要对请求参数进行加密，具体加密方式可以参考代码。需要将请求参数进行AES加密，得到`data`字段内容。

### 代补充参数
- 代码：/vars/const.go
- 解释：
  - EncryptPathMap：特殊请求，需要加密的请求路径。
  - NeedCpMap：根据请求返参的buy_type，判断是否需要填写观演人信息的票务类型。
  - NeedAdress: 根据请求返参的TicketType，判断是否需要填写收货地址的票务类型。
  - SaleStatusMap：未使用，记录了已知的返参值对应的票务状态。


## 写在最后
本软件免费使用，请勿轻信他人。希望大家能原价购买到心仪的票，见到自己想见的人。

```diff
- 请勿使用本软件用于获利 本软件仅用于学习使用
- 希望大家能够遵守相关法律法规，不要用于非法用途。
```


## 贡献者
因原作者本身工作原因，无法及时更新，特此开源，希望大家能够一起完善。

感谢提交PR的小伙伴们

<a href="https://github.com/staparx/go_showstart/graphs/contributors">
  <img src="https://contrib.rocks/image?repo=staparx/go_showstart" />
</a>
