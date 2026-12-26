package meta

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestParseWindowsProxyServer(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"127.0.0.1:7890", "http://127.0.0.1:7890"},
		{"http://127.0.0.1:10809", "http://127.0.0.1:10809"},
		{"http=127.0.0.1:7890;https=127.0.0.1:7891", "http://127.0.0.1:7891"},
		{"socks=127.0.0.1:10808", "socks5://127.0.0.1:10808"},
		{"", ""},
	}
	for _, tc := range cases {
		got := ParseWindowsProxyServer(tc.in)
		if tc.want == "" {
			if got != nil {
				t.Errorf("ParseWindowsProxyServer(%q) = %v, want nil", tc.in, got)
			}
			continue
		}
		if got == nil || got.String() != tc.want {
			t.Errorf("ParseWindowsProxyServer(%q) = %v, want %q", tc.in, got, tc.want)
		}
	}
}

func TestResearchMetaSpikeAllTiersAndFilters(t *testing.T) {
	var caimoguCalls atomic.Int32
	var biliRefererOK atomic.Bool

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		switch {
		case strings.HasSuffix(p, "/Items"):
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`[{"ItemId":574,"Name":"Rathpith Globe","Type":"Unique","Text":"Rathpith Globe","CategoryApiId":"armour","CurrentPrice":392}]`))

		case strings.Contains(p, "/Items/574/DailyStatsHistory"):
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{
				"DailyStats": [
					{"Time":"2026-12-20","Open":22,"Close":24,"Average":23,"Volume":1350},
					{"Time":"2026-12-21","Open":24,"Close":25,"Average":25,"Volume":1320},
					{"Time":"2026-12-22","Open":25,"Close":26,"Average":25,"Volume":1300},
					{"Time":"2026-12-23","Open":26,"Close":28,"Average":27,"Volume":1290},
					{"Time":"2026-12-24","Open":28,"Close":35,"Average":31,"Volume":1280},
					{"Time":"2026-12-25","Open":35,"Close":210,"Average":150,"Volume":1260},
					{"Time":"2026-12-26","Open":210,"Close":392,"Average":320,"Volume":1250}
				]
			}`))

		case strings.Contains(p, "/poe2/api/economy/stash/current/item/overview"):
			w.Header().Set("Content-Type", "application/json")
			if r.URL.Query().Get("type") == "UniqueArmours" {
				_, _ = w.Write([]byte(`{"lines":[{"name":"Rathpith Globe","baseType":"Sacred Focus","primaryValue":4.5,"sparkLine":{"totalChange":1565,"data":[0,2,5,10,80,800,1565]}}]}`))
			} else {
				_, _ = w.Write([]byte(`{"lines":[]}`))
			}

		case strings.Contains(p, "/poe2/api/economy/exchange/current/overview"):
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"items":[],"lines":[]}`))

		case strings.Contains(p, "/x/web-interface/search/type"):
			if strings.Contains(r.Header.Get("Referer"), "bilibili.com") {
				biliRefererOK.Store(true)
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{
				"code": 0,
				"data": {
					"result": [
						{"bvid":"BV1xx411c7mD","title":"流放之路2 1.0 <em class=\"keyword\">献祭之心</em> 血法召唤T0攻略","description":"超强暗金","tag":"流放之路2","author":"BD大师","pubdate":1766500000,"play":34680},
						{"bvid":"BV1noise00000","title":"完全无关的美食探店视频","description":"好吃","tag":"美食","author":"吃货","pubdate":1766500000,"play":99999}
					]
				}
			}`))

		case strings.Contains(p, "/search/act/list"):
			if r.URL.Query().Get("sort") != "" {
				t.Errorf("caimogu sort param should be empty, got %q", r.URL.Query().Get("sort"))
			}
			n := caimoguCalls.Add(1)
			w.Header().Set("Content-Type", "application/json")
			if n == 1 {
				// Simulate 200 empty body on first try
				w.WriteHeader(http.StatusOK)
				return
			}
			_, _ = w.Write([]byte(`{
				"status": 1,
				"data": {
					"list": [
						{"id":99881,"title":"<em>献祭之心</em> 生命堆叠狱火师新BD","content":"流放之路2 1.0","create_time":"2026-12-25 14:00:00","circle_name":"流放之路2","view_number":5200,"user_name":"老玩家"},
						{"id":99882,"title":"其他游戏帖子","content":"无关","create_time":"2026-12-25 14:00:00","circle_name":"英雄联盟","view_number":100,"user_name":"路人"}
					]
				}
			}`))

		case strings.Contains(p, "/search") && r.URL.Query().Get("format") == "rss":
			w.Header().Set("Content-Type", "application/xml")
			_, _ = w.Write([]byte(`<?xml version="1.0" encoding="utf-8"?>
			<rss><channel>
				<item><title>MATLAB Rathpith Globe unrelated</title><link>https://example.com/noise</link><description>No game context</description></item>
				<item><title>PoE2 1.0 献祭之心 血量堆叠流派攻略</title><link>https://example.com/poe2-guide</link><description>流放之路2 献祭之心 核心暗金</description></item>
			</channel></rss>`))

		case strings.Contains(p, "/results"):
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte(`<html><script>var ytInitialData = {"contents":{"videoRenderer":{"videoId":"abc123XYZ","title":{"runs":[{"text":"PoE 2 1.0 Life Stacking Build | Rathpith Globe is INSANE!"}]},"ownerText":{"runs":[{"text":"FIDISTI"}]},"publishedTimeText":{"simpleText":"4 days ago"}}}};</script></html>`))

		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	r := NewResearcher()
	r.DirectClient = srv.Client()
	r.ProxyClient = srv.Client()
	r.PoeNinjaBaseURL = srv.URL
	r.Poe2ScoutBaseURL = srv.URL
	r.BilibiliBaseURL = srv.URL
	r.CaimoguBaseURL = srv.URL
	r.BingBaseURL = srv.URL
	r.YouTubeBaseURL = srv.URL
	r.CaimoguRetryDelay = 10 * time.Millisecond

	res, err := r.ResearchMetaSpike(context.Background(), Request{
		ItemNameEN: "Rathpith Globe",
		ItemNameCN: "献祭之心",
		ItemNameTW: "獻祭之心",
		League:     "Conquerors of Wraeclast",
	})
	if err != nil {
		t.Fatalf("ResearchMetaSpike error: %v", err)
	}
	if !res.IsSpiking {
		t.Fatalf("expected IsSpiking=true, got false (price=%+v)", res.Price)
	}
	if res.Price == nil || res.Price.Source != "poe2scout" {
		t.Fatalf("expected poe2scout price trend, got %+v", res.Price)
	}
	if res.Price.Change7dPct < 1000 {
		t.Errorf("expected >1000%% 7d change, got %v", res.Price.Change7dPct)
	}
	if res.Price.SpikeStart != "2026-12-25" {
		t.Errorf("expected spikeStart 2026-12-25, got %q", res.Price.SpikeStart)
	}
	if !biliRefererOK.Load() {
		t.Errorf("expected Bilibili Referer header")
	}
	if caimoguCalls.Load() != 2 {
		t.Errorf("expected caimogu to retry once on empty body (2 calls), got %d", caimoguCalls.Load())
	}

	gotSources := map[string]bool{}
	for _, ev := range res.Evidence {
		gotSources[ev.Source] = true
		if strings.Contains(ev.Title, "<em>") {
			t.Errorf("HTML tags not stripped from title: %q", ev.Title)
		}
		if strings.Contains(ev.Title, "美食") || strings.Contains(ev.Title, "MATLAB") || strings.Contains(ev.Title, "其他游戏") {
			t.Errorf("noise item leaked through filter: %+v", ev)
		}
	}
	for _, want := range []string{"bilibili", "caimogu", "bing", "youtube"} {
		if !gotSources[want] {
			t.Errorf("missing expected evidence from %s; got %+v", want, res.Evidence)
		}
	}
}

func TestOverseasTimeoutDegradesGracefully(t *testing.T) {
	domesticSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.Contains(r.URL.Path, "/x/web-interface/search/type") {
			_, _ = w.Write([]byte(`{"code":0,"data":{"result":[{"bvid":"BV1ok","title":"流放之路2 仇恨熔炉 新流派","description":"仇恨熔炉","author":"UP","pubdate":1766500000,"play":12000}]}}`))
			return
		}
		if strings.Contains(r.URL.Path, "/poe2/api/economy/stash/current/item/overview") {
			_, _ = w.Write([]byte(`{"lines":[{"name":"Hateforge","baseType":"Moulded Mitts","primaryValue":12.0,"sparkLine":{"totalChange":420,"data":[0,50,420]}}]}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer domesticSrv.Close()

	slowOverseas := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(500 * time.Millisecond)
		w.WriteHeader(http.StatusForbidden)
	}))
	defer slowOverseas.Close()

	r := NewResearcher()
	r.DirectClient = domesticSrv.Client()
	r.ProxyClient = slowOverseas.Client()
	r.PoeNinjaBaseURL = domesticSrv.URL
	r.Poe2ScoutBaseURL = domesticSrv.URL
	r.BilibiliBaseURL = domesticSrv.URL
	r.CaimoguBaseURL = domesticSrv.URL
	r.BingBaseURL = domesticSrv.URL
	r.YouTubeBaseURL = slowOverseas.URL
	r.PerSourceTimeout = 150 * time.Millisecond
	r.TotalSearchTimeout = 400 * time.Millisecond

	res, err := r.ResearchMetaSpike(context.Background(), Request{
		ItemNameEN: "Hateforge",
		ItemNameCN: "仇恨熔炉",
		League:     "Conquerors of Wraeclast",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !res.IsSpiking {
		t.Fatalf("expected IsSpiking=true from poe.ninja")
	}
	if len(res.Evidence) == 0 || res.Evidence[0].Source != "bilibili" {
		t.Fatalf("expected bilibili evidence despite YouTube timeout, got %+v", res.Evidence)
	}
}
