# ai-llm-rule-engine

一个面向 LLM 路由的声明式规则引擎（Go 库），用于对可用模型进行基于上下文的筛选和多维度排序，适合在 Higress 的 `ai-llm-router` 插件中按策略进行“任务特定路由”。

## 功能特性
- 声明式规则（JSON/YAML）
- 支持条件 `all` (AND)、`any` (OR)、`not` (NOT)
- 支持操作符：`equal`/`not_equal`、`contains`、`in`、`gt/gte/lt/lte`
- 首次匹配即生效（first match wins）
- 动作：`FILTER_MODELS` + `ALLOW`
- 多维度排序 `sortBy`（支持写单个对象或对象数组；未指定 `order` 时默认升序）
- 点号路径取值：`request.xxx`、`model.xxx`、`model.nested.field`

## 安装
```bash
go get github.com/monkeyDluffy6017/ai-llm-rule-engine
```

## 快速开始
```go
import engine "github.com/monkeyDluffy6017/ai-llm-rule-engine/pkg/ruleengine"

ctx := engine.RequestContext{
    "task_type": "code_review",
    "mode":      "code_mode",
    "user_tier": "enterprise",
}

models := []engine.Model{
    {"model_id": "claude-3-opus-20240229", "tags": []any{"code-review-expert"}, "availability_status": "UP"},
    {"model_id": "experimental-code-god-v2", "tags": []any{"code-review-expert"}, "availability_status": "DOWN"},
}

rules, _ := engine.LoadRulesFromFile("examples/rules.yaml")
re := engine.New()
res, _ := re.Evaluate(ctx, models, rules)
// res.QualifiedModels 即为符合条件并排序后的模型列表
```

## 规则示例 (YAML)
```yaml
- rule_name: Route Code Review to Expert Models
  priority: 100
  conditions:
    all:
      - { fact: "request.task_type", operator: equal, value: "code_review" }
      - { fact: "model.tags", operator: contains, value: "code-review-expert" }
      - { fact: "model.availability_status", operator: equal, value: "UP" }
  action:
    type: FILTER_MODELS
    result: ALLOW
    sortBy:
      - { fact: "model.quality_benchmark_scores.human_eval", order: desc }
      - { fact: "model.provider", order: asc }
```

### OR / NOT 示例 (YAML)
```yaml
- rule_name: Allow when any matches and not in dev
  priority: 90
  conditions:
    any:
      - { fact: "request.task_type", operator: equal, value: "chat" }
      - { fact: "request.user_tier", operator: equal, value: "enterprise" }
    not: { fact: "request.env", operator: equal, value: "dev" }
  action:
    type: FILTER_MODELS
    result: ALLOW
```

## 与 Higress `ai-llm-router` 集成建议
- 在 `higress/plugins/wasm-go/extensions/ai-llm-router/go.mod` 中加入依赖：
  ```
  require github.com/monkeyDluffy6017/ai-llm-rule-engine latest
  ```
- 在策略执行位置：
  1. 构造 `RequestContext`（含 task_type/mode/language/prompt_length 等）。
  2. 将模型元数据映射到 `[]Model`（map[string]any）。
  3. 加载规则（JSON 或 YAML），并缓存到内存。
  4. 调用 `Evaluate` 得到 `QualifiedModels`，交由后续“偏好选择/打分/权重”阶段处理。

## 设计约束与说明
- 支持 `conditions.all`（AND）、`conditions.any`（OR）和 `conditions.not`（NOT）。若三者皆为空则视为命中。
- `contains` 同时支持：数组包含与字符串包含。
- 数值比较统一转为 `float64` 后比较，YAML/JSON 均可。
- 规则优先级：数值越大优先级越高。
- 首次匹配即短路（first match wins）：同一模型一旦匹配某条规则并 ALLOW，不再继续匹配其他规则。

## 运行示例
```bash
cd cmd/demo && go run .
```

## 测试
```bash
go test ./...
```
