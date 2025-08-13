package ruleengine

import (
	"bytes"
	"encoding/json"
	"reflect"
	"testing"
)

func TestEvaluate_EmptyInputs(t *testing.T) {
	re := New()
	res, err := re.Evaluate(RequestContext{}, nil, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(res.QualifiedModels) != 0 {
		t.Fatalf("expect 0 qualified, got %d", len(res.QualifiedModels))
	}
}

func TestEvaluate_FirstMatchShortCircuitsEvenIfNotAllow(t *testing.T) {
	re := New()
	ctx := RequestContext{"task": "x"}
	models := []Model{{"id": "m1"}}
	rules := []Rule{
		{
			RuleName: "first match but not allow",
			Priority: 100,
			Conditions: ConditionsBlock{All: []Condition{
				{Fact: "request.task", Operator: "equal", Value: "x"},
			}},
			Action: Action{Type: "FILTER_MODELS", Result: "DENY"},
		},
		{
			RuleName: "second would allow if reached",
			Priority: 50,
			Conditions: ConditionsBlock{All: []Condition{
				{Fact: "request.task", Operator: "equal", Value: "x"},
			}},
			Action: Action{Type: "FILTER_MODELS", Result: "ALLOW"},
		},
	}
	res, err := re.Evaluate(ctx, models, rules)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(res.QualifiedModels) != 0 {
		t.Fatalf("expect 0 qualified due to first-match short-circuit deny, got %d", len(res.QualifiedModels))
	}
}

func TestEvaluate_PriorityOrder(t *testing.T) {
	re := New()
	ctx := RequestContext{"x": 1}
	models := []Model{{"id": "m"}}
	rules := []Rule{
		{
			RuleName:   "low prio allow",
			Priority:   10,
			Conditions: ConditionsBlock{All: []Condition{{Fact: "request.x", Operator: "gt", Value: 0}}},
			Action:     Action{Type: "FILTER_MODELS", Result: "ALLOW"},
		},
		{
			RuleName:   "high prio deny",
			Priority:   20,
			Conditions: ConditionsBlock{All: []Condition{{Fact: "request.x", Operator: "gt", Value: 0}}},
			Action:     Action{Type: "FILTER_MODELS", Result: "DENY"},
		},
	}
	res, err := re.Evaluate(ctx, models, rules)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(res.QualifiedModels) != 0 {
		t.Fatalf("expect 0 qualified due to higher priority deny, got %d", len(res.QualifiedModels))
	}
}

func TestEvaluate_MultiKeySort_AscDesc_DefaultAsc(t *testing.T) {
	re := New()
	ctx := RequestContext{"t": "run"}
	models := []Model{
		{"id": "a", "score": 90, "provider": "z"},
		{"id": "b", "score": 90, "provider": "a"},
		{"id": "c", "score": 95, "provider": "m"},
	}
	rules := []Rule{
		{
			RuleName:   "allow and sort",
			Priority:   100,
			Conditions: ConditionsBlock{All: []Condition{{Fact: "request.t", Operator: "eq", Value: "run"}}},
			Action: Action{Type: "FILTER_MODELS", Result: "ALLOW", SortBy: SortByKeys{
				{Fact: "model.score", Order: "desc"},
				{Fact: "model.provider"}, // default asc
			}},
		},
	}
	res, err := re.Evaluate(ctx, models, rules)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	got := []string{res.QualifiedModels[0]["id"].(string), res.QualifiedModels[1]["id"].(string), res.QualifiedModels[2]["id"].(string)}
	// score desc puts c first; a and b tie on score so provider asc orders a then z -> b then a? Wait provider values: b:a, a:z
	// After tie-breaker, b("a") should come before a("z"). Final order: c, b, a
	want := []string{"c", "b", "a"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("expect %v, got %v", want, got)
	}
}

func TestEvaluate_OperatorsAndPathResolution(t *testing.T) {
	re := New()
	ctx := RequestContext{"mode": "CODE", "n": 10}
	// Prepare model with nested map and arrays
	models := []Model{
		{"id": "x",
			"tags":   []any{"Alpha", "beta"},
			"labels": []string{"pro", "ultra"},
			"speed":  3.0,
			"meta":   map[string]any{"tier": "gold"},
		},
	}
	rules := []Rule{
		{
			RuleName: "composite ops",
			Priority: 100,
			Conditions: ConditionsBlock{All: []Condition{
				{Fact: "request.mode", Operator: "contains", Value: "co"},  // substring, case-insens
				{Fact: "model.tags", Operator: "contains", Value: "beta"},  // array any
				{Fact: "model.labels", Operator: "contains", Value: "PRO"}, // []string case-insens
				{Fact: "model.meta.tier", Operator: "in", Value: []any{"silver", "gold"}},
				{Fact: "model.speed", Operator: "gte", Value: 3},      // int vs float
				{Fact: "request.n", Operator: "lte", Value: 10.0},     // float vs int
				{Fact: "model.unknown", Operator: "eq", Value: "any"}, // missing fact -> false -> entire all fails unless not included
			}},
			Action: Action{Type: "FILTER_MODELS", Result: "ALLOW"},
		},
	}
	// The above includes a missing fact condition; to test missing fact behavior, split into two rules
	rules[0].Conditions.All = rules[0].Conditions.All[:6] // remove the missing fact condition

	res, err := re.Evaluate(ctx, models, rules)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(res.QualifiedModels) != 1 || res.QualifiedModels[0]["id"].(string) != "x" {
		t.Fatalf("expect [x], got %+v", res.QualifiedModels)
	}
}

func TestEvaluate_Any_OR(t *testing.T) {
	re := New()
	ctx := RequestContext{"t": "x", "n": 5}
	models := []Model{{"id": "m", "speed": 1}}
	rules := []Rule{
		{
			RuleName: "or allow",
			Priority: 100,
			Conditions: ConditionsBlock{
				Any: []Condition{
					{Fact: "request.t", Operator: "eq", Value: "no"},
					{Fact: "request.n", Operator: "gt", Value: 1},
				},
			},
			Action: Action{Type: "FILTER_MODELS", Result: "ALLOW"},
		},
	}
	res, err := re.Evaluate(ctx, models, rules)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(res.QualifiedModels) != 1 {
		t.Fatalf("expect 1 qualified, got %d", len(res.QualifiedModels))
	}
}

func TestEvaluate_Not(t *testing.T) {
	re := New()
	ctx := RequestContext{"mode": "prod"}
	models := []Model{{"id": "m", "tier": "gold"}}
	rules := []Rule{
		{
			RuleName: "not deny down",
			Priority: 100,
			Conditions: ConditionsBlock{
				All: []Condition{{Fact: "model.tier", Operator: "eq", Value: "gold"}},
				Not: &Condition{Fact: "request.mode", Operator: "eq", Value: "dev"},
			},
			Action: Action{Type: "FILTER_MODELS", Result: "ALLOW"},
		},
	}
	res, err := re.Evaluate(ctx, models, rules)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(res.QualifiedModels) != 1 {
		t.Fatalf("expect 1 qualified, got %d", len(res.QualifiedModels))
	}
}

func TestEvaluate_AllAnyNot_Combined(t *testing.T) {
	re := New()
	ctx := RequestContext{"a": 1, "b": 2, "env": "prod"}
	models := []Model{{"id": "m", "ok": true}}
	rules := []Rule{
		{
			RuleName: "all+any+not",
			Priority: 100,
			Conditions: ConditionsBlock{
				All: []Condition{{Fact: "request.a", Operator: "gte", Value: 1}},
				Any: []Condition{{Fact: "request.b", Operator: "eq", Value: 0}, {Fact: "request.b", Operator: "eq", Value: 2}},
				Not: &Condition{Fact: "request.env", Operator: "eq", Value: "dev"},
			},
			Action: Action{Type: "FILTER_MODELS", Result: "ALLOW"},
		},
	}
	res, err := re.Evaluate(ctx, models, rules)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(res.QualifiedModels) != 1 {
		t.Fatalf("expect 1 qualified, got %d", len(res.QualifiedModels))
	}
}

func TestEvaluate_UnsupportedOperatorReturnsError(t *testing.T) {
	re := New()
	ctx := RequestContext{"a": 1}
	models := []Model{{"id": "x"}}
	rules := []Rule{
		{
			RuleName: "bad op",
			Priority: 1,
			Conditions: ConditionsBlock{All: []Condition{
				{Fact: "request.a", Operator: "bad", Value: 1},
			}},
			Action: Action{Type: "FILTER_MODELS", Result: "ALLOW"},
		},
	}
	_, err := re.Evaluate(ctx, models, rules)
	if err == nil {
		t.Fatalf("expect error for unsupported operator")
	}
}

func TestCompare_InAndContainsVariants(t *testing.T) {
	// contains: string substring and []any equality
	if !compareContains("HelloWorld", "world") {
		t.Fatalf("expect substring contains to be true")
	}
	if compareContains("abc", 123) {
		t.Fatalf("expect non-string item to be false for string contains")
	}
	list := []any{"a", 2, true}
	if !compareContains(list, 2) || !compareContains(list, "a") || !compareContains(list, true) {
		t.Fatalf("expect contains on []any to work for equals")
	}

	// in: value in []string and []any
	if !compareIn("X", []string{"x", "y"}) {
		t.Fatalf("expect in []string case-insens true")
	}
	if compareIn("z", []any{"x", "y"}) {
		t.Fatalf("expect in []any false")
	}
}

func TestToFloat_WithJSONNumber(t *testing.T) {
	// Build via JSON UseNumber to obtain json.Number
	var m map[string]any
	dec := json.NewDecoder(bytes.NewBufferString(`{"n": 12}`))
	dec.UseNumber()
	if err := dec.Decode(&m); err != nil {
		t.Fatalf("decode: %v", err)
	}
	v, ok := toFloat(m["n"])
	if !ok || v != 12 {
		t.Fatalf("expect 12, true; got %v, %v", v, ok)
	}
}

func TestLoader_JSON_YAML_SortByObjectAndArray(t *testing.T) {
	// JSON array
	jsonData := `[
      {
        "rule_name": "r1",
        "priority": 1,
        "conditions": {"all": [{"fact": "request.a", "operator": "eq", "value": 1}]},
        "action": {"type": "FILTER_MODELS", "result": "ALLOW", "sortBy": [{"fact": "model.x", "order": "desc"}]}
      }
    ]`
	rules, err := LoadRulesFromReader(bytes.NewBufferString(jsonData), "json")
	if err != nil || len(rules) != 1 || len(rules[0].Action.SortBy) != 1 {
		t.Fatalf("json load failed: %v, rules=%v", err, rules)
	}

	// JSON single object
	jsonData2 := `[
      {
        "rule_name": "r2",
        "priority": 1,
        "conditions": {"all": [{"fact": "request.a", "operator": "eq", "value": 1}]},
        "action": {"type": "FILTER_MODELS", "result": "ALLOW", "sortBy": {"fact": "model.y", "order": "asc"}}
      }
    ]`
	rules, err = LoadRulesFromReader(bytes.NewBufferString(jsonData2), "json")
	if err != nil || len(rules) != 1 || len(rules[0].Action.SortBy) != 1 {
		t.Fatalf("json load single object failed: %v, rules=%v", err, rules)
	}

	// YAML array
	yamlData := `
- rule_name: r3
  priority: 1
  conditions:
    all:
      - { fact: "request.a", operator: eq, value: 1 }
  action:
    type: FILTER_MODELS
    result: ALLOW
    sortBy:
      - { fact: "model.x", order: desc }
`
	rules, err = LoadRulesFromReader(bytes.NewBufferString(yamlData), "yaml")
	if err != nil || len(rules) != 1 || len(rules[0].Action.SortBy) != 1 {
		t.Fatalf("yaml load failed: %v, rules=%v", err, rules)
	}

	// YAML single object (should be supported)
	yamlData2 := `
- rule_name: r4
  priority: 1
  conditions:
    all:
      - { fact: "request.a", operator: eq, value: 1 }
  action:
    type: FILTER_MODELS
    result: ALLOW
    sortBy: { fact: "model.y", order: asc }
`
	rules, err = LoadRulesFromReader(bytes.NewBufferString(yamlData2), "yaml")
	if err != nil || len(rules) != 1 || len(rules[0].Action.SortBy) != 1 {
		t.Fatalf("yaml load single object failed: %v, rules=%v", err, rules)
	}
}

func TestLoader_UnsupportedFormat(t *testing.T) {
	_, err := LoadRulesFromReader(bytes.NewBufferString("[]"), "toml")
	if err == nil {
		t.Fatalf("expect unsupported rules format error")
	}
}
