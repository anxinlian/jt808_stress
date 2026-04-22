// 存储模块：负责秒级指标、事件日志和最终汇总结果的文件落盘。
package storage

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"jt808_stress/internal/metrics"
)

type Writer struct {
	baseDir string

	mu       sync.Mutex
	csvFile  *os.File
	csvW     *csv.Writer
	eventLog *os.File
}

func NewWriter(baseDir, timeseriesName, eventName string) (*Writer, error) {
	// 同一 run 目录下初始化时序 CSV（含表头）和事件日志文件。
	if err := os.MkdirAll(baseDir, 0o755); err != nil {
		return nil, err
	}

	csvPath := filepath.Join(baseDir, timeseriesName)
	f, err := os.Create(csvPath)
	if err != nil {
		return nil, err
	}
	cw := csv.NewWriter(f)
	if err := cw.Write([]string{
		"timestamp", "elapsed_seconds", "active_conn", "tps",
		"total_sent", "conn_success", "conn_fail", "ack_count", "avg_latency_ms",
	}); err != nil {
		_ = f.Close()
		return nil, err
	}
	cw.Flush()
	if err := cw.Error(); err != nil {
		_ = f.Close()
		return nil, err
	}

	eventFile, err := os.Create(filepath.Join(baseDir, eventName))
	if err != nil {
		_ = f.Close()
		return nil, err
	}

	return &Writer{
		baseDir:  baseDir,
		csvFile:  f,
		csvW:     cw,
		eventLog: eventFile,
	}, nil
}

func (w *Writer) BaseDir() string {
	return w.baseDir
}

func (w *Writer) AppendSnapshot(s metrics.Snapshot) error {
	// 通过互斥锁保证并发写入时 CSV 行不交叉。
	w.mu.Lock()
	defer w.mu.Unlock()
	row := []string{
		s.Timestamp,
		fmt.Sprintf("%d", s.ElapsedSeconds),
		fmt.Sprintf("%d", s.ActiveConn),
		fmt.Sprintf("%d", s.TPS),
		fmt.Sprintf("%d", s.TotalSent),
		fmt.Sprintf("%d", s.ConnSuccess),
		fmt.Sprintf("%d", s.ConnFail),
		fmt.Sprintf("%d", s.AckCount),
		fmt.Sprintf("%d", s.AvgLatencyMS),
	}
	if err := w.csvW.Write(row); err != nil {
		return err
	}
	w.csvW.Flush()
	return w.csvW.Error()
}

func (w *Writer) AppendEvent(event string) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	_, err := w.eventLog.WriteString(event + "\n")
	return err
}

func (w *Writer) WriteSummary(filename string, summary metrics.Summary) error {
	// 汇总快照在结束阶段写入，和时序文件对应同一次 run。
	w.mu.Lock()
	defer w.mu.Unlock()
	data, err := json.MarshalIndent(summary, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(w.baseDir, filename), data, 0o644)
}

func (w *Writer) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.csvW != nil {
		w.csvW.Flush()
	}
	var firstErr error
	if w.csvW != nil && w.csvW.Error() != nil {
		firstErr = w.csvW.Error()
	}
	if w.csvFile != nil {
		if err := w.csvFile.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	if w.eventLog != nil {
		if err := w.eventLog.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}
