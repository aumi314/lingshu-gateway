package probe

// QualityCheck is the stable eleven-point presentation. Old blocks remain readable.
type QualityCheck struct {
	Number int    `json:"number"`
	Layer  string `json:"layer"`
	Title  string `json:"title"`
	Status Status `json:"status"`
	Items  []Item `json:"items"`
}

func elevenChecks(blocks []ReportBlock) []QualityCheck {
	items := map[string]Item{}
	for _, b := range blocks {
		for _, it := range b.Items {
			items[it.Key] = it
		}
	}
	defs := []struct {
		title string
		keys  []string
	}{
		{"可请求性", []string{"availability"}},
		{"混池", []string{"model_mix"}},
		{"注入", []string{"injection"}},
		{"上下文", []string{"needle_answer", "needle_usage"}},
		{"推理模式", []string{"reasoning_mode", "reasoning_usage", "reasoning_signature"}},
		{"难递推正确率", []string{"reasoning_answers", "reasoning_coverage"}},
		{"指令遵循", []string{"instruction"}},
		{"首字", []string{"first_token"}},
		{"输出速度", []string{"speed"}},
		{"协议规范", []string{"protocol_format", "tool", "tokens", "invisible", "search"}},
		{"账面", []string{"output_usage", "cache"}},
	}
	out := make([]QualityCheck, 0, len(defs))
	rank := map[Status]int{NotApplicable: 0, Info: 1, Pass: 2, Unknown: 3, Warn: 4, Fail: 5}
	for i, d := range defs {
		layer := "进模型前"
		if i >= 7 {
			layer = "输出与计量"
		} else if i >= 5 {
			layer = "模型本身"
		}
		c := QualityCheck{Number: i + 1, Layer: layer, Title: d.title, Status: NotApplicable, Items: []Item{}}
		for _, k := range d.keys {
			if it, ok := items[k]; ok {
				c.Items = append(c.Items, it)
				if rank[it.Status] > rank[c.Status] {
					c.Status = it.Status
				}
			}
		}
		if len(c.Items) == 0 {
			c.Status = Unknown
		}
		out = append(out, c)
	}
	return out
}
