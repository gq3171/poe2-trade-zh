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

	"poe2-price-checker/internal/tradeq"
)

const (
	ActionAccept  = "accept"
	ActionCounter = "counter"
	ActionReject  = "reject"
	ActionWait    = "wait"
	ActionIgnore  = "ignore"
)

var (
	fromRe = regexp.MustCompile(`(?i)@(?:from|來自|来自)\s+([^:：]+)[:：]\s*(.+)$`)
	toRe   = regexp.MustCompile(`(?i)@(?:to|對|对)\s+`)
	enBuy  = regexp.MustCompile(`(?i)(?:hi,\s*)?i would like to buy your\s+(.+?)\s+listed for\s+([0-9]+(?:\.[0-9]+)?)\s+([a-zA-Z][a-zA-Z ]*?)(?:\s+in\s+|$)`)
	twBuy  = regexp.MustCompile(`我想購[買买]你(?:在\s*.+?\s*)?以\s*([0-9]+(?:\.[0-9]+)?)\s*([^\s\d]+)\s*標價的\s*(.+?)(?:\s*[（(]|$)`)
	enAlt  = regexp.MustCompile(`(?i)wtb\s+(.+?)\s+(?:for\s+)?([0-9]+(?:\.[0-9]+)?)\s+([a-zA-Z]+)`)
)

// Quote is the user's latest appraisal or listed price.
type Quote struct {
	ItemName   string    `json:"itemName"`
	BaseType   string    `json:"baseType,omitempty"`
	ListAmount float64   `json:"listAmount"`
	Currency   string    `json:"currency"`
	ListPrice  string    `json:"listPrice"`
	At         time.Time `json:"at,omitempty"`
}

// Incoming is one parsed incoming trade whisper.
type Incoming struct {
	Raw       string  `json:"raw"`
	From      string  `json:"from"`
	Message   string  `json:"message"`
	ItemName  string  `json:"itemName,omitempty"`
	Amount    float64 `json:"amount,omitempty"`
	Currency  string  `json:"currency,omitempty"`
	OfferTW   string  `json:"offerTw,omitempty"`
	LogLine   string  `json:"logLine,omitempty"`
	TradeLike bool    `json:"tradeLike"`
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
}

func NewService() *Service {
	return &Service{}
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
		q.At = time.Now()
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
	if m := enBuy.FindStringSubmatch(msg); len(m) == 4 {
		in.ItemName = strings.TrimSpace(m[1])
		in.Amount, _ = strconv.ParseFloat(m[2], 64)
		in.Currency = tradeq.CurrencyTW(m[3])
		return in.Amount > 0 && in.ItemName != ""
	}
	if m := twBuy.FindStringSubmatch(msg); len(m) == 4 {
		in.Amount, _ = strconv.ParseFloat(m[1], 64)
		in.Currency = tradeq.CurrencyTW(m[2])
		in.ItemName = strings.TrimSpace(m[3])
		return in.Amount > 0 && in.ItemName != ""
	}
	if m := enAlt.FindStringSubmatch(msg); len(m) == 4 {
		in.ItemName = strings.TrimSpace(m[1])
		in.Amount, _ = strconv.ParseFloat(m[2], 64)
		in.Currency = tradeq.CurrencyTW(m[3])
		return in.Amount > 0 && in.ItemName != ""
	}
	return false
}

func namesMatch(a, b string) bool {
	na, nb := foldName(a), foldName(b)
	if na == "" || nb == "" {
		return false
	}
	if na == nb {
		return true
	}
	return strings.Contains(na, nb) || strings.Contains(nb, na)
}

func foldName(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.ReplaceAll(s, " ", "")
	s = strings.ReplaceAll(s, "　", "")
	return s
}

func sameCurrency(a, b string) bool {
	return tradeq.CurrencyTW(a) == tradeq.CurrencyTW(b)
}

// DecideIncoming chooses accept, counter, or reject. It never sends a message.
func DecideIncoming(in Incoming, q Quote) Decision {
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
	hasQuote := q.ListAmount > 0 && strings.TrimSpace(q.ListPrice) != ""
	matched := hasQuote && (namesMatch(in.ItemName, q.ItemName) || namesMatch(in.ItemName, q.BaseType) || q.ItemName == "")
	if hasQuote && q.ItemName != "" && !namesMatch(in.ItemName, q.ItemName) && !namesMatch(in.ItemName, q.BaseType) {
		matched = false
	}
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
		d.SummaryTW = fmt.Sprintf("%s 要買「%s」，你最近估的是「%s」掛 %s。先不要用那次估價答應這則密語。", in.From, in.ItemName, q.ItemName, q.ListPrice)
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

func finish(d Decision) Decision {
	d.OK = true
	d.ActionTW = actionTW(d.Action)
	d.Reasons = tradeq.SanitizeLines(d.Reasons, 6)
	d.Steps = tradeq.SanitizeLines(d.Steps, 6)
	return d
}

func DefaultLogPaths() []string {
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
	if configured != "" {
		if st, err := os.Stat(configured); err == nil && !st.IsDir() {
			return configured
		}
	}
	for _, p := range DefaultLogPaths() {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p
		}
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
	if path == "" {
		resp.ErrorTW = "找不到 Client.txt。到設定填《流亡黯道 2》的 logs\\Client.txt 路徑。"
		resp.Decision = DecideIncoming(Incoming{}, s.Quote())
		return resp
	}
	f, err := os.Open(path)
	if err != nil {
		resp.ErrorTW = "打不開 Client.txt。確認遊戲有產生 logs\\Client.txt，或到設定填路徑。"
		resp.Decision = DecideIncoming(Incoming{}, s.Quote())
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
		return resp
	}
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	var last Incoming
	var found bool
	for sc.Scan() {
		line := sc.Text()
		if in, ok := ParseLine(line); ok {
			last = in
			found = true
		}
	}
	s.mu.Lock()
	s.offset = size
	q := s.quote
	if found {
		s.lastIn = last
		s.lastLine = last.LogLine
	}
	prev := s.lastIn
	s.mu.Unlock()
	if !found {
		last = prev
		found = last.TradeLike
	}
	if !found {
		d := Decision{
			OK: true, Action: ActionWait, ActionTW: actionTW(ActionWait),
			SourceTW: "來信規則決策", Confidence: "低",
			TitleTW:   "目前沒有新的交易來信",
			SummaryTW: "會繼續讀 Client.txt。有人密你買東西時，我會告訴你接受、還價或拒絕，並給一句可複製的回覆。",
			Reasons:   []string{"日誌裡還沒有新的買入密語。"},
			Steps:     []string{"等來信。不要自己猜對方出的價。"},
			ReplyTW:   "",
		}
		resp.Decision = d
		resp.HasQuote = q.ListAmount > 0
		return resp
	}
	d := DecideIncoming(last, q)
	s.mu.Lock()
	s.lastDec = d
	s.mu.Unlock()
	resp.Incoming = last
	resp.Decision = d
	resp.HasQuote = q.ListAmount > 0
	return resp
}
