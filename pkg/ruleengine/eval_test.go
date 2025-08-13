package ruleengine

import (
	"reflect"
	"testing"
)

func TestEvaluate_FirstMatchWinsAndSort(t *testing.T) {
	re := New()
	ctx := RequestContext{
		"task_type": "code_review",
	}
	models := []Model{
		{"model_id": "m1", "tags": []any{"code-review-expert"}, "availability_status": "UP", "quality_benchmark_scores": map[string]any{"human_eval": 90.0}},
		{"model_id": "m2", "tags": []any{"code-review-expert"}, "availability_status": "UP", "quality_benchmark_scores": map[string]any{"human_eval": 95.0}},
		{"model_id": "m3", "tags": []any{"other"}, "availability_status": "UP", "quality_benchmark_scores": map[string]any{"human_eval": 99.0}},
	}
	rules := []Rule{
		{
			RuleName: "Route Code Review to Expert Models",
			Priority: 100,
			Conditions: ConditionsBlock{All: []Condition{
				{Fact: "request.task_type", Operator: "equal", Value: "code_review"},
				{Fact: "model.tags", Operator: "contains", Value: "code-review-expert"},
				{Fact: "model.availability_status", Operator: "equal", Value: "UP"},
			}},
			Action: Action{Type: "FILTER_MODELS", Result: "ALLOW", SortBy: SortByKeys{{Fact: "model.quality_benchmark_scores.human_eval", Order: "desc"}}},
		},
	}
	res, err := re.Evaluate(ctx, models, rules)
	if err != nil {
		t.Fatalf("evaluate error: %v", err)
	}
	if len(res.QualifiedModels) != 2 {
		t.Fatalf("expect 2 qualified, got %d", len(res.QualifiedModels))
	}
	expectOrder := []string{"m2", "m1"}
	gotOrder := []string{res.QualifiedModels[0]["model_id"].(string), res.QualifiedModels[1]["model_id"].(string)}
	if !reflect.DeepEqual(expectOrder, gotOrder) {
		t.Fatalf("expect order %v, got %v", expectOrder, gotOrder)
	}
}

func TestEvaluate_Operators(t *testing.T) {
	re := New()
	ctx := RequestContext{"task_type": "code_completion"}
	models := []Model{
		{"model_id": "a", "tags": []any{"code-completion"}, "speed": 10.0},
		{"model_id": "b", "tags": []any{"code-review"}, "speed": 5.0},
		{"model_id": "c", "tags": []any{"code-completion"}, "speed": 2.0},
	}
	rules := []Rule{
		{
			RuleName: "CC fast",
			Priority: 10,
			Conditions: ConditionsBlock{All: []Condition{
				{Fact: "request.task_type", Operator: "eq", Value: "code_completion"},
				{Fact: "model.tags", Operator: "contains", Value: "code-completion"},
				{Fact: "model.speed", Operator: "gt", Value: 3.0},
			}},
			Action: Action{Type: "FILTER_MODELS", Result: "ALLOW", SortBy: SortByKeys{{Fact: "model.speed", Order: "desc"}}},
		},
	}
	res, err := re.Evaluate(ctx, models, rules)
	if err != nil {
		t.Fatalf("evaluate error: %v", err)
	}
	ids := []string{}
	for _, m := range res.QualifiedModels {
		ids = append(ids, m["model_id"].(string))
	}
	if len(ids) != 1 || ids[0] != "a" {
		t.Fatalf("expect [a], got %v", ids)
	}
}
