package handlers

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

func TestServerOptionAutoRenewal(t *testing.T) {
	st, _, _ := supportFixture(t)
	client, err := st.OVH.ClientFor("us")
	if err != nil {
		t.Fatal(err)
	}
	const manual = `{"serviceId":42,"parentServiceId":123,"resource":{"product":{"name":"ram-128g"}},"billing":{"renew":{"capacities":{"mode":["automatic","manual"]},"current":{"mode":"manual","period":null}}}}`
	const unknown = `{"serviceId":43,"parentServiceId":123,"billing":{"renew":null}}`
	automatic := strings.Replace(manual, `"current":{"mode":"manual"`, `"current":{"mode":"automatic"`, 1)
	var writes int
	var applyUpdate bool
	readBack := manual
	client.Client.Transport = queuePreorderTransport(func(req *http.Request) (*http.Response, error) {
		path := strings.TrimPrefix(req.URL.Path, "/1.0")
		body, status := "null", http.StatusOK
		switch req.Method + " " + path {
		case "GET /auth/time":
			body = fmt.Sprint(time.Now().Unix())
		case "GET /dedicated/server/fixture/serviceInfos":
			body = `{"serviceId":123}`
		case "GET /services/123/options":
			body = `[` + manual + `,` + unknown + `]`
		case "GET /services/42":
			body = readBack
		case "GET /services/43":
			body = unknown
		case "PUT /services/42":
			writes++
			var payload map[string]any
			if err := json.NewDecoder(req.Body).Decode(&payload); err != nil {
				t.Error(err)
			}
			renew, _ := payload["renew"].(map[string]any)
			if len(payload) != 1 || len(renew) != 1 || renew["mode"] != "automatic" {
				t.Errorf("unexpected renewal payload: %+v", payload)
			}
			if applyUpdate {
				readBack = automatic
			}
		default:
			t.Errorf("unexpected request %s %s", req.Method, path)
			status = http.StatusNotFound
		}
		return &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), Request: req}, nil
	})
	r := gin.New()
	r.GET("/:service_name/options", GetRenewalOptions(st))
	r.PUT("/:service_name/options/:option_id", EnableOptionAutoRenewal(st))
	const base = "/fixture/options"
	const account = "?account=us"
	const confirmed = `{"confirm":true}`
	list := payRequest(r, "GET", base+account, "")
	var response struct {
		Options []struct {
			ID, Mode             string
			CanEnableAutoRenewal bool
		}
	}
	if err := json.Unmarshal(list.Body.Bytes(), &response); err != nil || list.Code != 200 || len(response.Options) != 2 {
		t.Fatalf("list: %d %s", list.Code, list.Body)
	}
	if a, b := response.Options[0], response.Options[1]; a.ID != "42" || a.Mode != "manual" || !a.CanEnableAutoRenewal || b.Mode != "" || b.CanEnableAutoRenewal {
		t.Fatalf("wrong option states: %+v", response.Options)
	}
	for _, tc := range []struct {
		path, body string
		status     int
	}{
		{"/42" + account, `{}`, 400},
		{"/42", confirmed, 400},
		{"/123" + account, confirmed, 404},
		{"/99" + account, confirmed, 404},
		{"/43" + account, confirmed, 409},
	} {
		got := payRequest(r, "PUT", base+tc.path, tc.body)
		if got.Code != tc.status || writes != 0 {
			t.Fatalf("%s: got %d with %d writes: %s", tc.path, got.Code, writes, got.Body)
		}
	}
	readBack = strings.Replace(manual, `"parentServiceId":123`, `"parentServiceId":999`, 1)
	if got := payRequest(r, "PUT", base+"/42"+account, confirmed); got.Code != 404 || writes != 0 {
		t.Fatalf("cross-server write: %d %s", got.Code, got.Body)
	}
	readBack = strings.Replace(manual, `"billing":{"renew"`, `"billing":{"lifecycle":{"current":{"pendingActions":["terminateAtExpirationDate"]}},"renew"`, 1)
	if got := payRequest(r, "PUT", base+"/42"+account, confirmed); got.Code != 409 || writes != 0 {
		t.Fatalf("scheduled termination: %d %s writes=%d", got.Code, got.Body, writes)
	}
	readBack = manual
	if got := payRequest(r, "PUT", base+"/42"+account, confirmed); got.Code != 200 || writes != 1 || !strings.Contains(got.Body.String(), `"verified":false`) {
		t.Fatalf("unconfirmed read-back: %d %s writes=%d", got.Code, got.Body, writes)
	}
	applyUpdate = true
	if got := payRequest(r, "PUT", base+"/42"+account, confirmed); got.Code != 200 || writes != 2 || !strings.Contains(got.Body.String(), `"verified":true`) {
		t.Fatalf("read-back after empty success: %d %s writes=%d", got.Code, got.Body, writes)
	}
	if got := payRequest(r, "PUT", base+"/42"+account, confirmed); got.Code != 200 || writes != 2 || !strings.Contains(got.Body.String(), `"verified":true`) {
		t.Fatalf("already updated: %d %s writes=%d", got.Code, got.Body, writes)
	}
}
