package logger

import (
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"testing/synctest"
	"time"
)

func TestBatchedMonitorLogs(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "app.log.json")
		l := New(path, slog.New(slog.NewTextHandler(io.Discard, nil)))
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		go l.FlushPeriodically(ctx)
		synctest.Wait()

		// Issue #22: 40 INFO and 29 DEBUG entries per 5-second poll.
		for poll := 0; poll < 12; poll++ {
			for range 40 {
				l.Info("stock check", "monitor")
			}
			for range 29 {
				l.Debug("configuration", "monitor")
			}
			if _, err := os.Stat(path); !os.IsNotExist(err) {
				t.Fatalf("unexpected write before scheduled flush on poll %d: %v", poll, err)
			}
			time.Sleep(5 * time.Second)
		}
		synctest.Wait()
		if got := l.Snapshot(); len(got) != 480 || !reflect.DeepEqual(got, New(path, nil).Snapshot()) {
			t.Fatalf("expected 480 INFO entries in memory and on disk, got %d in memory", len(got))
		}
		before, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		l.Debug("ignored", "monitor")
		time.Sleep(flushInterval)
		synctest.Wait()
		after, err := os.Stat(path)
		if err != nil || !os.SameFile(before, after) {
			t.Fatal("idle tick rewrote the file", err)
		}
	})
}

func TestErrorBurstAndDebugHistory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app.log.json")
	l := New(path, slog.New(slog.NewTextHandler(io.Discard, &slog.HandlerOptions{Level: slog.LevelDebug})))
	l.Debug("diagnostic", "monitor")
	l.Error("first failure", "monitor")
	if got := New(path, nil).Snapshot(); len(got) != 2 || got[0].Level != "DEBUG" || got[1].Level != "ERROR" {
		t.Fatalf("expected debug history and first error on disk, got %v", got)
	}
	for range maxLogs {
		l.Error("repeated failure", "monitor")
	}
	if len(New(path, nil).Snapshot()) != 2 {
		t.Fatal("each repeated error must not cause another write")
	}
	if err := l.Flush(); err != nil {
		t.Fatal(err)
	}
	got := New(path, nil).Snapshot()
	if len(got) != maxLogs || !reflect.DeepEqual(got, l.Snapshot()) {
		t.Fatal("explicit flush did not persist the latest entries")
	}
}

func TestFailedFlushCanRetry(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app.log.json")
	l := New(path, slog.New(slog.NewTextHandler(io.Discard, nil)))
	l.Warn("pending", "monitor")
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	if err := l.Flush(); err == nil {
		t.Fatal("expected write failure")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := l.Flush(); err != nil || !reflect.DeepEqual(l.Snapshot(), New(path, nil).Snapshot()) {
		t.Fatal("failed write lost pending entries", err)
	}
}
