package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"
)

type Restaurant struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	Cuisine    string   `json:"cuisine"`
	Price      int      `json:"price"`
	DistanceM  int      `json:"distance_m"`
	WalkMin    int      `json:"walk_min"`
	Spicy      int      `json:"spicy"`
	Tags       []string `json:"tags"`
	OpenUntil  string   `json:"open_until"`
	Solo       bool     `json:"solo"`
	Group      bool     `json:"group"`
	ReasonBase string   `json:"reason_base"`
}
type ChatRequest struct {
	Message   string   `json:"message"`
	ExcludeID []string `json:"exclude_ids,omitempty"`
	LastID    string   `json:"last_id,omitempty"`
}
type ChatResponse struct {
	Reply          string       `json:"reply"`
	Recommendation *Restaurant  `json:"recommendation,omitempty"`
	Alternatives   []Restaurant `json:"alternatives,omitempty"`
	Questions      []string     `json:"questions,omitempty"`
	Provider       string       `json:"provider"`
	Accepted       bool         `json:"accepted,omitempty"`
}
type Preferences struct {
	Budget  int
	MaxWalk int
	Spicy   *int
	Cuisine string
	Solo    bool
}

var restaurants = []Restaurant{
	{"r1", "米仓·砂锅饭", "快餐", 32, 420, 6, 1, []string{"快捷", "清淡", "一人食"}, "21:30", true, false, "出餐快，适合下班后不想久等"},
	{"r2", "川小馆", "川菜", 42, 680, 9, 3, []string{"重口", "下饭", "辣"}, "22:00", true, true, "香辣下饭，适合今天想吃点有味道的"},
	{"r3", "一碗拉面", "日式", 38, 510, 7, 1, []string{"快捷", "热汤", "一人食"}, "21:00", true, false, "一人去吃很方便，热汤也能快速缓解疲惫"},
	{"r4", "禾野轻食", "轻食", 45, 760, 11, 0, []string{"清淡", "低卡", "健康"}, "20:30", true, false, "清爽不负担，适合今天想吃轻一点"},
	{"r5", "潮汕牛肉锅", "火锅", 78, 1100, 12, 1, []string{"多人", "热闹", "牛肉"}, "23:00", false, true, "牛肉新鲜，适合两三个人一起吃"},
	{"r6", "老街煲仔饭", "粤菜", 36, 930, 13, 0, []string{"清淡", "锅气", "一人食"}, "21:30", true, true, "锅气足又不重口，晚餐满足感很高"},
	{"r7", "韩食小站", "韩式", 49, 1250, 16, 2, []string{"拌饭", "快捷", "下饭"}, "21:30", true, true, "拌饭选择多，想吃热乎乎的主食时很合适"},
	{"r8", "北方饺子馆", "面食", 30, 350, 5, 0, []string{"清淡", "实惠", "一人食"}, "22:00", true, true, "离得近、价格友好，今天不想费脑子很适合"},
	{"r9", "泰有味", "东南亚", 55, 1450, 18, 2, []string{"酸辣", "特色", "多人"}, "21:00", true, true, "酸辣开胃，适合换换口味"},
	{"r10", "深夜食堂", "烧烤", 68, 1800, 20, 2, []string{"夜宵", "多人", "重口"}, "01:00", false, true, "营业到很晚，下班晚也不用着急"},
}

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("/", indexHandler)
	mux.HandleFunc("/api/chat", chatHandler)
	mux.Handle("/static/", http.StripPrefix("/static/", http.FileServer(http.Dir("static"))))
	addr := ":" + env("PORT", "8080")
	log.Printf("What2EatAI listening on http://localhost%s", addr)
	log.Fatal(http.ListenAndServe(addr, mux))
}
func indexHandler(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	t, err := template.ParseFiles("static/index.html")
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	_ = t.Execute(w, nil)
}
func chatHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", 405)
		return
	}
	var req ChatRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.Message) == "" {
		http.Error(w, "message is required", 400)
		return
	}
	result := recommend(req.Message, req.ExcludeID, req.LastID)
	if key := os.Getenv("DEEPSEEK_API_KEY"); key != "" {
		if reply, err := callDeepSeek(r.Context(), key, req.Message, result); err == nil {
			result.Reply = reply
			result.Provider = "DeepSeek"
		} else {
			log.Printf("DeepSeek fallback: %v", err)
		}
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(result)
}
func recommend(message string, excludeIDs []string, lastID string) ChatResponse {
	if isAcceptance(message) && lastID != "" {
		for _, r := range restaurants {
			if r.ID == lastID {
				return ChatResponse{Reply: fmt.Sprintf("好的，今晚就定 **%s**！人均约 %d 元，步行约 %d 分钟。祝你下班愉快，开吃！", r.Name, r.Price, r.WalkMin), Recommendation: &r, Provider: "本地规则", Accepted: true}
			}
		}
	}
	p := parsePreferences(message)
	candidates := filterRestaurants(p, excludeIDs)
	if len(candidates) == 0 {
		return ChatResponse{Reply: "附近没有更多完全符合条件的餐厅。要不要先放宽一个条件？比如把预算提高 10 元，或接受多走 5 分钟？", Questions: []string{"放宽预算", "接受更远一点"}, Provider: "本地规则"}
	}
	best := candidates[0]
	alternatives := candidates[1:]
	if len(alternatives) > 2 {
		alternatives = alternatives[:2]
	}
	reply := fmt.Sprintf("今晚我先替你拍板：**%s**。人均约 %d 元，步行约 %d 分钟。%s。你更想保留这个推荐，还是换一家？", best.Name, best.Price, best.WalkMin, best.ReasonBase)
	return ChatResponse{Reply: reply, Recommendation: &best, Alternatives: alternatives, Questions: []string{"就它了", "换一家", "我想吃清淡点"}, Provider: "本地规则"}
}

func isAcceptance(message string) bool {
	message = strings.TrimSpace(message)
	return message == "就它了" || message == "就这家" || message == "确定" || message == "接受推荐" || message == "好的"
}
func parsePreferences(message string) Preferences {
	p := Preferences{Budget: 50, MaxWalk: 15, Solo: true}
	for _, token := range strings.FieldsFunc(message, func(r rune) bool { return r < '0' || r > '9' }) {
		if n, err := strconv.Atoi(token); err == nil && n > 5 && n < 500 {
			p.Budget = n
			break
		}
	}
	if strings.Contains(message, "不辣") || strings.Contains(message, "清淡") {
		n := 0
		p.Spicy = &n
	}
	if strings.Contains(message, "辣") || strings.Contains(message, "重口") {
		n := 2
		p.Spicy = &n
	}
	for _, c := range []string{"川菜", "日式", "轻食", "粤菜", "面食", "韩式", "火锅", "烧烤"} {
		if strings.Contains(message, c) {
			p.Cuisine = c
			break
		}
	}
	if strings.Contains(message, "多人") || strings.Contains(message, "两个人") || strings.Contains(message, "朋友") {
		p.Solo = false
	}
	if strings.Contains(message, "远一点") {
		p.MaxWalk = 25
	}
	return p
}
func filterRestaurants(p Preferences, excludeIDs []string) []Restaurant {
	type scored struct {
		r     Restaurant
		score float64
	}
	var list []scored
	for _, r := range restaurants {
		if contains(excludeIDs, r.ID) {
			continue
		}
		if r.Price > p.Budget || r.WalkMin > p.MaxWalk {
			continue
		}
		if p.Spicy != nil && r.Spicy > *p.Spicy {
			continue
		}
		if p.Cuisine != "" && r.Cuisine != p.Cuisine {
			continue
		}
		if p.Solo && !r.Solo {
			continue
		}
		s := 100.0 - float64(r.Price)*0.7 - float64(r.WalkMin)*1.5
		if p.Cuisine == r.Cuisine {
			s += 20
		}
		if p.Spicy != nil && r.Spicy == *p.Spicy {
			s += 10
		}
		if r.Solo && p.Solo {
			s += 8
		}
		list = append(list, scored{r, s})
	}
	sort.SliceStable(list, func(i, j int) bool { return list[i].score > list[j].score })
	result := make([]Restaurant, 0, len(list))
	for _, x := range list {
		result = append(result, x.r)
	}
	return result
}

func contains(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}
func callDeepSeek(ctx context.Context, key, userMessage string, result ChatResponse) (string, error) {
	contextData, _ := json.Marshal(struct {
		Recommendation *Restaurant  `json:"recommendation"`
		Alternatives   []Restaurant `json:"alternatives"`
	}{result.Recommendation, result.Alternatives})
	body := map[string]any{"model": env("DEEPSEEK_MODEL", "deepseek-chat"), "temperature": 0.2, "messages": []map[string]string{{"role": "system", "content": "你是下班晚餐推荐助手。只能使用提供的餐厅候选，不得编造餐厅、价格或距离。回复简洁，先给一个明确推荐，再问一个选择题。候选数据：" + string(contextData)}, {"role": "user", "content": userMessage}}}
	payload, _ := json.Marshal(body)
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, env("DEEPSEEK_BASE_URL", "https://api.deepseek.com")+"/chat/completions", bytes.NewReader(payload))
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", "application/json")
	resp, err := (&http.Client{Timeout: 20 * time.Second}).Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return "", fmt.Errorf("deepseek status: %s", resp.Status)
	}
	var data struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&data); err != nil || len(data.Choices) == 0 {
		return "", fmt.Errorf("invalid deepseek response")
	}
	return data.Choices[0].Message.Content, nil
}
func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
