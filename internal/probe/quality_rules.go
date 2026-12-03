package probe

const (
	reportFormatVersion = 3
	qualityRuleVersion  = "quality-v3.4"
	capabilityBlock     = "capability"
	billingBlock        = "billing"
	experienceBlock     = "experience"
	decidable           = "decidable"
	observation         = "observation"
)

type ReportBlock struct {
	Key     string `json:"key"`
	Title   string `json:"title"`
	Verdict string `json:"verdict,omitempty"`
	Items   []Item `json:"items"`
}

type ReportRule struct {
	ID         string           `json:"id"`
	Block      string           `json:"block"`
	Title      string           `json:"title"`
	AppliesTo  string           `json:"applies_to"`
	Thresholds map[string]int64 `json:"thresholds,omitempty"`
	Evidence   string           `json:"evidence"`
	Source     string           `json:"source"`
	State      string           `json:"state"`
	Version    string           `json:"version"`
	Required   bool             `json:"required,omitempty"`
}

var qualityRules = map[string]ReportRule{
	"availability": {Block: capabilityBlock, Title: "可请求性", AppliesTo: "GPT / Responses 与 Claude / Messages",
		Thresholds: map[string]int64{"min_questions": minAvailabilityQuestions, "min_usable_pct": minAvailabilityPercent},
		Evidence:   "按题统计首次和最终可用率、实发次数和失败分类；主体完成至少 10 题后可用率低于 80% 判异常", Source: "docs/decisions.md · 可请求性", State: decidable, Required: true},
	"model_mix": {Block: capabilityBlock, Title: "混池", AppliesTo: "GPT / Responses 与 Claude / Messages",
		Evidence: "核对响应型号及同题短基准输入，至少两组可分辨特征判异常", Source: "docs/decisions.md · 混池", State: decidable},
	"tokens": {Block: capabilityBlock, Title: "分词指纹", AppliesTo: "有分词对照的 GPT / Responses 与 Claude / Messages",
		Thresholds: map[string]int64{"tolerance_tokens": 1, "coverage_numerator": 2, "coverage_denominator": 3, "match_numerator": 5, "match_denominator": 6, "mismatch_cutoff_pct": 50, "fixed_offset_min_samples": 2},
		Evidence:   "比较探针与同轮基准请求的输入差值，固定偏差单列", Source: "internal/probe/data/baselines/ · token_deltas", State: decidable, Required: true},
	"reasoning_coverage": {Block: capabilityBlock, Title: "推理样本覆盖", AppliesTo: "GPT / Responses medium；Claude / Messages high",
		Thresholds: map[string]int64{"initial": reasoningInitial, "expanded": reasoningExpanded, "wrong_to_expand": 2},
		Evidence:   "按实发强度统计完整作答的样本及递推覆盖", Source: "docs/decisions.md · 推理判定", State: decidable, Required: true},
	"reasoning_mode": {Block: capabilityBlock, Title: "推理开关", AppliesTo: "GPT / Responses 与 Claude / Messages", Evidence: "明确关闭后仍出现推理用量或思考块判异常；默认行为仅记录", Source: "docs/decisions.md · 推理模式", State: decidable},
	"reasoning_usage": {Block: capabilityBlock, Title: "推理用量", AppliesTo: "GPT / Responses medium；Claude / Messages high",
		Thresholds: map[string]int64{"min_reasoning_tokens": 1}, Evidence: "完整作答却上报零推理为失败；未上报用量单列", Source: "docs/decisions.md · 推理判定", State: decidable, Required: true},
	"reasoning_signature": {Block: capabilityBlock, Title: "Thinking 签名", AppliesTo: "Claude / Messages high",
		Thresholds: map[string]int64{"min_signed_blocks": 1}, Evidence: "完整作答需带非空 thinking 签名", Source: "docs/decisions.md · 推理判定", State: decidable, Required: true},
	"reasoning_answers": {Block: capabilityBlock, Title: "难递推正确率", AppliesTo: "GPT / Responses medium；Claude / Messages high",
		Evidence: "随机抽取同型号同模板同强度官方预做题，5 题错 2 题触发扩测；缺基线仅观察", Source: "internal/probe/data/reasoning-bank.json", State: observation},
	"instruction": {Block: capabilityBlock, Title: "指令遵循", AppliesTo: "GPT / Responses 与 Claude / Messages",
		Evidence: "核对冲突题的随机暗号和无冲突对照的结尾标记", Source: "docs/decisions.md · 指令遵循", State: decidable, Required: true},
	"needle_answer": {Block: capabilityBlock, Title: "长上下文 · 编号找回", AppliesTo: "GPT / Responses 与 Claude / Messages",
		Evidence: "核对本次题面开头、中间及末尾的随机编号", Source: "internal/probe/data/suite.json · needle", State: decidable, Required: true},
	"needle_usage": {Block: capabilityBlock, Title: "长上下文 · 输入用量", AppliesTo: "GPT / Responses 与 Claude / Messages",
		Thresholds: map[string]int64{"min_input_tokens": needleMinTokens}, Evidence: "约 10 万 token 的长上下文请求的上报输入下限", Source: "docs/decisions.md · 大海捞针", State: decidable, Required: true},
	"cache": {Block: billingBlock, Title: "缓存上报与接续", AppliesTo: "GPT / Responses、Claude / Messages 缓存链；仅 GPT 使用缓存块对照",
		Thresholds: map[string]int64{"gpt_block_tokens": 128, "max_prefix_pct": 102, "min_prefix_pct": 97, "high_min_samples": 2, "high_odd_pct": 50, "low_min_samples": 4, "low_odd_pct": 20},
		Evidence:   "核验缓存块和链内输入/缓存关系，异常时保留原始报数", Source: "docs/research/model-probe.md · 三家 GPT 渠道实测；docs/decisions.md · 缓存上报", State: observation},
	"injection": {Block: billingBlock, Title: "基准输入差额", AppliesTo: "已有标定的同一完整客户端模板",
		Thresholds: map[string]int64{"alert_extra_tokens": 1000}, Evidence: "短基准请求上报输入与同模板对照的差值", Source: "docs/decisions.md · 渠道质量", State: decidable},
	"input_usage": {Block: billingBlock, Title: "输入报数", AppliesTo: "GPT / Responses 与 Claude / Messages",
		Evidence: "核对短题基准、长上下文输入下限及明确矛盾的输入报数", Source: "docs/decisions.md · 模型检测", State: observation},
	"tool": {Block: experienceBlock, Title: "工具调用", AppliesTo: "GPT / Responses 与 Claude / Messages",
		Evidence: "核对随机工具名、参数格式和规范化城市名", Source: "本次检测工具参数定义", State: decidable},
	"protocol_format": {Block: experienceBlock, Title: "协议字段", AppliesTo: "GPT / Responses 与 Claude / Messages",
		Evidence: "核对必需字段、已知流事件顺序、正文分段及 Responses 流式与最终内容", Source: "本次检测协议响应", State: decidable},
	"invisible": {Block: experienceBlock, Title: "不可见字符", AppliesTo: "GPT / Responses 与 Claude / Messages",
		Evidence: "统计可见正文中出现的零宽字符", Source: "本次检测调用记录", State: observation},
	"search": {Block: experienceBlock, Title: "搜索痕迹", AppliesTo: "GPT / Responses 与 Claude / Messages",
		Evidence: "检查回答中的搜索来源标记", Source: "本次检测调用记录", State: observation},
	"first_token": {Block: experienceBlock, Title: "首字", AppliesTo: "短题与长输出", Evidence: "首个事件与首个可见正文分别计时，分组中位数及范围", Source: "本次实测流事件", State: observation},
	"speed": {Block: experienceBlock, Title: "输出速度", AppliesTo: "短基准题与三道长输出题",
		Thresholds: map[string]int64{"min_visible_events": 2, "min_stream_ms": 300}, Evidence: "首字取首个可见正文；速度以首块之后新增字符除以正文时间窗", Source: "本次检测可见正文流事件", State: observation},
	"output_usage": {Block: billingBlock, Title: "输出报数", AppliesTo: "长输出题", Evidence: "独立统计正文字符，并列上游用量及推理用量", Source: "本次检测长输出原始记录", State: observation},
}

func qualityVerdict(items []Item) string {
	missing := false
	required := false
	for _, item := range items {
		rule := qualityRules[item.RuleID]
		if rule.Block != capabilityBlock || rule.State != decidable {
			continue
		}
		if item.Status == Fail {
			return "不通过"
		}
		if rule.Required && item.Status != NotApplicable {
			required = true
			missing = missing || item.Status != Pass
		}
	}
	if missing || !required {
		return "无法判定"
	}
	return "通过"
}
