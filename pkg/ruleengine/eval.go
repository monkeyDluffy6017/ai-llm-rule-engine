package ruleengine

import (
	"errors"
	"fmt"
	"sort"
	"strings"
)

// Evaluate 执行规则评估：
// - 对每个模型，按 priority 降序遍历规则，首次匹配即执行动作并短路
// - ALLOW 则加入候选
// - 所有模型评估完成后，若任意规则含有 sortBy，则按 sortBy 顺序对最终列表排序
func (e *Engine) Evaluate(ctx RequestContext, models []Model, rules []Rule) (EvaluateResult, error) {
	if len(models) == 0 {
		return EvaluateResult{QualifiedModels: nil}, nil
	}
	// 规则按优先级降序
	sortedRules := make([]Rule, len(rules))
	copy(sortedRules, rules)
	sort.Slice(sortedRules, func(i, j int) bool { return sortedRules[i].Priority > sortedRules[j].Priority })

	qualified := make([]Model, 0)
	// 记录全局排序键（只要有任一匹配规则包含 sortBy，则用于最终排序）
	var globalSortKeys SortByKeys

	for _, m := range models {
		for _, r := range sortedRules {
			matched, err := e.matchConditions(ctx, m, r.Conditions)
			if err != nil {
				return EvaluateResult{}, err
			}
			if matched {
				if strings.EqualFold(r.Action.Type, "FILTER_MODELS") && strings.EqualFold(r.Action.Result, "ALLOW") {
					qualified = append(qualified, m)
					// 记录排序键（只记录第一条命中的规则的 sortBy）
					if len(globalSortKeys) == 0 && len(r.Action.SortBy) > 0 {
						globalSortKeys = r.Action.SortBy
					}
				}
				// 首次匹配即短路，处理下一个模型
				break
			}
		}
	}

	// 如果定义了 sortBy，则对最终合格模型排序
	if len(qualified) > 0 && len(globalSortKeys) > 0 {
		if err := sortModelsByKeys(qualified, globalSortKeys); err != nil {
			return EvaluateResult{}, err
		}
	}
	return EvaluateResult{QualifiedModels: qualified}, nil
}

// matchConditions 支持 All(AND)/Any(OR)/Not 组合：
// - All 中所有条件都需为真
// - Any 中至少一条为真（若提供）
// - Not 条件为真则整体为假
// 若 All/Any/Not 全部为空，则视为真
func (e *Engine) matchConditions(ctx RequestContext, model Model, conds ConditionsBlock) (bool, error) {
	// All
	for _, c := range conds.All {
		ok, err := e.evaluateCondition(ctx, model, c)
		if err != nil {
			return false, err
		}
		if !ok {
			return false, nil
		}
	}

	// Any
	if len(conds.Any) > 0 {
		anyOK := false
		for _, c := range conds.Any {
			ok, err := e.evaluateCondition(ctx, model, c)
			if err != nil {
				return false, err
			}
			if ok {
				anyOK = true
				break
			}
		}
		if !anyOK {
			return false, nil
		}
	}

	// Not
	if conds.Not != nil {
		ok, err := e.evaluateCondition(ctx, model, *conds.Not)
		if err != nil {
			return false, err
		}
		if ok {
			return false, nil
		}
	}
	return true, nil
}

func (e *Engine) evaluateCondition(ctx RequestContext, model Model, c Condition) (bool, error) {
	value := c.Value
	factValue, found := resolveFactValue(ctx, model, c.Fact)
	if !found {
		// 对不存在的 fact 统一视为不匹配
		return false, nil
	}
	switch strings.ToLower(c.Operator) {
	case "equal", "eq":
		return compareEqual(factValue, value), nil
	case "not_equal", "ne":
		return !compareEqual(factValue, value), nil
	case "contains":
		return compareContains(factValue, value), nil
	case "in":
		return compareIn(factValue, value), nil
	case "gt":
		return compareNumber(factValue, value, func(a, b float64) bool { return a > b }), nil
	case "gte":
		return compareNumber(factValue, value, func(a, b float64) bool { return a >= b }), nil
	case "lt":
		return compareNumber(factValue, value, func(a, b float64) bool { return a < b }), nil
	case "lte":
		return compareNumber(factValue, value, func(a, b float64) bool { return a <= b }), nil
	default:
		return false, fmt.Errorf("unsupported operator: %s", c.Operator)
	}
}

// resolveFactValue 支持以下路径：
// - request.xxx
// - model.xxx
// - model.nested.field（通过点号深取）
func resolveFactValue(ctx RequestContext, model Model, path string) (any, bool) {
	parts := strings.Split(path, ".")
	if len(parts) == 0 {
		return nil, false
	}
	switch parts[0] {
	case "request":
		return deepGet(map[string]any(ctx), parts[1:])
	case "model":
		return deepGet(map[string]any(model), parts[1:])
	default:
		return nil, false
	}
}

func deepGet(m map[string]any, path []string) (any, bool) {
	var cur any = m
	for _, p := range path {
		switch node := cur.(type) {
		case map[string]any:
			v, ok := node[p]
			if !ok {
				return nil, false
			}
			cur = v
		case []any:
			// 不支持通过名称索引数组（为保持简洁）
			return nil, false
		default:
			return nil, false
		}
	}
	return cur, true
}

func compareEqual(a, b any) bool {
	switch va := a.(type) {
	case string:
		vb, ok := toString(b)
		return ok && strings.EqualFold(va, vb)
	case bool:
		vb, ok := toBool(b)
		return ok && va == vb
	case float64:
		vb, ok := toFloat(b)
		return ok && va == vb
	case int, int32, int64, float32:
		fa, ok1 := toFloat(a)
		fb, ok2 := toFloat(b)
		return ok1 && ok2 && fa == fb
	default:
		return fmt.Sprintf("%v", a) == fmt.Sprintf("%v", b)
	}
}

func compareContains(container, item any) bool {
	// 数组包含 或 字符串包含
	switch v := container.(type) {
	case []any:
		for _, e := range v {
			if compareEqual(e, item) {
				return true
			}
		}
		return false
	case []string:
		is, _ := toString(item)
		for _, e := range v {
			if strings.EqualFold(e, is) {
				return true
			}
		}
		return false
	case string:
		is, ok := toString(item)
		return ok && strings.Contains(strings.ToLower(v), strings.ToLower(is))
	default:
		return false
	}
}

func compareIn(value any, collection any) bool {
	switch c := collection.(type) {
	case []any:
		for _, e := range c {
			if compareEqual(value, e) {
				return true
			}
		}
		return false
	case []string:
		vs, _ := toString(value)
		for _, e := range c {
			if strings.EqualFold(e, vs) {
				return true
			}
		}
		return false
	default:
		return false
	}
}

func toFloat(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case float32:
		return float64(x), true
	case int:
		return float64(x), true
	case int64:
		return float64(x), true
	case int32:
		return float64(x), true
	case jsonNumber:
		f, err := x.Float64()
		return f, err == nil
	default:
		return 0, false
	}
}

func toString(v any) (string, bool) {
	switch x := v.(type) {
	case string:
		return x, true
	default:
		return fmt.Sprintf("%v", v), true
	}
}

func toBool(v any) (bool, bool) {
	switch x := v.(type) {
	case bool:
		return x, true
	default:
		return false, false
	}
}

// 用于兼容 encoding/json 的数字类型在 map[string]any 中的落地
// 这里定义一个最小接口，便于在不引入 json 包的情况下判断
// 实际上我们仍在 go.mod 中使用标准库，无需额外依赖
// 为避免循环导入，将签名拷贝至此

type jsonNumber interface {
	Float64() (float64, error)
}

func sortModelsByKeys(models []Model, keys SortByKeys) error {
	sort.SliceStable(models, func(i, j int) bool {
		for _, k := range keys {
			ai, _ := resolveFactValue(nil, models[i], k.Fact)
			aj, _ := resolveFactValue(nil, models[j], k.Fact)
			order := strings.ToLower(k.Order)
			cmp, ok := compareForSort(ai, aj)
			if !ok {
				continue
			}
			if order == "desc" {
				cmp = -cmp
			}
			if cmp < 0 {
				return true
			}
			if cmp > 0 {
				return false
			}
		}
		return false
	})
	return nil
}

func compareNumber(a, b any, op func(a, b float64) bool) bool {
	fa, ok1 := toFloat(a)
	fb, ok2 := toFloat(b)
	return ok1 && ok2 && op(fa, fb)
}

// 返回 -1,0,1 分别表示 a<b, a==b, a>b；若不可比，返回 ok=false
func compareForSort(a, b any) (int, bool) {
	if af, ok1 := toFloat(a); ok1 {
		if bf, ok2 := toFloat(b); ok2 {
			if af < bf {
				return -1, true
			}
			if af > bf {
				return 1, true
			}
			return 0, true
		}
	}
	as, _ := toString(a)
	bs, _ := toString(b)
	if as < bs {
		return -1, true
	}
	if as > bs {
		return 1, true
	}
	return 0, true
}

var ErrUnsupportedAction = errors.New("unsupported action type or result")
