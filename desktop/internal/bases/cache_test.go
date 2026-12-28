package bases

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestQuoteCacheLoadSkipsUnreleasedBandVersion(t *testing.T) {
	dir := t.TempDir()
	old := []byte(`{"version":1,"quotes":[{"key":"conquerors of wraeclast|heavy belt|82","league":"Conquerors of Wraeclast","baseEn":"Heavy Belt","baseTw":"重革腰帶","ilvl":0,"ilvlMin":82,"sockets":0,"sampleCount":6,"median":50,"lowest":20,"currencyTw":"崇高石","fetchedAt":"2026-12-28T12:00:00Z"}]}`)
	if err := os.WriteFile(filepath.Join(dir, quotesFileName), old, 0o600); err != nil {
		t.Fatal(err)
	}
	svc := NewService(dir)
	svc.now = func() time.Time { return time.Date(2026, 12, 28, 12, 5, 0, 0, time.UTC) }
	resp := svc.Radar(DefaultLeague)
	if resp.Recommendation.Action == ActionPickupList {
		t.Fatalf("version-1 band quote shown as exact ilvl price: %+v", resp.Recommendation)
	}
	if strings.Contains(resp.Recommendation.ListPrice, "50") {
		t.Fatal("old band quote leaked into radar")
	}
}

func TestQuoteCacheLoadSkipsVersion2WithoutRarity(t *testing.T) {
	dir := t.TempDir()
	raw := []byte(`{"version":2,"quotes":[{"key":"conquerors of wraeclast|heavy belt|ilvl=82|sock=0","league":"Conquerors of Wraeclast","baseEn":"Heavy Belt","baseTw":"重革腰帶","ilvl":82,"ilvlMin":82,"sockets":0,"sampleCount":6,"median":13,"lowest":10,"currency":"exalted","currencyTw":"崇高石","fetchedAt":"2026-12-28T12:00:00Z"}]}`)
	if err := os.WriteFile(filepath.Join(dir, quotesFileName), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	svc := NewService(dir)
	svc.now = func() time.Time { return time.Date(2026, 12, 28, 12, 5, 0, 0, time.UTC) }
	resp := svc.Radar(DefaultLeague)
	if resp.Recommendation.Action == ActionPickupList {
		t.Fatalf("v2 quote without rarity shown as exact price: %+v", resp.Recommendation)
	}
}

func TestQuoteCacheLoadSkipsVersion3BlendedMedian(t *testing.T) {
	dir := t.TempDir()
	raw := []byte(`{"version":3,"quotes":[{"key":"conquerors of wraeclast|heavy belt|ilvl=82|sock=0|rarity=normal","league":"Conquerors of Wraeclast","baseEn":"Heavy Belt","baseTw":"重革腰帶","rarity":"Normal","ilvl":82,"ilvlMin":82,"sockets":0,"sampleCount":20,"median":51,"lowest":1,"currency":"exalted","currencyTw":"崇高石","fetchedAt":"2026-12-28T12:00:00Z"}]}`)
	if err := os.WriteFile(filepath.Join(dir, quotesFileName), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	svc := NewService(dir)
	svc.now = func() time.Time { return time.Date(2026, 12, 28, 12, 5, 0, 0, time.UTC) }
	resp := svc.Radar(DefaultLeague)
	if resp.Recommendation.Action == ActionPickupList {
		t.Fatalf("v3 blended-end median shown as exact price: %+v", resp.Recommendation)
	}
	if strings.Contains(resp.Recommendation.ListPrice, "51") {
		t.Fatal("v3 blended median leaked into radar")
	}
}

func TestQuoteCacheLoadSkipsOldKeyOnVersion2Disk(t *testing.T) {
	dir := t.TempDir()
	raw := []byte(`{"version":2,"quotes":[{"key":"conquerors of wraeclast|heavy belt|82","league":"Conquerors of Wraeclast","baseEn":"Heavy Belt","baseTw":"重革腰帶","ilvl":82,"ilvlMin":82,"sockets":0,"sampleCount":6,"median":50,"lowest":20,"currency":"exalted","currencyTw":"崇高石","fetchedAt":"2026-12-28T12:00:00Z"}]}`)
	if err := os.WriteFile(filepath.Join(dir, quotesFileName), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	svc := NewService(dir)
	svc.now = func() time.Time { return time.Date(2026, 12, 28, 12, 5, 0, 0, time.UTC) }
	resp := svc.Radar(DefaultLeague)
	if resp.Recommendation.Action == ActionPickupList {
		t.Fatalf("old key without |ilvl=|sock= shown as exact price: %+v", resp.Recommendation)
	}
}
