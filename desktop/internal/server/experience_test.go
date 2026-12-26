package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"testing"

	"poe2-price-checker/internal/experience"
	"poe2-price-checker/internal/trade"
)

func TestExperienceEndpoints(t *testing.T) {
	t.Setenv("POE2_CONFIG_DIR", t.TempDir())
	srv, err := Start(trade.NewClient())
	if err != nil {
		t.Fatalf("Start failed: %v", err)
	}
	defer srv.Close()
	srv.mu.Lock()
	srv.ExpStore = experience.NewStore(t.TempDir())
	srv.mu.Unlock()

	league := "Conquerors of Wraeclast"

	// 1. GET /api/experience
	resp, err := http.Get(srv.URL() + "/api/experience?league=Conquerors+of+Wraeclast")
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("GET /api/experience failed: err=%v status=%v", err, resp)
	}
	resp.Body.Close()

	// 2. POST /api/experience/lesson
	body := []byte(`{"league":"Conquerors of Wraeclast","text":"高物等破裂底材先查底材價","category":"自訂規則"}`)
	resp, err = http.Post(srv.URL()+"/api/experience/lesson", "application/json", bytes.NewReader(body))
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("POST /api/experience/lesson failed: %v", err)
	}
	var addOut struct {
		OK     bool              `json:"ok"`
		Lesson experience.Lesson `json:"lesson"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&addOut)
	resp.Body.Close()
	if !addOut.OK || addOut.Lesson.ID == "" {
		t.Fatalf("unexpected add lesson response: %+v", addOut)
	}

	// 3. POST /api/experience/feedback
	fbBody := []byte(`{"league":"Conquerors of Wraeclast","itemClass":"靴子","baseType":"精細脛甲","ilvl":82,"verdict":"too_low","actualPrice":"3 神聖石"}`)
	resp, err = http.Post(srv.URL()+"/api/experience/feedback", "application/json", bytes.NewReader(fbBody))
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("POST /api/experience/feedback failed: %v", err)
	}
	var fbOut struct {
		OK                   bool `json:"ok"`
		PendingFeedbackCount int  `json:"pendingFeedbackCount"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&fbOut)
	resp.Body.Close()
	if !fbOut.OK || fbOut.PendingFeedbackCount != 1 {
		t.Fatalf("unexpected feedback response: %+v", fbOut)
	}

	// 4. POST /api/experience/distill (deterministic fallback when no AI key)
	resp, err = http.Post(srv.URL()+"/api/experience/distill?league=Conquerors+of+Wraeclast", "application/json", nil)
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("POST /api/experience/distill failed: %v", err)
	}
	resp.Body.Close()

	// 5. DELETE /api/experience/lesson
	delReq, _ := http.NewRequest(http.MethodDelete, srv.URL()+"/api/experience/lesson?league=Conquerors+of+Wraeclast&id="+addOut.Lesson.ID, nil)
	delReq.Header.Set("Content-Type", "application/json")
	resp, err = http.DefaultClient.Do(delReq)
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("DELETE /api/experience/lesson failed: %v", err)
	}
	resp.Body.Close()

	// 6. DELETE /api/experience (clear)
	clrReq, _ := http.NewRequest(http.MethodDelete, srv.URL()+"/api/experience?league=Conquerors+of+Wraeclast", nil)
	clrReq.Header.Set("Content-Type", "application/json")
	resp, err = http.DefaultClient.Do(clrReq)
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("DELETE /api/experience failed: %v", err)
	}
	resp.Body.Close()

	exp, _ := srv.ExpStore.Load(league)
	if len(exp.MarketLessons) != 0 || len(exp.FeedbackLog) != 0 {
		t.Fatalf("expected cleared store, got %+v", exp)
	}
}
