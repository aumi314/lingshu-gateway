package probe

import (
	"encoding/json"
	"fmt"
)

const reasoningInitial = 5
const reasoningExpanded = 20

type reasoningReference struct {
	MathProblem
	OfficialAnswer  *int64 `json:"official_answer"`
	OfficialCorrect bool   `json:"official_correct"`
	Holdout         bool   `json:"holdout"`
	ManifestSHA     string `json:"manifest_sha256"`
	ResultSHA       string `json:"result_sha256"`
	CollectedOn     string `json:"collected_on"`
}
type reasoningBank struct {
	Model        string               `json:"model"`
	Effort       string               `json:"effort"`
	TemplateHash string               `json:"template_hash"`
	TemplateSHA  string               `json:"template_sha256"`
	Source       string               `json:"source"`
	Questions    []reasoningReference `json:"questions"`
}
type reasoningBankData struct {
	Version int             `json:"version"`
	Banks   []reasoningBank `json:"banks"`
}

func loadReasoningBank() (reasoningBankData, error) {
	var data reasoningBankData
	raw, err := dataFS.ReadFile("data/reasoning-bank.json")
	if err != nil {
		return data, err
	}
	err = json.Unmarshal(raw, &data)
	return data, err
}

// Select only same model, effort and complete client template. Holdout questions are never sampled in routine runs.
func (d reasoningBankData) selectBank(spec Spec, effort string) *reasoningBank {
	if !spec.Disguise || spec.TemplateHash == "" {
		return nil
	}
	for _, b := range d.Banks {
		if b.Model == spec.Baseline && b.Effort == effort && b.TemplateHash == spec.TemplateHash {
			return &b
		}
	}
	return nil
}

func (p *plan) prepareQualityReasoning() {
	data, err := loadReasoningBank()
	if err == nil {
		if bank := data.selectBank(p.spec, p.qualityReasoningEffort()); bank != nil {
			refs := map[string]reasoningReference{}
			for _, q := range bank.Questions {
				if q.Holdout || q.Kind != "recurrence_hard" || q.Question == "" || q.ResultSHA == "" || q.ManifestSHA == "" {
					continue
				}
				if q.OfficialCorrect != (q.OfficialAnswer != nil && *q.OfficialAnswer == q.Answer) {
					continue
				}
				if _, ok := refs[q.Question]; ok {
					continue
				}
				refs[q.Question] = q
				p.mathPool = append(p.mathPool, q.MathProblem)
			}
			if len(p.mathPool) >= reasoningInitial {
				p.mathRefs = refs
				p.mathBankSource = bank.Source
				p.mathBankVersion = data.Version
				p.rng.Shuffle(len(p.mathPool), func(i, j int) { p.mathPool[i], p.mathPool[j] = p.mathPool[j], p.mathPool[i] })
				return
			}
			p.mathPool = nil
		}
	}
	// A model without enough paired samples still gets a clearly unpaired observation.
	seen := map[string]bool{}
	for len(p.mathPool) < reasoningExpanded {
		q := NewMathProblem("recurrence_hard", p.rng)
		if !seen[q.Question] {
			seen[q.Question] = true
			p.mathPool = append(p.mathPool, q)
		}
	}
}

func (p *plan) addReasoningUntil(n int) {
	for len(p.math) < n && len(p.math) < len(p.mathPool) {
		q := p.mathPool[len(p.math)]
		p.add(Request{Item: "reasoning", Session: Sessions + len(p.math), Prompt: q.Question, Effort: p.qualityReasoningEffort(), MaxTokens: 16000})
		p.math = append(p.math, q)
	}
}

func reasoningEffort(c Call) string {
	if c.EffortSent != "" {
		return c.EffortSent
	}
	return c.Effort
}

func (p *plan) shouldExpandReasoning(calls []Call) bool {
	wrong := 0
	n := 0
	for _, c := range calls {
		if c.Item != "reasoning" {
			continue
		}
		if n >= reasoningInitial || n >= len(p.math) {
			break
		}
		q := p.math[n]
		n++
		if qualityCallIssue(c) != "" || reasoningEffort(c) != p.qualityReasoningEffort() {
			continue
		}
		answer, ok := lastInt(clean(c.Text))
		if !ok || answer != q.Answer {
			wrong++
		}
	}
	return wrong >= 2
}

func (p *plan) reasoningComparison(rows []map[string]any, valid, correct int) (string, map[string]any) {
	paired, officialWrong, channelWrong, bothWrong := 0, 0, 0, 0
	for _, r := range rows {
		c, cOK := r["correct"].(bool)
		o, oOK := r["official_correct"].(bool)
		if !cOK || !oOK {
			continue
		}
		paired++
		if !c {
			channelWrong++
		}
		if !o {
			officialWrong++
		}
		if !c && !o {
			bothWrong++
		}
	}
	details := map[string]any{"problems": rows, "valid": valid, "correct": correct, "paired_count": paired, "official_wrong": officialWrong, "channel_wrong_on_paired": channelWrong, "both_wrong": bothWrong, "expanded": p.mathExpanded, "planned": len(p.math), "bank_size": len(p.mathRefs), "bank_version": p.mathBankVersion, "baseline_source": p.mathBankSource}
	summary := fmt.Sprintf("难递推答对 %d/%d（计划 %d 题）", correct, valid, len(p.math))
	if p.mathExpanded {
		summary += "；已触发扩测"
	} else {
		summary += "；未扩测"
	}
	if p.mathExpanded && len(p.math) < reasoningExpanded {
		summary += fmt.Sprintf("；同条件题库不足 %d 道", reasoningExpanded)
	}
	if valid < len(p.math) {
		summary += "；有缺测"
	}
	if paired == 0 {
		return summary + "；缺同条件官方基线，只作观察", details
	}
	return summary + fmt.Sprintf("；同题 %d 道：渠道错 %d，官方错 %d，两边都错 %d", paired, channelWrong, officialWrong, bothWrong), details
}
