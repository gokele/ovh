package handlers

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/ovh-buy/server/internal/app"
	"github.com/ovh-buy/server/internal/logger"
)

func TestLogReadsDoNotFlush(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app.log.json")
	state := &app.State{Logger: logger.New(path, nil)}
	state.Logger.Info("waiting for stock", "monitor")
	r := gin.New()
	r.GET("/logs", GetLogs(state))
	r.POST("/logs/flush", FlushLogs(state))
	for range 3 {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/logs", nil))
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "waiting for stock") {
			t.Fatalf("missing buffered logs: %s", w.Body)
		}
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatal("reading logs caused a disk write", err)
		}
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/logs/flush", nil))
	if w.Code != http.StatusOK || len(logger.New(path, nil).Snapshot()) != 1 {
		t.Fatal("explicit flush failed", w.Body)
	}
}
