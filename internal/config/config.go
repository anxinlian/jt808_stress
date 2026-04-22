// 配置模块：集中定义命令行参数、默认值和基础参数校验。
package config

import (
	"flag"
	"fmt"
	"path/filepath"
	"strings"
	"time"
)

type Config struct {
	ServerAddr       string
	VehicleCount     int
	RampPerSecond    int
	DefaultInterval  int
	MixedInterval    bool
	OutputDir        string
	RunDuration      time.Duration
	WriteTimeout     time.Duration
	ReadTimeout      time.Duration
	ConnectTimeout   time.Duration
	EnableRegister   bool
	EnableAuth       bool
	ReportFileName   string
	SummaryFileName  string
	TimeseriesFile   string
	RawEventsLogName string
}

func Parse() (Config, error) {
	cfg := Config{}

	flag.StringVar(&cfg.ServerAddr, "server", "192.168.3.9:9808", "JT808系统服务地址，格式 host:port")
	flag.IntVar(&cfg.VehicleCount, "vehicles", 50000, "目标并发车辆数")
	flag.IntVar(&cfg.RampPerSecond, "ramp", 100, "爬坡阶段每秒新建连接数")
	flag.IntVar(&cfg.DefaultInterval, "default-interval", 30, "默认位置上报周期（秒）")
	flag.BoolVar(&cfg.MixedInterval, "mixed-interval", true, "是否启用混合上报周期：5/10/15/30/60 秒（以 30 秒为主）")
	flag.StringVar(&cfg.OutputDir, "output", "reports", "报告输出目录")
	flag.DurationVar(&cfg.RunDuration, "duration", 0, "运行时长，到时自动停止（0 表示直到 Ctrl+C）。示例：5m、10m、30m、1h")
	flag.DurationVar(&cfg.WriteTimeout, "write-timeout", 5*time.Second, "套接字写超时")
	flag.DurationVar(&cfg.ReadTimeout, "read-timeout", 0, "套接字读超时（0 表示不设置截止时间）")
	flag.DurationVar(&cfg.ConnectTimeout, "connect-timeout", 5*time.Second, "连接超时")
	flag.BoolVar(&cfg.EnableRegister, "register", true, "连接后是否发送 0x0100 注册报文")
	flag.BoolVar(&cfg.EnableAuth, "auth", true, "连接后是否发送 0x0102 鉴权报文")
	flag.StringVar(&cfg.ReportFileName, "report-file", "TestReport.html", "HTML 报告文件名")
	flag.StringVar(&cfg.SummaryFileName, "summary-file", "summary.json", "汇总 JSON 文件名")
	flag.StringVar(&cfg.TimeseriesFile, "timeseries-file", "metrics_timeseries.csv", "时序指标 CSV 文件名")
	flag.StringVar(&cfg.RawEventsLogName, "events-file", "events.log", "原始事件日志文件名")

	flag.Parse()

	if cfg.VehicleCount <= 0 {
		return cfg, fmt.Errorf("vehicles must be > 0")
	}
	if cfg.RampPerSecond <= 0 {
		return cfg, fmt.Errorf("ramp must be > 0")
	}
	if cfg.DefaultInterval <= 0 {
		return cfg, fmt.Errorf("default-interval must be > 0")
	}
	if !strings.Contains(cfg.ServerAddr, ":") {
		return cfg, fmt.Errorf("server must be host:port")
	}
	if cfg.RunDuration < 0 {
		return cfg, fmt.Errorf("duration must not be negative")
	}

	cfg.OutputDir = filepath.Clean(cfg.OutputDir)
	cfg.ReportFileName = filepath.Clean(cfg.ReportFileName)
	cfg.SummaryFileName = filepath.Clean(cfg.SummaryFileName)
	cfg.TimeseriesFile = filepath.Clean(cfg.TimeseriesFile)
	cfg.RawEventsLogName = filepath.Clean(cfg.RawEventsLogName)

	return cfg, nil
}
