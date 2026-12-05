package handlers

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	ovhsdk "github.com/ovh/go-ovh/ovh"

	"github.com/ovh-buy/server/internal/types"
)

// 中奖检测纯函数测试:订购配置 vs 实际硬件,三个维度(CPU/内存/硬盘)
func TestHwLottery_CpuUpgrade(t *testing.T) {
	spec := &hwOrderedSpec{CPU: "Intel Xeon E5-1620v2", MemoryGB: 32}
	r := hwComputeLottery(spec, map[string]interface{}{
		"processorName": "Intel Xeon E5-1630v4",
		"memorySize":    map[string]interface{}{"value": 65536, "unit": "MB"},
	})
	if !r.Checked || !r.Won {
		t.Fatalf("应双中奖: %+v", r)
	}
	if len(r.Items) != 2 {
		t.Fatalf("CPU+内存两项: %d", len(r.Items))
	}
	if r.Items[0].Kind != "cpu" || r.Items[0].Ordered != "Intel Xeon E5-1620v2" {
		t.Fatalf("CPU 项: %+v", r.Items[0])
	}
}

func TestHwLottery_SameSpec(t *testing.T) {
	spec := &hwOrderedSpec{CPU: "Intel Xeon E5-1620v2", MemoryGB: 32}
	r := hwComputeLottery(spec, map[string]interface{}{
		"processorName": "Xeon E5-1620v2", // 去品牌词后应判同
		"memorySize":    map[string]interface{}{"value": 32, "unit": "GB"},
	})
	if !r.Checked || r.Won {
		t.Fatalf("同配置不应中奖: %+v", r)
	}
}

func TestHwLottery_NilSpec(t *testing.T) {
	r := hwComputeLottery(nil, map[string]interface{}{})
	if r.Checked || r.Won {
		t.Fatalf("订购配置不可用不应判中奖: %+v", r)
	}
	if r.Reason == "" {
		t.Fatal("应带 Reason")
	}
}

func TestHwLottery_DiskUpgrade(t *testing.T) {
	spec := &hwOrderedSpec{
		Disks: []hwDiskSpec{{Count: 2, SizeGB: 480, Type: "ssd"}},
	}
	r := hwComputeLottery(spec, map[string]interface{}{
		"diskGroups": []interface{}{
			map[string]interface{}{
				"numberOfDisks": 2,
				"diskSize":      map[string]interface{}{"value": 2, "unit": "TB"},
				"diskType":      "NVMe",
			},
		},
	})
	if !r.Checked || !r.Won || len(r.Items) != 1 || r.Items[0].Kind != "disk" {
		t.Fatalf("SSD→NVMe 应中奖: %+v", r)
	}
}

// 量化收益与等级:内存翻倍+CPU 跨代 → tier 2;三代全中+翻倍 → 封顶 3;跨族 CPU 不算代差
func TestLotteryTierAndGains(t *testing.T) {
	// CPU 换型号 + 内存 32→64:中两项 → tier 2(翻倍是 OVH 惯例,不作为提级依据)
	spec := &hwOrderedSpec{CPU: "Intel Xeon E5-1620v2", MemoryGB: 32}
	hw := map[string]interface{}{
		"processorName": "Intel Xeon E5-1630v4",
		"memorySize":    map[string]interface{}{"value": float64(64), "unit": "GB"},
	}
	lot := hwComputeLottery(spec, hw)
	if !lot.Won || len(lot.Items) != 2 {
		t.Fatalf("应中 CPU+内存两项: %+v", lot.Items)
	}
	for _, it := range lot.Items {
		if it.Kind == "memory" && it.GainPct < 99.9 {
			t.Errorf("内存涨幅应约 100%%,实际 %.1f", it.GainPct)
		}
	}
	if lot.Tier != 2 {
		t.Errorf("两项应为 tier 2,实际 %d", lot.Tier)
	}

	// CPU 换品牌、内存不变:只中一项,tier 1
	lot2 := hwComputeLottery(&hwOrderedSpec{CPU: "Intel Xeon E5-1620v2", MemoryGB: 32},
		map[string]interface{}{
			"processorName": "AMD EPYC 7302",
			"memorySize":    map[string]interface{}{"value": float64(32), "unit": "GB"},
		})
	if !lot2.Won {
		t.Fatal("跨品牌 CPU 不同仍应算中奖")
	}
	if lot2.Tier != 1 {
		t.Errorf("单项无翻倍应为 tier 1,实际 %d", lot2.Tier)
	}

	// 硬盘介质升级带 mediaUp,不加容量 pct
	lot3 := hwComputeLottery(&hwOrderedSpec{Disks: []hwDiskSpec{{Count: 2, SizeGB: 480, Type: "sa"}}},
		map[string]interface{}{
			"diskGroups": []interface{}{
				map[string]interface{}{"numberOfDisks": float64(2), "diskSize": map[string]interface{}{"value": float64(480), "unit": "GB"}, "diskType": "nvme"},
			},
		})
	if !lot3.Won || len(lot3.Items) != 1 {
		t.Fatalf("介质升级应中硬盘一项: %+v", lot3.Items)
	}
	if !lot3.Items[0].MediaUp || lot3.Items[0].GainPct != 0 {
		t.Errorf("纯介质升级应只标 mediaUp: %+v", lot3.Items[0])
	}
	if lot3.Tier != 1 {
		t.Errorf("单项介质升级应 tier 1,实际 %d", lot3.Tier)
	}
}

// ---- 订购配置 / 中奖结果缓存:交付初期 options 缺硬盘时不能被永久钉住 ----

// hwFakeOVH 假 OVH:按路径计数。diskReady=false 模拟机器刚交付、
// /services/{id}/options 里还没挂上硬盘选项的那段时间
type hwFakeOVH struct {
	mu          sync.Mutex
	hits        map[string]int
	diskReady   bool
	optionsDown bool          // options 返回 503
	optionsWait time.Duration // options 晚一点返回,让并发请求重叠
	cpuUpgrade  bool          // 实配 CPU 与订购不同
}

func (f *hwFakeOVH) setDiskReady(v bool) {
	f.set(func(f *hwFakeOVH) { f.diskReady = v })
}

func (f *hwFakeOVH) set(change func(*hwFakeOVH)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	change(f)
}

func (f *hwFakeOVH) count(path string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.hits[path]
}

const (
	hwTestOptionsPath = "/services/42/options"
	hwTestServicePath = "/services/42"
)

func hwTestHardwarePath(svc string) string {
	return "/dedicated/server/" + svc + "/specifications/hardware"
}

// 订购 2×480G SSD,实配 2×960G SSD:只有订购配置里有硬盘,才比得出硬盘中奖
func newHwFakeOVH(t *testing.T, svc string, diskReady bool) (*hwFakeOVH, *httptest.Server) {
	t.Helper()
	f := &hwFakeOVH{hits: map[string]int{}, diskReady: diskReady}
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.hits[r.URL.Path]++
		ready, down, wait, cpuUp := f.diskReady, f.optionsDown, f.optionsWait, f.cpuUpgrade
		f.mu.Unlock()
		switch r.URL.Path {
		case "/auth/time":
			fmt.Fprint(w, time.Now().Unix())
		case "/dedicated/server/" + svc + "/serviceInfos":
			fmt.Fprint(w, `{"serviceId":42}`)
		case hwTestServicePath:
			fmt.Fprint(w, `{"billing":{"plan":{"code":"fixture-plan","invoiceName":"Fixture"}},"resource":{"product":{"name":"fixture-plan","description":"Intel Xeon E3-1245v5"}}}`)
		case hwTestOptionsPath:
			time.Sleep(wait)
			if down {
				w.WriteHeader(http.StatusServiceUnavailable)
				fmt.Fprint(w, `{"message":"Service Unavailable"}`)
				return
			}
			opts := `{"billing":{"plan":{"code":"bandwidth-300"}},"resource":{"product":{"name":"bandwidth-300"}}},` +
				`{"billing":{"plan":{"code":"ram-32g-ecc-2133","invoiceName":"32GB DDR4 ECC"}},"resource":{"product":{"name":"ram-32g-ecc-2133"}}}`
			if ready {
				opts += `,{"billing":{"plan":{"code":"softraid-2x480ssd","invoiceName":"2x480GB SSD"}},"resource":{"product":{"name":"softraid-2x480ssd"}}}`
			}
			fmt.Fprint(w, "["+opts+"]")
		case hwTestHardwarePath(svc):
			cpu := "Intel Xeon E3-1245v5"
			if cpuUp {
				cpu = "Intel Xeon E3-1270v6"
			}
			fmt.Fprintf(w, `{"processorName":%q,"memorySize":{"value":32768,"unit":"MB"},`+
				`"diskGroups":[{"numberOfDisks":2,"diskSize":{"value":960,"unit":"GB"},"diskType":"SSD"}]}`, cpu)
		default:
			t.Errorf("意外的 OVH 请求: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(api.Close)
	return f, api
}

func newHwFakeClient(t *testing.T, api *httptest.Server) *ovhsdk.Client {
	t.Helper()
	client, err := ovhsdk.NewClient(api.URL, "test", "test", "test")
	if err != nil {
		t.Fatal(err)
	}
	return client
}

// useHwFakeClock 把 hwNow 换成手动拨动的时钟,并清掉该机器的两份缓存;测试结束全部还原
func useHwFakeClock(t *testing.T, svc string) (advance func(time.Duration)) {
	t.Helper()
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	orig := hwNow
	hwNow = func() time.Time { return now }
	reset := func() {
		hwOrderedSpecCache.Delete(svc)
		hwLotteryCache.Delete(svc)
	}
	reset()
	t.Cleanup(func() {
		hwNow = orig
		reset()
	})
	return func(d time.Duration) { now = now.Add(d) }
}

// 交付初期拿到的订购配置没有硬盘:重试窗口内走缓存,过窗口重拉;拿到完整配置后恢复永久缓存
func TestHwOrderedSpec_IncompleteRefetchedAfterRetryTTL(t *testing.T) {
	const svc = "lottery-incomplete.test"
	advance := useHwFakeClock(t, svc)
	fake, api := newHwFakeOVH(t, svc, false)
	client := newHwFakeClient(t, api)

	spec, err := hwFetchOrderedSpec(client, svc)
	if err != nil {
		t.Fatal(err)
	}
	if hwSpecComplete(spec) || spec.MemoryGB != 32 {
		t.Fatalf("options 里还没有硬盘,应视为不完整(内存照常解析): %+v", spec)
	}

	advance(hwSpecRetryTTL - time.Second)
	if _, err := hwFetchOrderedSpec(client, svc); err != nil {
		t.Fatal(err)
	}
	if n := fake.count(hwTestOptionsPath); n != 1 {
		t.Fatalf("重试窗口内不应重拉,options 实际请求 %d 次", n)
	}

	// OVH 补上了硬盘选项,过了重试窗口 → 重拉拿到完整配置
	fake.setDiskReady(true)
	advance(2 * time.Second)
	spec, err = hwFetchOrderedSpec(client, svc)
	if err != nil {
		t.Fatal(err)
	}
	if n := fake.count(hwTestOptionsPath); n != 2 {
		t.Fatalf("过了重试窗口应重拉一次,options 实际请求 %d 次", n)
	}
	if !hwSpecComplete(spec) || len(spec.Disks) != 1 || spec.Disks[0].Count != 2 || spec.Disks[0].SizeGB != 480 || spec.Disks[0].Type != "ssd" {
		t.Fatalf("重拉后应解析出 2×480 SSD: %+v", spec.Disks)
	}

	advance(30 * 24 * time.Hour)
	if _, err := hwFetchOrderedSpec(client, svc); err != nil {
		t.Fatal(err)
	}
	if n := fake.count(hwTestOptionsPath); n != 2 {
		t.Fatalf("完整配置应永久缓存,options 实际请求 %d 次", n)
	}
}

// 完整的订购配置:行为和请求数都和以前一样,只拉一次
func TestHwOrderedSpec_CompleteCachedForever(t *testing.T) {
	const svc = "lottery-complete.test"
	advance := useHwFakeClock(t, svc)
	fake, api := newHwFakeOVH(t, svc, true)
	client := newHwFakeClient(t, api)

	for i := 0; i < 3; i++ {
		spec, err := hwFetchOrderedSpec(client, svc)
		if err != nil {
			t.Fatal(err)
		}
		if !hwSpecComplete(spec) {
			t.Fatalf("应为完整配置: %+v", spec)
		}
		advance(365 * 24 * time.Hour)
	}
	for _, p := range []string{"/dedicated/server/" + svc + "/serviceInfos", hwTestServicePath, hwTestOptionsPath} {
		if n := fake.count(p); n != 1 {
			t.Errorf("%s 应只请求 1 次,实际 %d 次", p, n)
		}
	}
}

// 中奖结果到期时间:完整 1h;缺盘配置与该配置同时到期;没拿到配置 10 分钟;配置已被刷新则不写
func TestHwLotteryExpiry(t *testing.T) {
	const svc = "lottery-expiry.test"
	advance := useHwFakeClock(t, svc)
	if hwSpecRetryTTL >= hwLotteryTTL {
		t.Fatalf("重试 TTL(%v)应短于结果 TTL(%v)", hwSpecRetryTTL, hwLotteryTTL)
	}
	t0 := hwNow()
	expect := func(name string, spec *hwOrderedSpec, want time.Time, wantOK bool) {
		t.Helper()
		got, ok := hwLotteryExpiry(svc, spec)
		if ok != wantOK || (ok && !got.Equal(want)) {
			t.Errorf("%s: 到期时间 %v ok=%v,应为 %v ok=%v", name, got, ok, want, wantOK)
		}
	}
	complete := &hwOrderedSpec{MemoryGB: 32, Disks: []hwDiskSpec{{Count: 2, SizeGB: 480, Type: "ssd"}}}
	expect("完整配置", complete, t0.Add(hwLotteryTTL), true)
	expect("只缺内存仍算完整", &hwOrderedSpec{Disks: complete.Disks}, t0.Add(hwLotteryTTL), true)
	expect("没拿到订购配置", nil, t0.Add(hwSpecRetryTTL), true)

	partial := &hwOrderedSpec{MemoryGB: 32}
	hwOrderedSpecCache.Store(svc, hwOrderedSpecEntry{spec: partial, at: t0})
	advance(9 * time.Minute)
	expect("缺盘配置与该配置同时到期", partial, t0.Add(hwSpecRetryTTL), true)
	expect("缓存里已是别的配置", &hwOrderedSpec{MemoryGB: 32}, time.Time{}, false)
	expect("没拿到配置但缓存里已有", nil, time.Time{}, false)
}

// 列表页徽章:不完整配置算出的结果 10 分钟内过期并重算,补上硬盘中奖;之后恢复 1h TTL
func TestHwLotteryFor_IncompleteSpecResultExpiresEarly(t *testing.T) {
	const svc = "lottery-list.test"
	advance := useHwFakeClock(t, svc)
	fake, api := newHwFakeOVH(t, svc, false)
	client := newHwFakeClient(t, api)
	hwPath := hwTestHardwarePath(svc)

	lot := hwLotteryFor(client, svc)
	if lot == nil || !lot.Checked || lot.Won {
		t.Fatalf("订购配置缺硬盘时比不出硬盘中奖: %+v", lot)
	}

	fake.setDiskReady(true)
	advance(hwSpecRetryTTL - time.Second)
	if lot = hwLotteryFor(client, svc); lot == nil || lot.Won {
		t.Fatalf("重试窗口内应命中缓存: %+v", lot)
	}
	if n := fake.count(hwPath); n != 1 {
		t.Fatalf("重试窗口内不应再拉硬件,实际 %d 次", n)
	}

	advance(2 * time.Second)
	lot = hwLotteryFor(client, svc)
	if lot == nil || !lot.Won || len(lot.Items) != 1 || lot.Items[0].Kind != "disk" || lot.Items[0].GainPct < 99.9 {
		t.Fatalf("重算后应中硬盘(+100%%): %+v", lot)
	}
	if fake.count(hwPath) != 2 || fake.count(hwTestOptionsPath) != 2 {
		t.Fatalf("过期后应重拉订购配置和硬件各一次: hardware=%d options=%d", fake.count(hwPath), fake.count(hwTestOptionsPath))
	}

	// 完整配置算出的结果恢复 1h TTL;再过期时订购配置仍走永久缓存,只补拉硬件
	advance(hwLotteryTTL - time.Second)
	hwLotteryFor(client, svc)
	if n := fake.count(hwPath); n != 2 {
		t.Fatalf("完整结果应缓存 1h,硬件实际请求 %d 次", n)
	}
	advance(2 * time.Second)
	if lot = hwLotteryFor(client, svc); lot == nil || !lot.Won {
		t.Fatalf("1h 后重算仍应中奖: %+v", lot)
	}
	if fake.count(hwPath) != 3 || fake.count(hwTestOptionsPath) != 2 {
		t.Fatalf("1h 后只应补拉硬件: hardware=%d options=%d", fake.count(hwPath), fake.count(hwTestOptionsPath))
	}
}

// newHwDetailCaller 走真实的详情接口 GetHardwareInfo,返回其中的 lottery
func newHwDetailCaller(t *testing.T, api *httptest.Server, svc string) func() hwLottery {
	t.Helper()
	state, _ := newWatchTestMonitor(t)
	state.Accounts = []types.OVHAccount{{ID: "eu", Endpoint: api.URL, Zone: "IE", AppKey: "test", AppSecret: "test", ConsumerKey: "test"}}
	router := gin.New()
	router.GET("/hw/:service_name", GetHardwareInfo(state))
	return func() hwLottery {
		t.Helper()
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest("GET", "/hw/"+svc+"?account=eu", nil))
		var body struct {
			Success bool      `json:"success"`
			Lottery hwLottery `json:"lottery"`
		}
		if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &body) != nil || !body.Success {
			t.Fatalf("详情接口失败: %d %s", w.Code, w.Body.String())
		}
		return body.Lottery
	}
}

// 详情页:同样在重试窗口后重拉订购配置,并把结果写回列表缓存
func TestGetHardwareInfo_IncompleteSpecRefetched(t *testing.T) {
	const svc = "lottery-detail.test"
	advance := useHwFakeClock(t, svc)
	fake, api := newHwFakeOVH(t, svc, false)
	client := newHwFakeClient(t, api)
	detail := newHwDetailCaller(t, api, svc)

	if lot := detail(); !lot.Checked || lot.Won {
		t.Fatalf("订购配置缺硬盘时比不出硬盘中奖: %+v", lot)
	}

	fake.setDiskReady(true)
	advance(hwSpecRetryTTL - time.Second)
	if lot := detail(); lot.Won {
		t.Fatalf("重试窗口内订购配置走缓存: %+v", lot)
	}
	if n := fake.count(hwTestOptionsPath); n != 1 {
		t.Fatalf("重试窗口内不应重拉订购配置,options 实际请求 %d 次", n)
	}

	advance(2 * time.Second)
	if lot := detail(); !lot.Won || len(lot.Items) != 1 || lot.Items[0].Kind != "disk" {
		t.Fatalf("重拉后详情页应中硬盘: %+v", lot)
	}
	if n := fake.count(hwTestOptionsPath); n != 2 {
		t.Fatalf("过了重试窗口应重拉一次订购配置,实际 %d 次", n)
	}

	// 详情页写入的是完整结果:列表页 1h 内直接命中,不再打请求
	hwBefore := fake.count(hwTestHardwarePath(svc))
	advance(hwLotteryTTL - time.Second)
	if lot := hwLotteryFor(client, svc); lot == nil || !lot.Won {
		t.Fatalf("列表徽章应读到详情页写入的中奖结果: %+v", lot)
	}
	if n := fake.count(hwTestHardwarePath(svc)); n != hwBefore {
		t.Fatalf("列表页应命中缓存,硬件请求从 %d 变成 %d", hwBefore, n)
	}
}

// 缺盘配置到期重拉失败:继续用旧配置(CPU 徽章还在),同一窗口内只重拉一次;
// OVH 恢复后再过 10 分钟补上硬盘中奖。首次读取就失败的行为不变:不缓存,下次照常重试
func TestHwLotteryFor_RefreshFailureKeepsStaleResult(t *testing.T) {
	const svc = "lottery-refresh-fail.test"
	advance := useHwFakeClock(t, svc)
	fake, api := newHwFakeOVH(t, svc, false)
	fake.set(func(f *hwFakeOVH) { f.cpuUpgrade, f.optionsDown = true, true })
	client := newHwFakeClient(t, api)

	if lot := hwLotteryFor(client, svc); lot != nil {
		t.Fatalf("首次读取失败应返回 nil: %+v", lot)
	}
	if _, err := hwFetchOrderedSpec(client, svc); err == nil {
		t.Fatal("首次读取失败应返回错误")
	}
	if n := fake.count(hwTestOptionsPath); n != 2 {
		t.Fatalf("首次失败不缓存,每次都应重试,options 实际请求 %d 次", n)
	}

	fake.set(func(f *hwFakeOVH) { f.optionsDown = false })
	lot := hwLotteryFor(client, svc)
	if lot == nil || !lot.Won || len(lot.Items) != 1 || lot.Items[0].Kind != "cpu" {
		t.Fatalf("缺盘配置应只中 CPU: %+v", lot)
	}

	fake.set(func(f *hwFakeOVH) { f.optionsDown = true })
	advance(hwSpecRetryTTL)
	for i := 0; i < 5; i++ {
		lot = hwLotteryFor(client, svc)
		if lot == nil || !lot.Won || len(lot.Items) != 1 || lot.Items[0].Kind != "cpu" {
			t.Fatalf("第 %d 次刷新:重拉失败应继续用旧结果: %+v", i, lot)
		}
		advance(time.Minute)
	}
	if n := fake.count(hwTestOptionsPath); n != 4 {
		t.Fatalf("重拉失败后同一窗口内只应重拉一次,options 实际请求 %d 次", n)
	}

	// 上次失败后满 10 分钟,OVH 已恢复并挂上硬盘
	fake.set(func(f *hwFakeOVH) { f.optionsDown, f.diskReady = false, true })
	advance(hwSpecRetryTTL - 5*time.Minute)
	lot = hwLotteryFor(client, svc)
	if lot == nil || !lot.Won || len(lot.Items) != 2 || lot.Items[1].Kind != "disk" {
		t.Fatalf("恢复后应补上硬盘中奖(CPU + 硬盘): %+v", lot)
	}
	if n := fake.count(hwTestOptionsPath); n != 5 {
		t.Fatalf("恢复后应再重拉一次,options 实际请求 %d 次", n)
	}
}

// 第 0 分钟读到缺盘配置,第 9 分 59 秒打开详情:结果仍随配置在第 10 分钟到期,
// 第 10 分钟只刷新列表就能看到硬盘中奖
func TestHwLottery_DetailNearExpiryDoesNotDelayList(t *testing.T) {
	const svc = "lottery-detail-expiry.test"
	advance := useHwFakeClock(t, svc)
	fake, api := newHwFakeOVH(t, svc, false)
	client := newHwFakeClient(t, api)
	detail := newHwDetailCaller(t, api, svc)

	if lot := hwLotteryFor(client, svc); lot == nil || lot.Won {
		t.Fatalf("缺盘配置比不出硬盘中奖: %+v", lot)
	}
	fake.setDiskReady(true)
	advance(hwSpecRetryTTL - time.Second)
	if lot := detail(); lot.Won {
		t.Fatalf("第 9 分 59 秒详情页仍命中旧配置: %+v", lot)
	}
	advance(time.Second)
	if lot := hwLotteryFor(client, svc); lot == nil || !lot.Won || len(lot.Items) != 1 || lot.Items[0].Kind != "disk" {
		t.Fatalf("第 10 分钟列表应已显示硬盘中奖: %+v", lot)
	}
}

// 同一台过期机器被并发访问:只有一个请求去打 OVH,其余等它拿到结果后直接用
func TestHwOrderedSpec_ConcurrentRefreshSingleRequest(t *testing.T) {
	const svc = "lottery-concurrent.test"
	advance := useHwFakeClock(t, svc)
	fake, api := newHwFakeOVH(t, svc, false)
	if _, err := hwFetchOrderedSpec(newHwFakeClient(t, api), svc); err != nil {
		t.Fatal(err)
	}
	fake.set(func(f *hwFakeOVH) { f.diskReady, f.optionsWait = true, 50*time.Millisecond })
	advance(hwSpecRetryTTL)

	const n = 8
	clients := make([]*ovhsdk.Client, n)
	for i := range clients {
		clients[i] = newHwFakeClient(t, api)
	}
	specs := make([]*hwOrderedSpec, n)
	errs := make([]error, n)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			specs[i], errs[i] = hwFetchOrderedSpec(clients[i], svc)
		}(i)
	}
	close(start)
	wg.Wait()

	if c := fake.count(hwTestOptionsPath); c != 2 {
		t.Fatalf("并发重拉同一台机器只应打一次 options(加上首次共 2 次),实际 %d 次", c)
	}
	for i := 0; i < n; i++ {
		if errs[i] != nil || specs[i] != specs[0] {
			t.Fatalf("第 %d 个调用应拿到同一份结果: err=%v spec=%p want %p", i, errs[i], specs[i], specs[0])
		}
	}
	if !hwSpecComplete(specs[0]) {
		t.Fatalf("应拿到完整配置: %+v", specs[0])
	}
}
