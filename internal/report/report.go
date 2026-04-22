// 报告模块：将时序 CSV 与汇总数据渲染为可视化 HTML 报告。
package report

import (
	"encoding/csv"
	"encoding/json"
	"html/template"
	"os"
	"path/filepath"
	"strconv"

	"jt808_stress/internal/metrics"
)

type pageData struct {
	Summary      metrics.Summary
	Timestamps   []string
	TPS          []int64
	ActiveConn   []int64
	AvgLatencyMS []int64
}

func FromCSV(baseDir, csvName, reportName string, summary metrics.Summary) error {
	// 从时序 CSV 读取关键列，渲染为单文件 HTML 报告。
	csvPath := filepath.Join(baseDir, csvName)
	f, err := os.Open(csvPath)
	if err != nil {
		return err
	}
	defer f.Close()

	reader := csv.NewReader(f)
	rows, err := reader.ReadAll()
	if err != nil {
		return err
	}
	d := pageData{
		Summary:      summary,
		Timestamps:   make([]string, 0, len(rows)),
		TPS:          make([]int64, 0, len(rows)),
		ActiveConn:   make([]int64, 0, len(rows)),
		AvgLatencyMS: make([]int64, 0, len(rows)),
	}
	for i, row := range rows {
		if i == 0 || len(row) < 9 {
			continue
		}
		d.Timestamps = append(d.Timestamps, row[0])
		d.ActiveConn = append(d.ActiveConn, parseInt64(row[2]))
		d.TPS = append(d.TPS, parseInt64(row[3]))
		d.AvgLatencyMS = append(d.AvgLatencyMS, parseInt64(row[8]))
	}
	return render(filepath.Join(baseDir, reportName), d)
}

func parseInt64(s string) int64 {
	v, _ := strconv.ParseInt(s, 10, 64)
	return v
}

func render(output string, d pageData) error {
	funcs := template.FuncMap{
		"json": func(v any) template.JS {
			// 受控数据序列化后直接注入脚本，供 ECharts 使用。
			b, _ := json.Marshal(v)
			return template.JS(b)
		},
	}
	tpl, err := template.New("report").Funcs(funcs).Parse(htmlTemplate)
	if err != nil {
		return err
	}

	outFile, err := os.Create(output)
	if err != nil {
		return err
	}
	defer outFile.Close()
	return tpl.Execute(outFile, d)
}

const htmlTemplate = `<!doctype html>
<html lang="zh-CN">
<head>
  <meta charset="utf-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1" />
  <title>JT808 压测报告</title>
  <script src="https://cdn.jsdelivr.net/npm/echarts@5/dist/echarts.min.js"></script>
  <style>
    body { margin: 0; font-family: -apple-system,BlinkMacSystemFont,Segoe UI,Roboto,sans-serif; background:#f3f4f6; color:#111827; }
    .wrap { max-width: 1200px; margin: 0 auto; padding: 20px; }
    .grid { display:grid; grid-template-columns: repeat(4,minmax(0,1fr)); gap:12px; margin-bottom:14px; }
    .card { background:white; border-radius:10px; padding:14px; box-shadow: 0 1px 2px rgba(0,0,0,.05); }
    .label { color:#6b7280; font-size:12px; }
    .value { margin-top:6px; font-size:24px; font-weight:700; }
    .chart { height: 360px; margin-bottom: 14px; }
    .desc { color:#4b5563; font-size:14px; }
  </style>
</head>
<body>
  <div class="wrap">
    <h2>JT808 压测报告（JT/T 808-2019）</h2>
    <div class="desc">服务端：{{ .Summary.Server }} ｜目标车辆：{{ .Summary.TargetVehicles }} ｜爬坡速率：{{ .Summary.RampPerSecond }}/s ｜默认上报周期：{{ .Summary.DefaultIntSec }}s</div>
    <div class="grid">
      <div class="card"><div class="label">总发送数</div><div class="value">{{ .Summary.TotalSent }}</div></div>
      <div class="card"><div class="label">连接成功 / 失败</div><div class="value">{{ .Summary.ConnSuccess }} / {{ .Summary.ConnFail }}</div></div>
      <div class="card"><div class="label">峰值 TPS</div><div class="value">{{ .Summary.PeakTPS }}</div></div>
      <div class="card"><div class="label">平均延迟(ms)</div><div class="value">{{ .Summary.AvgLatencyMS }}</div></div>
    </div>
    <div class="card chart" id="tps"></div>
    <div class="card chart" id="conn"></div>
    <div class="card chart" id="latency"></div>
  </div>
  <script>
    const x = {{ json .Timestamps }};
    const tps = {{ json .TPS }};
    const conn = {{ json .ActiveConn }};
    const lat = {{ json .AvgLatencyMS }};

    const tpsChart = echarts.init(document.getElementById('tps'));
    tpsChart.setOption({
      title: { text: 'TPS 趋势' }, tooltip: { trigger: 'axis' },
      xAxis: { type: 'category', data: x }, yAxis: { type: 'value' },
      series: [{ name:'TPS', type:'line', data:tps, smooth:true }]
    });

    const connChart = echarts.init(document.getElementById('conn'));
    connChart.setOption({
      title: { text: '活跃连接数趋势' }, tooltip: { trigger: 'axis' },
      xAxis: { type: 'category', data: x }, yAxis: { type: 'value' },
      series: [{ name:'ActiveConn', type:'line', data:conn, smooth:true }]
    });

    const latencyChart = echarts.init(document.getElementById('latency'));
    latencyChart.setOption({
      title: { text: '平均延迟(ms)趋势' }, tooltip: { trigger: 'axis' },
      xAxis: { type: 'category', data: x }, yAxis: { type: 'value' },
      series: [{ name:'AvgLatencyMS', type:'line', data:lat, smooth:true }]
    });

    window.addEventListener('resize', () => {
      tpsChart.resize(); connChart.resize(); latencyChart.resize();
    });
  </script>
</body>
</html>`
