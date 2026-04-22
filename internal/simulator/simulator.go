// 压测执行模块：按爬坡策略创建终端连接并驱动 JT808 报文收发流程。
package simulator

import (
	"context"
	"fmt"
	"net"
	"sync"
	"time"

	"jt808_stress/internal/config"
	"jt808_stress/internal/jt808"
	"jt808_stress/internal/metrics"
	"jt808_stress/internal/storage"
)

// 默认混合上报档位分布（30 秒为主），通过 vehicleID 取模做稳定分桶。
var intervalBuckets = []int{30, 30, 30, 30, 30, 30, 30, 10, 15, 60, 5}

type Runner struct {
	cfg     config.Config
	metrics *metrics.Collector
	storage *storage.Writer
}

func NewRunner(cfg config.Config, collector *metrics.Collector, writer *storage.Writer) *Runner {
	return &Runner{cfg: cfg, metrics: collector, storage: writer}
}

func (r *Runner) Run(ctx context.Context) {
	// 按 ramp 速率分批拉起车辆协程，避免瞬时建连冲击。
	var wg sync.WaitGroup
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()

	created := 0
	for created < r.cfg.VehicleCount {
		select {
		case <-ctx.Done():
			wg.Wait()
			return
		case <-ticker.C:
			quota := r.cfg.RampPerSecond
			remain := r.cfg.VehicleCount - created
			if quota > remain {
				quota = remain
			}
			for i := 0; i < quota; i++ {
				vehicleID := created + 1
				created++
				wg.Add(1)
				go func(id int) {
					defer wg.Done()
					r.runVehicle(ctx, id)
				}(vehicleID)
			}
		}
	}
	wg.Wait()
}

func (r *Runner) runVehicle(ctx context.Context, vehicleID int) {
	// 单车生命周期：建连 -> (可选)注册/鉴权 -> 周期发 0x0200 -> 退出回收。
	dialer := net.Dialer{Timeout: r.cfg.ConnectTimeout}
	conn, err := dialer.DialContext(ctx, "tcp", r.cfg.ServerAddr)
	if err != nil {
		r.metrics.IncConnFail()
		_ = r.storage.AppendEvent(fmt.Sprintf("%s vehicle=%d connect_fail err=%v", time.Now().Format(time.RFC3339), vehicleID, err))
		return
	}
	r.metrics.IncConnSuccess()
	defer func() {
		_ = conn.Close()
		r.metrics.DecActiveConn()
	}()

	phoneDigits := jt808.MakePhoneDigits(vehicleID)
	phoneBCD, err := jt808.EncodePhoneBCD(phoneDigits)
	if err != nil {
		r.metrics.IncConnFail()
		_ = r.storage.AppendEvent(fmt.Sprintf("%s vehicle=%d phone_bcd_fail err=%v", time.Now().Format(time.RFC3339), vehicleID, err))
		return
	}

	var (
		serial  uint16   = 1
		pending sync.Map // serial -> time.Time
	)
	readDone := make(chan struct{})
	go r.readLoop(conn, vehicleID, &pending, readDone)

	send := func(msgID uint16, body []byte) error {
		// 统一发送入口，同时记录 0x0200 的发送时间用于 ACK 延迟统计。
		frame := jt808.BuildMessage(msgID, phoneBCD, serial, body)
		if r.cfg.WriteTimeout > 0 {
			_ = conn.SetWriteDeadline(time.Now().Add(r.cfg.WriteTimeout))
		}
		if _, err := conn.Write(frame); err != nil {
			return err
		}
		if msgID == 0x0200 {
			r.metrics.IncSent()
			pending.Store(serial, time.Now())
		}
		serial++
		return nil
	}

	if r.cfg.EnableRegister {
		if err := send(0x0100, jt808.BuildRegisterBody(vehicleID)); err != nil {
			_ = r.storage.AppendEvent(fmt.Sprintf("%s vehicle=%d send_register_fail err=%v", time.Now().Format(time.RFC3339), vehicleID, err))
			return
		}
	}
	if r.cfg.EnableAuth {
		if err := send(0x0102, jt808.BuildAuthBody(vehicleID)); err != nil {
			_ = r.storage.AppendEvent(fmt.Sprintf("%s vehicle=%d send_auth_fail err=%v", time.Now().Format(time.RFC3339), vehicleID, err))
			return
		}
	}

	interval := r.vehicleInterval(vehicleID)
	timer := time.NewTicker(interval)
	defer timer.Stop()

	var seq uint64
	for {
		select {
		case <-ctx.Done():
			return
		case <-readDone:
			return
		case <-timer.C:
			seq++
			now := time.Now().Format("060102150405")
			body := jt808.BuildLocationBody(vehicleID, seq, now)
			if err := send(0x0200, body); err != nil {
				_ = r.storage.AppendEvent(fmt.Sprintf("%s vehicle=%d send_0200_fail err=%v", time.Now().Format(time.RFC3339), vehicleID, err))
				return
			}
		}
	}
}

func (r *Runner) vehicleInterval(vehicleID int) time.Duration {
	if !r.cfg.MixedInterval {
		return time.Duration(r.cfg.DefaultInterval) * time.Second
	}
	sec := intervalBuckets[vehicleID%len(intervalBuckets)]
	return time.Duration(sec) * time.Second
}

func (r *Runner) readLoop(conn net.Conn, vehicleID int, pending *sync.Map, done chan struct{}) {
	defer close(done)

	// 流式解析服务端回包；仅消费 0x0200 对应的 0x8001 成功应答做 RTT 统计。
	parser := &jt808.StreamParser{}
	buf := make([]byte, 4096)
	for {
		if r.cfg.ReadTimeout > 0 {
			_ = conn.SetReadDeadline(time.Now().Add(r.cfg.ReadTimeout))
		}
		n, err := conn.Read(buf)
		if err != nil {
			_ = r.storage.AppendEvent(fmt.Sprintf("%s vehicle=%d read_exit err=%v", time.Now().Format(time.RFC3339), vehicleID, err))
			return
		}
		frames := parser.Feed(buf[:n])
		for _, frame := range frames {
			msg, err := jt808.ParseFrame(frame)
			if err != nil {
				continue
			}
			if msg.MsgID != 0x8001 {
				continue
			}
			ackSerial, ackMsgID, result, err := jt808.ParseCommonAck(msg.Body)
			if err != nil {
				continue
			}
			if ackMsgID != 0x0200 || result != 0 {
				continue
			}
			v, ok := pending.LoadAndDelete(ackSerial)
			if !ok {
				continue
			}
			t0, ok := v.(time.Time)
			if !ok {
				continue
			}
			r.metrics.ObserveAck(time.Since(t0))
		}
	}
}
