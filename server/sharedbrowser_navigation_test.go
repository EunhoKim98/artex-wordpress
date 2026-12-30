package server

import (
	"context"
	"encoding/json"
	"io"
	"strings"
	"testing"
	"time"
)

// Exercise the real CDP request/reply boundary without launching a browser.
func navigationBrowser(t *testing.T, navigateResult json.RawMessage) *sharedBrowser {
	t.Helper()
	toBrowserR, toBrowserW := io.Pipe()
	fromBrowserR, fromBrowserW := io.Pipe()
	go func() {
		defer toBrowserR.Close()
		defer fromBrowserW.Close()
		peer := newPipeCDPTransport(fromBrowserW, toBrowserR)
		for {
			raw, err := peer.ReadMessage()
			if err != nil {
				return
			}
			var req struct {
				ID     int64  `json:"id"`
				Method string `json:"method"`
			}
			if json.Unmarshal(raw, &req) != nil {
				return
			}
			result := json.RawMessage(`{}`)
			if req.Method == "Page.navigate" {
				result = navigateResult
			}
			resp, _ := json.Marshal(map[string]any{"id": req.ID, "result": result})
			if peer.WriteMessage(resp) != nil {
				return
			}
		}
	}()
	b := newSharedBrowser(t.Context(), sharedBrowserConfig{})
	b.conn = newPipeCDP(toBrowserW, fromBrowserR, nil)
	t.Cleanup(b.conn.Close)
	b.pages["page"] = &sbPage{ID: "page", URL: "about:blank"}
	b.sessions["page"] = "session"
	b.viewed = "page"
	return b
}

func TestBrowserNavigateReportsPageFailure(t *testing.T) {
	b := navigationBrowser(t, json.RawMessage(`{"frameId":"page","errorText":"net::ERR_HTTP_RESPONSE_CODE_FAILURE"}`))
	err := b.Navigate(context.Background(), "goto", "http://target.example/")
	if err == nil || !strings.Contains(err.Error(), "ERR_HTTP_RESPONSE_CODE_FAILURE") {
		t.Fatalf("failed navigation must reach the operator, got %v", err)
	}
}

func TestBrowserNavigateAllowsSuccessfulPage(t *testing.T) {
	b := navigationBrowser(t, json.RawMessage(`{"frameId":"page"}`))
	if err := b.Navigate(context.Background(), "goto", "http://target.example/"); err != nil {
		t.Fatal(err)
	}
}

func TestBrowserStopClearsAndBroadcastsLiveState(t *testing.T) {
	b := navigationBrowser(t, json.RawMessage(`{}`))
	b.operator = true
	b.operatorSince = time.Now()
	b.last = []byte(`{"type":"frame","data":"old-frame"}`)
	b.profileScope = "task-2"
	ch, unsub := b.Subscribe()
	defer unsub()
	// Drop the initial status/frame; Stop must publish its own new status.
	for len(ch) > 0 {
		<-ch
	}
	b.Stop()
	st := b.Status()
	if st.Running || st.Operator || len(st.Tabs) != 0 || st.Viewed != "" || st.ProfileScope != "" || len(b.last) != 0 {
		t.Fatalf("stopped browser retains live state: %+v", st)
	}
	select {
	case raw := <-ch:
		var event struct {
			Type   string              `json:"type"`
			Status SharedBrowserStatus `json:"status"`
		}
		if err := json.Unmarshal(raw, &event); err != nil || event.Type != "status" || event.Status.Running {
			t.Fatalf("unexpected stop event: %s (%v)", raw, err)
		}
	case <-time.After(time.Second):
		t.Fatal("live view was not notified of browser shutdown")
	}
}
