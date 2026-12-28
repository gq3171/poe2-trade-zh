package ai

import (
	"context"
	"strings"
	"testing"
)

func TestParseArbitrageNarrationStripsFenceAndThink(t *testing.T) {
	raw := "<think>planning</think>\n```json\n{\"action\":\"probe\",\"routeId\":\"hysteria|exalted->chaos\",\"titleTw\":\"先小量試單浮誇精髓\",\"summaryTw\":\"先試 1 件。\",\"reasons\":[\"成交量萎縮\",\"6h 毛利仍為正\"],\"steps\":[\"用崇高石買 1 件\",\"用混沌石賣出\"],\"confidence\":\"中\"}\n```"
	got, err := ParseArbitrageNarration(raw)
	if err != nil {
		t.Fatal(err)
	}
	if got.Action != "probe" || got.RouteID != "hysteria|exalted->chaos" {
		t.Fatalf("parsed = %+v", got)
	}
	if got.TitleTW == "" || len(got.Reasons) != 2 {
		t.Fatalf("incomplete parse: %+v", got)
	}
}

func TestCompleteArbitrageNarration(t *testing.T) {
	srv := llmServer(t, []string{
		`{"action":"execute","routeId":"hysteria|exalted->chaos","titleTw":"現在用崇高石買浮誇精髓","summaryTw":"按步驟執行即可。","reasons":["6h 毛利 +50%","最差區間仍為正"],"steps":["用崇高石買入，掛單比 1 : 163","用混沌石賣出，掛單比 5 : 78"],"confidence":"高"}`,
	})
	defer srv.Close()

	got, model, err := NewClient().CompleteArbitrageNarration(context.Background(), Settings{
		Provider: "custom", BaseURL: srv.URL + "/v1", APIKey: "k", Model: "m",
	}, "sys", "user")
	if err != nil {
		t.Fatal(err)
	}
	if model == "" || got.Action != "execute" || !strings.Contains(got.TitleTW, "浮誇精髓") {
		t.Fatalf("got=%+v model=%s", got, model)
	}
}
