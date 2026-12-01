package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/aumi314/lingshu/internal/probe"
	"github.com/aumi314/lingshu/internal/relay"
	"github.com/aumi314/lingshu/internal/store"
)

// calibrateProbe runs bounded, resumable reference requests using the same relay
// as the production quality detector. Credentials are only read from the environment.
func calibrateProbe(args []string) error {
	fs := flag.NewFlagSet("probe-calibrate", flag.ContinueOnError)
	model := fs.String("model", "", "reference model")
	upstream := fs.String("upstream", "", "model name used by the endpoint")
	protocol := fs.String("protocol", "responses", "responses or messages")
	template := fs.String("template", "", "client template file")
	source := fs.String("source", "", "reference source label")
	manifest := fs.String("manifest", "", "math manifest (optional)")
	limit := fs.Int("limit", 5, "maximum math requests per invocation")
	perf := fs.Bool("performance", false, "collect three long outputs and three short controls")
	output := fs.String("out", "", "private resumable result file")
	effort := fs.String("effort", "medium", "math reasoning effort")
	timeout := fs.Duration("timeout", 90*time.Second, "per-request deadline")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *model == "" || *template == "" || *source == "" || *output == "" || *limit < 0 || *limit > 200 || *timeout <= 0 {
		return errors.New("model, template, source, out and bounded limit required")
	}
	base, key := os.Getenv("PROBE_BASE_URL"), os.Getenv("PROBE_API_KEY")
	if base == "" || key == "" {
		return errors.New("PROBE_BASE_URL and PROBE_API_KEY required")
	}
	if *upstream == "" {
		*upstream = *model
	}
	family := "gpt"
	ch := &store.Channel{APIKey: key, ProxyURL: os.Getenv("PROBE_PROXY_URL")}
	switch *protocol {
	case "responses":
		ch.BaseURLResponses = base
	case "messages":
		ch.BaseURLMessages = base
		family = "claude"
	default:
		return errors.New("unsupported protocol")
	}
	d, err := relay.LoadProbeDisguise(*template)
	if err != nil {
		return err
	}
	tp, ok := d.Template(family)
	if !ok {
		return errors.New("template family unavailable")
	}
	h := relay.NewHandler(nil)
	h.Disguise = d
	type sample struct {
		Problem     *probe.MathProblem `json:"problem,omitempty"`
		Call        probe.Call         `json:"call"`
		Usage       probe.AttemptUsage `json:"wire_usage"`
		CollectedOn string             `json:"collected_on"`
	}
	type state struct {
		Model        string            `json:"model"`
		Upstream     string            `json:"upstream"`
		Protocol     string            `json:"protocol"`
		Source       string            `json:"source"`
		TemplateHash string            `json:"template_hash"`
		Effort       string            `json:"effort"`
		ManifestSHA  string            `json:"manifest_sha256"`
		Samples      map[string]sample `json:"samples"`
	}
	st := state{Model: *model, Upstream: *upstream, Protocol: *protocol, Source: *source, TemplateHash: tp.Hash, Effort: *effort, Samples: map[string]sample{}}
	type mathEntry struct {
		Index int `json:"index"`
		probe.MathProblem
	}
	var questions []mathEntry
	if *manifest != "" {
		raw, e := os.ReadFile(*manifest)
		if e != nil {
			return e
		}
		st.ManifestSHA = fmt.Sprintf("%x", sha256.Sum256(raw))
		var m struct {
			Problems []mathEntry `json:"problems"`
		}
		if e = json.Unmarshal(raw, &m); e != nil {
			return e
		}
		questions = m.Problems
	}
	if raw, e := os.ReadFile(*output); e == nil {
		var old state
		if e = json.Unmarshal(raw, &old); e != nil {
			return e
		}
		if old.Model != st.Model || old.Upstream != st.Upstream || old.Protocol != st.Protocol || old.TemplateHash != st.TemplateHash || old.Effort != st.Effort || old.ManifestSHA != st.ManifestSHA || old.Source != st.Source {
			return errors.New("existing calibration has different conditions")
		}
		st.Samples = old.Samples
	} else if !os.IsNotExist(e) {
		return e
	}
	save := func() error {
		raw, e := json.MarshalIndent(st, "", "  ")
		if e != nil {
			return e
		}
		if e = os.MkdirAll(filepath.Dir(*output), 0700); e != nil {
			return e
		}
		tmp := *output + ".tmp"
		if e = os.WriteFile(tmp, raw, 0600); e != nil {
			return e
		}
		return os.Rename(tmp, *output)
	}
	good := func(c probe.Call) bool {
		return c.Done && c.Error == "" && c.HTTPStatus == 200 && strings.TrimSpace(c.Text) != ""
	}
	send := func(id string, req probe.Request, problem *probe.MathProblem) error {
		if old, ok := st.Samples[id]; ok && good(old.Call) {
			return nil
		}
		req.DisguiseSet = true
		req.FullDisguise = true
		ctx, cancel := context.WithTimeout(context.Background(), *timeout)
		defer cancel()
		var c probe.Call
		if *protocol == "messages" {
			c = h.ProbeMessages(ctx, ch, *upstream, relay.NewProbeSession(), req)
		} else {
			c = h.ProbeResponses(ctx, ch, *upstream, relay.NewProbeSession(), req)
		}
		c.Item, c.Prompt, c.Session, c.Effort = req.Item, req.Prompt, req.Session, req.Effort
		if c.EffortSent == "" {
			c.EffortSent = req.Effort
		}
		st.Samples[id] = sample{Problem: problem, Call: c, Usage: c.WireUsage, CollectedOn: time.Now().UTC().Format("2006-01-02")}
		if e := save(); e != nil {
			return e
		}
		fmt.Printf("%s status=%d done=%t model=%s input=%d output=%d first_ms=%d\n", id, c.HTTPStatus, c.Done, c.Model, c.InputTokens, c.OutputTokens, c.VisibleFirstMS)
		if !good(c) {
			return fmt.Errorf("%s reference request failed (HTTP %d); result saved", id, c.HTTPStatus)
		}
		return nil
	}
	if *perf {
		for i := 0; i < 3; i++ {
			req := probe.Request{Item: "anchor", Session: i, Prompt: fmt.Sprintf("What is %d+%d? Answer with the number only.", 27+i, 43+i), MaxTokens: 16}
			if err = send(fmt.Sprintf("short-%d", i), req, nil); err != nil {
				return err
			}
		}
		for i, req := range probe.LongOutputRequests() {
			if err = send(fmt.Sprintf("long-%d", i), req, nil); err != nil {
				return err
			}
		}
	}
	n := 0
	for _, q := range questions {
		if q.Kind != "recurrence_hard" {
			continue
		}
		id := fmt.Sprintf("math-%d", q.Index)
		if old, ok := st.Samples[id]; ok && good(old.Call) {
			continue
		}
		if n >= *limit {
			break
		}
		n++
		if err = send(id, probe.Request{Item: "reasoning", Session: q.Index, Prompt: q.Question, Effort: *effort, MaxTokens: 16000}, &q.MathProblem); err != nil {
			return err
		}
	}
	return nil
}
