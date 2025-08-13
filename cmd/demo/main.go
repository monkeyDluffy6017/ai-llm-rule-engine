package main

import (
	"encoding/json"
	"fmt"
	"os"

	engine "github.com/monkeyDluffy6017/ai-llm-rule-engine/pkg/ruleengine"
)

func main() {
	ctx := engine.RequestContext{
		"task_type": "code_review",
		"mode":      "code_mode",
		"user_tier": "enterprise",
		"language":  "java",
	}

	models := []engine.Model{
		{
			"model_id":                      "claude-3-opus-20240229",
			"provider":                      "anthropic",
			"capabilities":                  []any{"code_review", "chat"},
			"cost_per_million_input_tokens": 15.00,
			"is_experimental":               false,
			"allowed_tiers":                 []any{"pro", "enterprise"},
			"tags":                          []any{"code-review-expert", "multi-lingual"},
			"availability_status":           "UP",
			"quality_benchmark_scores": map[string]any{
				"human_eval": 92.0,
				"mmlu":       90.1,
			},
		},
		{
			"model_id":                      "experimental-code-god-v2",
			"provider":                      "internal",
			"capabilities":                  []any{"code_review", "code_completion"},
			"cost_per_million_input_tokens": 5.00,
			"is_experimental":               true,
			"allowed_tiers":                 []any{"enterprise"},
			"tags":                          []any{"code-review-expert"},
			"availability_status":           "DOWN",
			"quality_benchmark_scores": map[string]any{
				"human_eval": 88.0,
			},
		},
	}

	rules, err := engine.LoadRulesFromFile("examples/rules.yaml")
	if err != nil {
		fmt.Fprintln(os.Stderr, "failed to load rules:", err)
		os.Exit(1)
	}

	re := engine.New()
	res, err := re.Evaluate(ctx, models, rules)
	if err != nil {
		fmt.Fprintln(os.Stderr, "evaluate error:", err)
		os.Exit(1)
	}

	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	_ = enc.Encode(res)
}
