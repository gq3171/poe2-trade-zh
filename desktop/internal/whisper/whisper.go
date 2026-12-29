package whisper

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"poe2-price-checker/internal/gamedict"
	"poe2-price-checker/internal/tradeq"
)

const (
	ActionAccept  = "accept"
	ActionCounter = "counter"
	ActionReject  = "reject"
	ActionWait    = "wait"
	ActionIgnore  = "ignore"

	MaxAge = 2 * time.Hour
)

var (
	fromRe = regexp.MustCompile(`(?i)@(?:from|來自|来自)\s+([^:：]+)[:：]\s*(.+)$`)
	toRe   = regexp.MustCompile(`(?i)@(?:to|對|对)\s+`)
	tsRe   = regexp.MustCompile(`^(\d{4}[/-]\d{2}[/-]\d{2}[ T]\d{2}:\d{2}:\d{2})`)

	// Official English (playertradewhisperformats.json) plus stash suffix.
	enBuy = regexp.MustCompile(`(?i)(?:hi,\s*)?i would like to buy your\s+(.+?)\s+listed for\s+([0-9]+(?:\.[0-9]+)?)\s+([a-zA-Z][a-zA-Z ]*?)(?:\s+in\s+|$)`)

	// Official Traditional: 你好，我想購買 {{ITEM}} 標價 {{PRICE}} 在 {{LEAGUE}}
	twOfficial = regexp.MustCompile(`你好[，,、]?\s*我想(?:購買|购买)\s+(.+?)\s+標[價价]\s+([0-9]+(?:\.[0-9]+)?)\s*([^\s（(]+)\s+在\s+`)

	// Official Simplified: 你好，我想购买 {{ITEM}} 标价 {{PRICE}} 在 {{LEAGUE}}
	scOfficial = regexp.MustCompile(`你好[，,、]?\s*我想购买\s+(.+?)\s+标价\s+([0-9]+(?:\.[0-9]+)?)\s*([^\s（(]+)\s+在\s+`)

	enAlt = regexp.MustCompile(`(?i)wtb\s+(.+?)\s+(?:for\s+)?([0-9]+(?:\.[0-9]+)?)\s+([a-zA-Z]+)`)
)

// Quote is the user's latest appraisal or listed price.
type Quote struct {
	ItemName   string    `json:"itemName"`
	ItemNameEN string    `json:"itemNameEn,omitempty"`
	BaseType   string    `json:"baseType,omitempty"`
	BaseTypeEN string    `json:"baseTypeEn,omitempty"`
	ListAmount float64   `json:"listAmount"`
	Currency   string    `json:"currency"`
	ListPrice  string    `json:"listPrice"`
	At         time.Time `json:"at,omitempty"`
}

// Incoming is one parsed incoming trade whisper.
type Incoming struct {
	Raw       string    `json:"raw"`
	From      string    `json:"from"`
	Message   string    `json:"message"`
	ItemName  string    `json:"itemName,omitempty"`
	Amount    float64   `json:"amount,omitempty"`
	Currency  string    `json:"currency,omitempty"`
	OfferTW   string    `json:"offerTw,omitempty"`
	LogLine   string    `json:"logLine,omitempty"`
	At        time.Time `json:"at,omitempty"`
	TradeLike bool      `json:"tradeLike"`
}

// Decision is accept / counter / reject plus a copyable reply.
type Decision struct {
	OK         bool     `json:"ok"`
	Action     string   `json:"action"`
	ActionTW   string   `json:"actionTw"`
	Confidence string   `json:"confidence"`
	TitleTW    string   `json:"titleTw"`
	SummaryTW  string   `json:"summaryTw"`
	Reasons    []string `json:"reasons"`
	Steps      []string `json:"steps"`
	ReplyTW    string   `json:"replyTw"`
	OfferTW    string   `json:"offerTw,omitempty"`
	ListPrice  string   `json:"listPrice,omitempty"`
	From       string   `json:"from,omitempty"`
	ItemName   string   `json:"itemName,omitempty"`
	Matched    bool     `json:"matched"`
	Stale      bool     `json:"stale,omitempty"`
	SourceTW   string   `json:"sourceTw"`
}

type PollResponse struct {
	OK         bool     `json:"ok"`
	LogFound   bool     `json:"logFound"`
	LogPath    string   `json:"logPath,omitempty"`
	ErrorTW    string   `json:"errorTw,omitempty"`
	Incoming   Incoming `json:"incoming,omitempty"`
	Decision   Decision `json:"decision"`
	HasQuote   bool     `json:"hasQuote"`
	Disclaimer string   `json:"disclaimer"`
}

type Service struct {
	mu       sync.Mutex
	quote    Quote
	offset   int64
	lastLine string
	lastIn   Incoming
	lastDec  Decision
	logPath  string
	now      func() time.Time
}

func NewService() *Service {
	return &Service{now: time.Now}
}

func (s *Service) nowTime() time.Time {
	if s != nil && s.now != nil {
		return s.now()
	}
	return time.Now()
}

func (s *Service) Remember(q Quote) {
	if s == nil {
		return
	}
	q.Currency = tradeq.CurrencyTW(q.Currency)
	if q.ListPrice == "" && q.ListAmount > 0 {
		q.ListPrice = tradeq.FormatPrice(q.ListAmount, q.Currency)
	}
	if q.At.IsZero() {
		q.At = s.nowTime()
	}
	s.mu.Lock()
	s.quote = q
	s.mu.Unlock()
}

func (s *Service) Quote() Quote {
	if s == nil {
		return Quote{}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.quote
}

func actionTW(a string) string {
	switch a {
	case ActionAccept:
		return "接受"
	case ActionCounter:
		return "還價"
	case ActionReject:
		return "拒絕"
	case ActionWait:
		return "先不要回"
	default:
		return "忽略"
	}
}

func ParseLogTime(line string) time.Time {
	m := tsRe.FindStringSubmatch(strings.TrimSpace(line))
	if m == nil {
		return time.Time{}
	}
	raw := strings.ReplaceAll(m[1], "-", "/")
	raw = strings.ReplaceAll(raw, "T", " ")
	t, err := time.ParseInLocation("2006/01/02 15:04:05", raw, time.Local)
	if err != nil {
		return time.Time{}
	}
	return t
}

func ParseLine(line string) (Incoming, bool) {
	line = strings.TrimSpace(line)
	if line == "" {
		return Incoming{}, false
	}
	msg := line
	if i := strings.Index(line, "] "); i >= 0 {
		msg = strings.TrimSpace(line[i+2:])
	}
	if toRe.MatchString(msg) && !fromRe.MatchString(msg) {
		return Incoming{}, false
	}
	m := fromRe.FindStringSubmatch(msg)
	if m == nil {
		return Incoming{}, false
	}
	in := Incoming{
		Raw:     msg,
		From:    strings.TrimSpace(m[1]),
		Message: strings.TrimSpace(m[2]),
		LogLine: line,
		At:      ParseLogTime(line),
	}
	if parseOffer(&in) {
		in.TradeLike = true
		in.OfferTW = tradeq.FormatPrice(in.Amount, in.Currency)
		return in, true
	}
	return Incoming{}, false
}

func parseOffer(in *Incoming) bool {
	msg := in.Message
	if m := twOfficial.FindStringSubmatch(msg); len(m) == 4 {
		in.ItemName = strings.TrimSpace(stripStashSuffix(m[1]))
		in.Amount, _ = strconv.ParseFloat(m[2], 64)
		in.Currency = tradeq.CurrencyTW(m[3])
		return in.Amount > 0 && in.ItemName != ""
	}
	if m := scOfficial.FindStringSubmatch(msg); len(m) == 4 {
		in.ItemName = strings.TrimSpace(stripStashSuffix(m[1]))
		in.Amount, _ = strconv.ParseFloat(m[2], 64)
		in.Currency = tradeq.CurrencyTW(m[3])
		return in.Amount > 0 && in.ItemName != ""
	}
	if m := enBuy.FindStringSubmatch(msg); len(m) == 4 {
		in.ItemName = strings.TrimSpace(stripStashSuffix(m[1]))
		in.Amount, _ = strconv.ParseFloat(m[2], 64)
		in.Currency = tradeq.CurrencyTW(m[3])
		return in.Amount > 0 && in.ItemName != ""
	}
	if m := enAlt.FindStringSubmatch(msg); len(m) == 4 {
		in.ItemName = strings.TrimSpace(stripStashSuffix(m[1]))
		in.Amount, _ = strconv.ParseFloat(m[2], 64)
		in.Currency = tradeq.CurrencyTW(m[3])
		return in.Amount > 0 && in.ItemName != ""
	}
	return false
}

func stripStashSuffix(s string) string {
	s = strings.TrimSpace(s)
	for _, cut := range []string{"（倉庫頁", "（仓库页", "(stash tab", "（stash", "("} {
		if i := strings.Index(strings.ToLower(s), strings.ToLower(cut)); i > 0 {
			s = strings.TrimSpace(s[:i])
		}
	}
	return s
}

func foldName(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.ReplaceAll(s, " ", "")
	s = strings.ReplaceAll(s, "　", "")
	return s
}

func namesMatch(whisperName string, q Quote) bool {
	w := strings.TrimSpace(whisperName)
	if w == "" {
		return false
	}
	folded := foldName(w)
	exact := []string{
		q.ItemName, q.ItemNameEN, q.BaseType, q.BaseTypeEN,
		strings.TrimSpace(q.ItemName + q.BaseType),
		strings.TrimSpace(q.ItemName + " " + q.BaseType),
		strings.TrimSpace(q.ItemNameEN + " " + q.BaseTypeEN),
		strings.TrimSpace(q.ItemNameEN + q.BaseTypeEN),
	}
	for _, c := range exact {
		if foldName(c) != "" && foldName(c) == folded {
			return true
		}
	}
	for _, c := range []string{q.BaseTypeEN, q.ItemNameEN} {
		if englishContainsBase(w, c) {
			return true
		}
	}
	for _, c := range []string{q.BaseType, q.ItemName} {
		if tradeq.HasHan(c) && cjkContainsBase(w, c) {
			return true
		}
	}
	return false
}

func isWordChar(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r)
}

func englishContainsBase(whisper, base string) bool {
	whisper = strings.ToLower(strings.TrimSpace(whisper))
	base = strings.ToLower(strings.TrimSpace(base))
	if base == "" || tradeq.HasHan(base) {
		return false
	}
	if longerKnownBase(whisper, base) {
		return false
	}
	if strings.HasSuffix(whisper, base) {
		if len(whisper) == len(base) {
			return true
		}
		prev := rune(whisper[len(whisper)-len(base)-1])
		if !isWordChar(prev) {
			return true
		}
	}
	return containsPhrase(whisper, base)
}

func longerKnownBase(whisper, base string) bool {
	want := gamedict.CanonicalBaseEN(base)
	if want == "" {
		want = strings.TrimSpace(base)
	}
	if w := gamedict.CanonicalBaseEN(whisper); w != "" && !strings.EqualFold(w, want) {
		return true
	}
	words := wordTokens(whisper)
	wantFold := strings.ToLower(want)
	for i := 0; i < len(words); i++ {
		for j := i + 1; j <= len(words); j++ {
			cand := strings.Join(words[i:j], " ")
			en := canonicalBaseWindow(cand)
			if en == "" || strings.EqualFold(en, want) {
				continue
			}
			if containsPhrase(strings.ToLower(en), wantFold) {
				return true
			}
		}
	}
	return false
}

func containsPhrase(haystack, phrase string) bool {
	hWords := wordTokens(haystack)
	pWords := wordTokens(phrase)
	if len(pWords) == 0 || len(hWords) < len(pWords) {
		return false
	}
	for i := 0; i+len(pWords) <= len(hWords); i++ {
		ok := true
		for j := range pWords {
			if hWords[i+j] != pWords[j] {
				ok = false
				break
			}
		}
		if ok {
			return true
		}
	}
	return false
}

// canonicalBaseWindow looks up a token window, keeping hyphens in the
// tokens and also trying the hyphenated dictionary form (Two-Stone Ring).
func canonicalBaseWindow(cand string) string {
	if en := gamedict.CanonicalBaseEN(cand); en != "" {
		return en
	}
	if strings.Contains(cand, "-") {
		if en := gamedict.CanonicalBaseEN(strings.ReplaceAll(cand, "-", " ")); en != "" {
			return en
		}
	}
	if strings.Contains(cand, " ") {
		if en := gamedict.CanonicalBaseEN(strings.ReplaceAll(cand, " ", "-")); en != "" {
			return en
		}
	}
	return ""
}

func wordTokens(s string) []string {
	var out []string
	var b strings.Builder
	flush := func() {
		if b.Len() == 0 {
			return
		}
		out = append(out, b.String())
		b.Reset()
	}
	for _, r := range strings.ToLower(s) {
		if isWordChar(r) {
			b.WriteRune(r)
			continue
		}
		if r == '-' && b.Len() > 0 {
			b.WriteRune(r)
			continue
		}
		flush()
	}
	flush()
	return out
}

func cjkContainsBase(whisper, base string) bool {
	whisper = strings.TrimSpace(whisper)
	base = strings.TrimSpace(base)
	if base == "" {
		return false
	}
	if foldName(whisper) == foldName(base) {
		return true
	}
	for _, part := range strings.Fields(whisper) {
		if foldName(part) == foldName(base) {
			return true
		}
	}
	if strings.HasSuffix(whisper, base) {
		before := whisper[:len(whisper)-len(base)]
		if strings.HasSuffix(before, " ") || strings.HasSuffix(before, "　") {
			return true
		}
	}
	return false
}

func sameCurrency(a, b string) bool {
	return tradeq.CurrencyTW(a) == tradeq.CurrencyTW(b)
}

func isStale(in Incoming, now time.Time) bool {
	if in.At.IsZero() {
		return false
	}
	if now.IsZero() {
		now = time.Now()
	}
	return now.Sub(in.At) > MaxAge
}

func missingLogDecision(reason string) Decision {
	d := Decision{
		OK:         true,
		Action:     ActionWait,
		Confidence: "低",
		SourceTW:   "來信規則決策",
		TitleTW:    "找不到遊戲日誌",
		SummaryTW:  "沒有 Client.txt 就讀不到交易來信。會先看設定路徑，再看文件裡的 My Games，再看遊戲安裝資料夾的 logs。仍沒有再到設定填路徑。現在不要回覆成交。",
		Reasons:    []string{reason},
		Steps:      []string{"確認遊戲安裝資料夾有 logs\\Client.txt，或到設定填路徑。", "本程式只讀文字日誌，不會送出密語。"},
		ReplyTW:    "",
	}
	return finish(d)
}

// DecideIncoming chooses accept, counter, or reject. It never sends a message.
func DecideIncoming(in Incoming, q Quote) Decision {
	return DecideIncomingAt(in, q, time.Now())
}

func DecideIncomingAt(in Incoming, q Quote, now time.Time) Decision {
	d := Decision{
		OK:         true,
		SourceTW:   "來信規則決策",
		From:       in.From,
		ItemName:   in.ItemName,
		OfferTW:    in.OfferTW,
		ListPrice:  q.ListPrice,
		Confidence: "中",
	}
	if !in.TradeLike || in.Amount <= 0 {
		d.Action = ActionIgnore
		d.TitleTW = "這不是交易來信"
		d.SummaryTW = "這行不是買你東西的密語。不要回覆成交。"
		d.ReplyTW = ""
		d.Reasons = []string{"對白裡沒有標價與物品名稱。"}
		d.Steps = []string{"忽略這則密語。"}
		return finish(d)
	}
	if isStale(in, now) {
		d.Action = ActionWait
		d.Stale = true
		d.Confidence = "高"
		d.TitleTW = "這則來信太舊，不要回"
		d.SummaryTW = fmt.Sprintf("%s 的出價已過時，不要當成現在還想買。", in.From)
		d.Reasons = []string{"日誌時間早於兩小時，不當成當前交易來信。"}
		d.ReplyTW = ""
		d.Steps = []string{"忽略這則舊密語。", "等新的來信再決定。"}
		return finish(d)
	}
	hasQuote := q.ListAmount > 0 && strings.TrimSpace(q.ListPrice) != ""
	matched := hasQuote && namesMatch(in.ItemName, q)
	d.Matched = matched

	if !hasQuote {
		d.Action = ActionWait
		d.Confidence = "低"
		d.TitleTW = "對不到你最近的估價，先不要成交"
		d.SummaryTW = fmt.Sprintf("%s 出價 %s 買「%s」。你這邊沒有最近的掛價或估價，不會發明一個該不該賣的數字。", in.From, in.OfferTW, in.ItemName)
		d.Reasons = []string{"沒有你最近一次估價或掛價可以對照。"}
		d.ReplyTW = "這件我再確認一下。"
		d.Steps = []string{"先複製回覆，不要答應這個價。", "對那件裝備再按一次熱鍵，有估價後再決定。"}
		return finish(d)
	}
	if !matched {
		d.Action = ActionWait
		d.TitleTW = "來信物品對不上你剛估的那件"
		shown := firstNonEmpty(q.ItemName, q.ItemNameEN, q.BaseType, q.BaseTypeEN)
		d.SummaryTW = fmt.Sprintf("%s 要買「%s」，你最近估的是「%s」掛 %s。先不要用那次估價答應這則密語。", in.From, in.ItemName, shown, q.ListPrice)
		d.Reasons = []string{"來信物品名稱與最近估價不一致。"}
		d.ReplyTW = "這件我再確認一下。"
		d.Steps = []string{"先複製回覆。", "核對他要的是不是你剛估的那件，再決定。"}
		return finish(d)
	}
	if !sameCurrency(in.Currency, q.Currency) {
		d.Action = ActionCounter
		d.TitleTW = "還價 " + q.ListPrice
		d.SummaryTW = fmt.Sprintf("%s 用 %s 出價，和你掛的 %s 不是同一種通貨，無法換算。回覆堅持 %s。", in.From, in.OfferTW, q.ListPrice, q.ListPrice)
		d.Reasons = []string{"來信通貨與掛價通貨不同，不會自行換算成交。"}
		d.ReplyTW = fmt.Sprintf("這件掛 %s。", q.ListPrice)
		d.Steps = []string{"複製回覆貼到遊戲密語。", "本程式不會自動送出聊天。"}
		return finish(d)
	}

	listed := q.ListAmount
	offer := in.Amount
	switch {
	case offer+1e-9 >= listed*0.98:
		d.Action = ActionAccept
		d.Confidence = "高"
		d.TitleTW = "接受 " + in.OfferTW
		d.SummaryTW = fmt.Sprintf("%s 出價 %s，達到或接近你掛的 %s。接受這筆。", in.From, in.OfferTW, q.ListPrice)
		d.Reasons = []string{fmt.Sprintf("出價 %.4g 對掛價 %.4g，差距不到 2%%。", offer, listed)}
		d.ReplyTW = "好，來藏身處。"
		d.Steps = []string{"複製回覆貼到遊戲密語。", "等對方進藏身處再交易。本程式不會自動送出聊天。"}
	case offer+1e-9 >= listed*0.70:
		d.Action = ActionCounter
		d.TitleTW = "還價 " + q.ListPrice
		d.SummaryTW = fmt.Sprintf("%s 出價 %s，低於你掛的 %s。還價維持 %s，不要降。", in.From, in.OfferTW, q.ListPrice, q.ListPrice)
		d.Reasons = []string{fmt.Sprintf("出價是掛價的 %.0f%%，還可以談，但不降到他出的價。", 100*offer/listed)}
		d.ReplyTW = fmt.Sprintf("這件掛 %s。", q.ListPrice)
		d.Steps = []string{"複製回覆貼到遊戲密語。", "本程式不會自動送出聊天。"}
	default:
		d.Action = ActionReject
		d.TitleTW = "拒絕這個價"
		d.SummaryTW = fmt.Sprintf("%s 出價 %s，遠低於你掛的 %s。拒絕。", in.From, in.OfferTW, q.ListPrice)
		d.Reasons = []string{fmt.Sprintf("出價低於掛價的 70%%（%.0f%%）。", 100*offer/listed)}
		d.ReplyTW = "這個價不賣。"
		d.Steps = []string{"複製回覆貼到遊戲密語，或直接忽略。", "本程式不會自動送出聊天。"}
	}
	return finish(d)
}

func firstNonEmpty(ss ...string) string {
	for _, s := range ss {
		if strings.TrimSpace(s) != "" {
			return s
		}
	}
	return ""
}

func finish(d Decision) Decision {
	d.OK = true
	d.ActionTW = actionTW(d.Action)
	d.Reasons = tradeq.SanitizeLines(d.Reasons, 6)
	d.Steps = tradeq.SanitizeLines(d.Steps, 6)
	return d
}

var defaultLogPathsHook = documentsLogPaths

func DefaultLogPaths() []string {
	return defaultLogPathsHook()
}

func documentsLogPaths() []string {
	home, _ := os.UserHomeDir()
	if home == "" {
		return nil
	}
	rel := filepath.Join("My Games", "Path of Exile 2", "logs", "Client.txt")
	return []string{
		filepath.Join(home, "Documents", rel),
		filepath.Join(home, "OneDrive", "Documents", rel),
		filepath.Join(home, "OneDrive", "文件", rel),
		filepath.Join(home, "文件", rel),
	}
}

func ResolveLogPath(configured string) string {
	configured = strings.TrimSpace(configured)
	if configured != "" && fileExists(configured) {
		return configured
	}
	for _, p := range DefaultLogPaths() {
		if fileExists(p) {
			return p
		}
	}
	if found := firstPath(installClientLogs()); found != "" {
		return found
	}
	return configured
}

func (s *Service) Poll(configuredPath string) PollResponse {
	resp := PollResponse{
		OK:         true,
		Disclaimer: "只讀遊戲 Client.txt 文字紀錄，不讀記憶體、不改遊戲檔、也不會代你送出密語。",
	}
	path := ResolveLogPath(configuredPath)
	resp.LogPath = path
	now := s.nowTime()
	q := s.Quote()
	resp.HasQuote = q.ListAmount > 0
	if path == "" {
		resp.ErrorTW = "找不到 Client.txt。會自動找文件資料夾與遊戲安裝目錄的 logs。仍沒有再到設定填路徑。"
		resp.Decision = missingLogDecision("遊戲日誌不存在或尚未設定路徑。")
		return resp
	}
	f, err := os.Open(path)
	if err != nil {
		resp.ErrorTW = "打不開 Client.txt。確認遊戲有產生 logs\\Client.txt，或到設定填路徑。"
		resp.Decision = missingLogDecision("打不開 Client.txt。")
		return resp
	}
	defer f.Close()
	resp.LogFound = true

	s.mu.Lock()
	offset := s.offset
	if s.logPath != path {
		offset = 0
		s.logPath = path
	}
	s.mu.Unlock()

	st, err := f.Stat()
	if err != nil {
		resp.ErrorTW = "讀不到 Client.txt 大小。"
		resp.Decision = missingLogDecision("讀不到 Client.txt 大小。")
		return resp
	}
	size := st.Size()
	if offset > size {
		offset = 0
	}
	if offset == 0 && size > 256*1024 {
		offset = size - 256*1024
	}
	if _, err := f.Seek(offset, io.SeekStart); err != nil {
		resp.ErrorTW = "無法從上次位置繼續讀 Client.txt。"
		resp.Decision = missingLogDecision("無法從上次位置繼續讀 Client.txt。")
		return resp
	}
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	var last Incoming
	var found bool
	for sc.Scan() {
		line := sc.Text()
		if in, ok := ParseLine(line); ok {
			if isStale(in, now) {
				continue
			}
			last = in
			found = true
		}
	}
	s.mu.Lock()
	s.offset = size
	if found {
		s.lastIn = last
		s.lastLine = last.LogLine
	}
	prev := s.lastIn
	s.mu.Unlock()
	if !found {
		last = prev
		found = last.TradeLike && !isStale(last, now)
	}
	if !found {
		d := Decision{
			OK: true, Action: ActionWait, ActionTW: actionTW(ActionWait),
			SourceTW: "來信規則決策", Confidence: "低",
			TitleTW:   "目前沒有新的交易來信",
			SummaryTW: "會繼續讀 Client.txt。有人密你買東西時，我會告訴你接受、還價或拒絕，並給一句可複製的回覆。",
			Reasons:   []string{"日誌裡還沒有兩小時內的買入密語。"},
			Steps:     []string{"等來信。不要自己猜對方出的價。"},
			ReplyTW:   "",
		}
		resp.Decision = d
		return resp
	}
	d := DecideIncomingAt(last, q, now)
	s.mu.Lock()
	s.lastDec = d
	s.mu.Unlock()
	resp.Incoming = last
	resp.Decision = d
	return resp
}
