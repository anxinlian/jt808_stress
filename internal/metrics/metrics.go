// 指标模块：并发安全地聚合连接/吞吐/延迟数据并产出秒级快照与汇总。
package metrics

import (
	"sync"
	"sync/atomic"
	"time"
)

type Snapshot struct {
	Timestamp      string `json:"timestamp"`
	ElapsedSeconds int64  `json:"elapsed_seconds"`
	ActiveConn     int64  `json:"active_conn"`
	TPS            int64  `json:"tps"`
	TotalSent      int64  `json:"total_sent"`
	ConnSuccess    int64  `json:"conn_success"`
	ConnFail       int64  `json:"conn_fail"`
	AckCount       int64  `json:"ack_count"`
	AvgLatencyMS   int64  `json:"avg_latency_ms"`
}

type Summary struct {
	StartedAt      time.Time `json:"started_at"`
	EndedAt        time.Time `json:"ended_at"`
	DurationSec    int64     `json:"duration_sec"`
	Server         string    `json:"server"`
	TargetVehicles int       `json:"target_vehicles"`
	RampPerSecond  int       `json:"ramp_per_second"`
	DefaultIntSec  int       `json:"default_interval_sec"`
	TotalSent      int64     `json:"total_sent"`
	ConnSuccess    int64     `json:"conn_success"`
	ConnFail       int64     `json:"conn_fail"`
	ActiveConn     int64     `json:"active_conn"`
	AckCount       int64     `json:"ack_count"`
	AvgLatencyMS   int64     `json:"avg_latency_ms"`
	PeakTPS        int64     `json:"peak_tps"`
}

type Collector struct {
	started time.Time

	activeConn  atomic.Int64
	totalSent   atomic.Int64
	connSuccess atomic.Int64
	connFail    atomic.Int64
	ackCount    atomic.Int64

	latencyCount atomic.Int64
	latencySumUS atomic.Int64

	mu          sync.Mutex
	snapshots   []Snapshot
	lastSent    int64
	peakTPS     int64
	lastElapsed int64
}

func NewCollector(started time.Time) *Collector {
	return &Collector{
		started:   started,
		snapshots: make([]Snapshot, 0, 4096),
	}
}

func (c *Collector) IncConnSuccess() {
	c.connSuccess.Add(1)
	c.activeConn.Add(1)
}

func (c *Collector) IncConnFail() {
	c.connFail.Add(1)
}

func (c *Collector) DecActiveConn() {
	c.activeConn.Add(-1)
}

func (c *Collector) IncSent() {
	c.totalSent.Add(1)
}

func (c *Collector) ObserveAck(latency time.Duration) {
	c.ackCount.Add(1)
	c.latencyCount.Add(1)
	c.latencySumUS.Add(latency.Microseconds())
}

func (c *Collector) Tick(now time.Time) Snapshot {
	// 秒级快照：计算本秒 TPS，并把累计统计投影到可落盘结构。
	totalSent := c.totalSent.Load()
	tps := totalSent - c.lastSent
	c.lastSent = totalSent
	if tps > c.peakTPS {
		c.peakTPS = tps
	}

	latCount := c.latencyCount.Load()
	latSum := c.latencySumUS.Load()
	var avgMS int64
	if latCount > 0 {
		avgMS = (latSum / latCount) / 1000
	}

	elapsed := int64(now.Sub(c.started).Seconds())
	c.lastElapsed = elapsed
	s := Snapshot{
		Timestamp:      now.Format(time.RFC3339),
		ElapsedSeconds: elapsed,
		ActiveConn:     c.activeConn.Load(),
		TPS:            tps,
		TotalSent:      totalSent,
		ConnSuccess:    c.connSuccess.Load(),
		ConnFail:       c.connFail.Load(),
		AckCount:       c.ackCount.Load(),
		AvgLatencyMS:   avgMS,
	}
	c.mu.Lock()
	c.snapshots = append(c.snapshots, s)
	c.mu.Unlock()
	return s
}

func (c *Collector) Snapshots() []Snapshot {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]Snapshot, len(c.snapshots))
	copy(out, c.snapshots)
	return out
}

func (c *Collector) BuildSummary(server string, targetVehicles, rampPerSecond, defaultInt int, ended time.Time) Summary {
	// 汇总报告使用“全程平均延迟 + 峰值 TPS + 结束时累计计数”。
	latCount := c.latencyCount.Load()
	latSum := c.latencySumUS.Load()
	var avgMS int64
	if latCount > 0 {
		avgMS = (latSum / latCount) / 1000
	}
	return Summary{
		StartedAt:      c.started,
		EndedAt:        ended,
		DurationSec:    int64(ended.Sub(c.started).Seconds()),
		Server:         server,
		TargetVehicles: targetVehicles,
		RampPerSecond:  rampPerSecond,
		DefaultIntSec:  defaultInt,
		TotalSent:      c.totalSent.Load(),
		ConnSuccess:    c.connSuccess.Load(),
		ConnFail:       c.connFail.Load(),
		ActiveConn:     c.activeConn.Load(),
		AckCount:       c.ackCount.Load(),
		AvgLatencyMS:   avgMS,
		PeakTPS:        c.peakTPS,
	}
}
