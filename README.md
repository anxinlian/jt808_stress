# JT808 Stress

JT/T 808-2019 终端压测工具（Golang），用于模拟 50,000+ 车辆在线，按流程发送 `0x0100` 注册、`0x0102` 鉴权，并周期发送 `0x0200` 位置上报，压测结束后自动生成报告。

#### 服务器配置
|配置项|具体参数|
|---|---|
|CPU|Intel 酷睿 i5\-10400（普通办公电脑）|
|内存|16GB DDR4|
|操作系统|Windows 10 企业版 64 位|
|网络环境|局域网内网压测|

#### 测试报告
- 平均消息延迟：328ms。
- 目标并发：50000 台车载终端长连接在线；
- 上报周期：30 秒（行业通用配置）；
- 总消息处理量：累计收发报文 972997 条；
- 连接成功率：成功接入 49783 台，失败仅 217 次，成功率 99\.57%；
- 峰值 TPS：3356（每秒处理超 3300 条 JT808 全类型报文，含定位、心跳、报警等）；

![图片](image/0421_023.png)

## 快速开始

默认（简化版，使用config.go中的默认设置）：

```bash
ulimit -n 120000
go run ./cmd 
```

完整参数示例（按需覆盖默认值）：

```bash
ulimit -n 120000
go run ./cmd \
  -server 127.0.0.1:7611 \
  -vehicles 50000 \
  -ramp 500 \
  -default-interval 30 \
  -mixed-interval=true
```

默认手动停止（Ctrl+C）。也可设定运行时长，**到点自动停止并生成报告**：

```bash
# 跑满 5 分钟
go run ./cmd -duration 5m

# 10 分钟、30 分钟
go run ./cmd -duration 10m
go run ./cmd -duration 30m

# 1 小时 30 分
go run ./cmd -duration 1h30m
```

停止后会在 `reports/<run_id>/` 生成：

- `metrics_timeseries.csv`：秒级指标数据
- `summary.json`：汇总数据
- `events.log`：关键事件日志
- `TestReport.html`：ECharts 可视化报告

## 关键参数

- `-server`：被测 JT808 服务地址，(比如192.168.3.1:9808)
- `-vehicles`：目标并发车辆数 (比如20000)
- `-ramp`：每秒建连数量 (比如100)
- `-default-interval`：默认上报周期（秒） (比如45)
- `-mixed-interval`：是否混合上报周期（5/10/15/30/60，默认大部分 30）
- `-duration`：运行时长后自动停止（默认 `0` = 手动 Ctrl+C）。示例：`5m`、`10m`、`30m`、`1h`
- `-register`：是否发送 0x0100 (默认发送)
- `-auth`：是否发送 0x0102 (默认发送)
- `-output`：输出目录（默认 `reports`）

## 安心联JT808车载监控系统介绍
安心联车载监控系统支持JT/T808, JT/T809, JT/T1077, JT/T1078, T/JSATL11-2017, T/JSATL12-2017等技术协议

#### 技术栈

```
后端：
    技术栈：jdk17/jdk21、Springboot3.5、MySQL8、Mybatis-plus、Redis、Mongodb
web端：
    技术栈：vue3、typeScript3、vite2、elementPlus
app端：
    技术栈：uniapp
```

#### 演示地址

```
账号：cctest
密码：abcd.1234
电脑访问：https://iov.xlhd.cloud/
手机访问：可以在苹果AppStore、安卓各大应用商店、微信小程序搜索“安心联“安装/打开
```

#### 联系方式
![图片](image/wechat.jpg)