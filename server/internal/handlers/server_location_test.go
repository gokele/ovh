package handlers

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/ovh-buy/server/internal/types"
)

// Drive the actual list handler through the SDK with a fixture transport. The two
// accounts share a service name on purpose: a default-account fallback must fail.
func TestServerListPhysicalRackFromExistingDetail(t *testing.T) {
	st, _ := newWatchTestMonitor(t)
	st.Accounts = []types.OVHAccount{
		{ID: "owner-a", Endpoint: "ovh-eu", Zone: "IE", AppKey: "test-a", AppSecret: "test", ConsumerKey: "test", IsDefault: true},
		{ID: "owner-b", Endpoint: "ovh-eu", Zone: "IE", AppKey: "test-b", AppSecret: "test", ConsumerKey: "test"},
	}
	var mu sync.Mutex
	reads := map[string]int{}
	for _, acc := range st.Accounts {
		owner := acc.ID
		client, err := st.OVH.ClientFor(owner)
		if err != nil {
			t.Fatal(err)
		}
		client.Client = &http.Client{Transport: queuePreorderTransport(func(r *http.Request) (*http.Response, error) {
			path := strings.TrimPrefix(r.URL.Path, "/1.0")
			mu.Lock()
			reads[owner+":"+path]++
			mu.Unlock()
			status, body := 200, `{}`
			if r.Method != http.MethodGet {
				t.Errorf("unexpected upstream write %s %s", r.Method, path)
			}
			switch {
			case path == "/auth/time":
				body = jsonNumber(time.Now().Unix())
			case path == "/dedicated/server":
				body = `["loc-valid","loc-null","loc-empty","loc-failed","loc-wrong-type","loc-absent"]`
			case strings.HasSuffix(path, "/serviceInfos"):
				// Billing need not be available to show placement. No lottery lookup is required in this fixture.
				status, body = 403, `{"message":"synthetic: billing unavailable"}`
			case path == "/dedicated/server/loc-valid":
				body = `{"datacenter":"gra1","rack":"Fixture-` + owner + `-01","state":"ok","notForTheList":"private-fixture-field"}`
			case path == "/dedicated/server/loc-null":
				body = `{"datacenter":"gra1","rack":null,"state":"ok"}`
			case path == "/dedicated/server/loc-empty":
				body = `{"rack":"  ","state":"ok"}`
			case path == "/dedicated/server/loc-wrong-type":
				body = `{"rack":17,"state":"ok"}`
			case path == "/dedicated/server/loc-absent":
				body = `{"state":"ok"}`
			case path == "/dedicated/server/loc-failed":
				status, body = 403, `{"message":"synthetic: detail unavailable"}`
			default:
				t.Errorf("unexpected upstream request %s %s", r.Method, path)
				status = 404
			}
			return &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
		})}
	}
	router := gin.New()
	router.GET("/list", ListMyServers(st))
	for _, owner := range []string{"owner-b", "owner-a"} {
		w := payRequest(router, "GET", "/list?account="+owner, "")
		var result struct {
			Servers []map[string]any `json:"servers"`
		}
		if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &result) != nil || len(result.Servers) != 6 {
			t.Fatalf("invalid list: %d %s", w.Code, w.Body)
		}
		for _, row := range result.Servers {
			name := row["serviceName"].(string)
			rack, hasRack := row["rack"]
			if name == "loc-valid" {
				if rack != "Fixture-"+owner+"-01" || row["datacenter"] != "gra1" || row["svcInfoError"] == nil || row["notForTheList"] != nil {
					t.Fatalf("incorrect location projection: %+v", row)
				}
			} else if hasRack || (name == "loc-failed" && row["error"] == nil) {
				t.Fatalf("missing rack or read failure misrepresented: %+v", row)
			}
			if n := reads[owner+":/dedicated/server/"+name]; n != 1 {
				t.Errorf("expected one existing detail GET, got %d for %s/%s", n, owner, name)
			}
		}
	}
}
