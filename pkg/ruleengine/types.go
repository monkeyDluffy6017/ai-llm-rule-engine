package ruleengine

import (
	"encoding/json"
)

// RequestContext 表示请求上下文
type RequestContext map[string]any

// Model 表示单个可用模型的元数据
type Model map[string]any

// SortKey 定义一个排序维度
type SortKey struct {
	Fact  string `json:"fact" yaml:"fact"`
	Order string `json:"order" yaml:"order"`
}

// SortByKeys 允许既可以是对象也可以是对象数组
type SortByKeys []SortKey

func (s *SortByKeys) UnmarshalJSON(b []byte) error {
	if len(b) == 0 || string(b) == "null" {
		*s = nil
		return nil
	}
	var arr []SortKey
	if err := json.Unmarshal(b, &arr); err == nil {
		*s = arr
		return nil
	}
	var single SortKey
	if err := json.Unmarshal(b, &single); err == nil {
		*s = []SortKey{single}
		return nil
	}
	return json.Unmarshal(b, (*[]SortKey)(s))
}

// ConditionsBlock 规则条件块，目前仅支持 all (AND)
type ConditionsBlock struct {
	All []Condition `json:"all" yaml:"all"`
}

// Condition 单个条件
type Condition struct {
	Fact     string `json:"fact" yaml:"fact"`
	Operator string `json:"operator" yaml:"operator"`
	Value    any    `json:"value" yaml:"value"`
}

// Action 动作，目前仅支持 FILTER_MODELS/ALLOW
type Action struct {
	Type   string     `json:"type" yaml:"type"`
	Result string     `json:"result" yaml:"result"`
	SortBy SortByKeys `json:"sortBy,omitempty" yaml:"sortBy,omitempty"`
}

// Rule 规则
type Rule struct {
	RuleName   string          `json:"rule_name" yaml:"rule_name"`
	Priority   int             `json:"priority" yaml:"priority"`
	Conditions ConditionsBlock `json:"conditions" yaml:"conditions"`
	Action     Action          `json:"action" yaml:"action"`
}

// EvaluateResult 引擎输出
type EvaluateResult struct {
	QualifiedModels []Model `json:"qualified_models"`
}

// Engine 规则引擎
type Engine struct{}

// New 创建引擎
func New() *Engine { return &Engine{} }
