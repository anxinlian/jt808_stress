// 主程序入口：负责串联配置解析、压测执行、秒级指标落盘和报告生成。
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"math"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"jt808_stress/internal/config"
	"jt808_stress/internal/metrics"
	"jt808_stress/internal/report"
	"jt808_stress/internal/simulator"
	"jt808_stress/internal/storage"
)

func main() {
	// 入口负责整体编排：初始化、运行压测、周期落盘、优雅停止、生成报告。
	cfg, err := config.Parse()
	if err != nil {
		log.Fatalf("parse config failed: %v", err)
	}

	fmt.Println("提示: 压测前请确认文件描述符上限足够，例如 ulimit -n 30000")
	fmt.Printf("启动压测: server=%s vehicles=%d ramp=%d/s defaultInterval=%ds mixedInterval=%v\n",
		cfg.ServerAddr, cfg.VehicleCount, cfg.RampPerSecond, cfg.DefaultInterval, cfg.MixedInterval)
	if cfg.RunDuration > 0 {
		fmt.Printf("限时运行: %v（到时自动停止并生成报告）\n", cfg.RunDuration)
	} else {
		fmt.Println("未设置运行时长: 按 Ctrl+C 手动停止")
	}

	started := time.Now()
	runID := started.Format("20060102_150405")
	baseDir := filepath.Join(cfg.OutputDir, runID)

	writer, err := storage.NewWriter(baseDir, cfg.TimeseriesFile, cfg.RawEventsLogName)
	if err != nil {
		log.Fatalf("init storage failed: %v", err)
	}
	defer func() {
		if err := writer.Close(); err != nil {
			log.Printf("close writer failed: %v", err)
		}
	}()

	collector := metrics.NewCollector(started)
	rootCtx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if cfg.RunDuration > 0 {
		rootCtx, cancel = context.WithTimeout(rootCtx, cfg.RunDuration)
		defer cancel()
	}

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		// 收到信号后统一走 cancel，让所有 goroutine 按同一退出路径收敛。
		sig := <-sigCh
		_ = writer.AppendEvent(fmt.Sprintf("%s received_signal=%s", time.Now().Format(time.RFC3339), sig.String()))
		cancel()
	}()

	go func() {
		// 每秒采样一次指标并落盘，作为后续报告绘图的数据源。
		t := time.NewTicker(time.Second)
		defer t.Stop()
		for {
			select {
			case <-rootCtx.Done():
				return
			case now := <-t.C:
				s := collector.Tick(now)
				if err := writer.AppendSnapshot(s); err != nil {
					log.Printf("append snapshot failed: %v", err)
				}
				// Print live progress so operators can observe run status.
				fmt.Printf("[%-8ds] active=%-6d tps=%-6d sent=%-8d conn_ok=%-6d conn_fail=%-6d ack=%-6d avg_lat=%dms\n",
					s.ElapsedSeconds, s.ActiveConn, s.TPS, s.TotalSent, s.ConnSuccess, s.ConnFail, s.AckCount, s.AvgLatencyMS)
				if s.ElapsedSeconds > 0 && s.ElapsedSeconds%30 == 0 {
					printPhaseConclusion(cfg, s)
				}
			}
		}
	}()

	r := simulator.NewRunner(cfg, collector, writer)
	r.Run(rootCtx)

	if cfg.RunDuration > 0 && errors.Is(rootCtx.Err(), context.DeadlineExceeded) {
		msg := fmt.Sprintf("%s auto_stop reason=deadline duration=%s", time.Now().Format(time.RFC3339), cfg.RunDuration)
		fmt.Println("已到设定运行时间，自动停止压测。")
		_ = writer.AppendEvent(msg)
	}

	ended := time.Now()
	summary := collector.BuildSummary(cfg.ServerAddr, cfg.VehicleCount, cfg.RampPerSecond, cfg.DefaultInterval, ended)
	if err := writer.WriteSummary(cfg.SummaryFileName, summary); err != nil {
		log.Printf("write summary failed: %v", err)
	}
	if err := report.FromCSV(baseDir, cfg.TimeseriesFile, cfg.ReportFileName, summary); err != nil {
		log.Printf("render report failed: %v", err)
	}

	fmt.Printf("压测结束。输出目录: %s\n", baseDir)
}

func printPhaseConclusion(cfg config.Config, s metrics.Snapshot) {
	// 给控制台输出阶段性摘要，便于长时压测时快速观察是否达标。
	attempted := s.ConnSuccess + s.ConnFail
	var connSuccessRate float64
	if attempted > 0 {
		connSuccessRate = float64(s.ConnSuccess) / float64(attempted) * 100
	}
	onlineRate := float64(s.ActiveConn) / float64(cfg.VehicleCount) * 100
	etaRamp := int64(math.Ceil(float64(cfg.VehicleCount) / float64(cfg.RampPerSecond)))

	stage := "爬坡阶段"
	if s.ElapsedSeconds >= etaRamp {
		stage = "稳态观察阶段"
	}

	fmt.Printf(
		"阶段结论[%s @ %ds]: 在线达成 %.2f%% (%d/%d), 建连成功率 %.2f%% (%d/%d), 当前TPS=%d, 平均延迟=%dms, 预计爬坡时长≈%ds\n",
		stage,
		s.ElapsedSeconds,
		onlineRate,
		s.ActiveConn,
		cfg.VehicleCount,
		connSuccessRate,
		s.ConnSuccess,
		attempted,
		s.TPS,
		s.AvgLatencyMS,
		etaRamp,
	)
}
