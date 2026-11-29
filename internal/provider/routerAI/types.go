package routerai

import "encoding/json"

type modelResponse struct {
	Data []model `json:"data"`
}

// model описывает одну модель из каталога RouterAI.
// ID используется в запросе генерации, Name — для отображения.
// ContextLength — размер контекстного окна в токенах.
// SupportedParameters перечисляет поддерживаемые параметры.
// Architecture содержит форматы результата.
// Pricing содержит цены в рублях, PricingUnits — единицы тарификации.
type model struct {
	ID                  string             `json:"id"`
	Name                string             `json:"name"`
	ContextLength       *uint64            `json:"context_length"`
	SupportedParameters []string           `json:"supported_parameters"`
	Architecture        *modelArchitecture `json:"architecture"`
	Pricing             *modelPricing      `json:"pricing"`
	PricingUnits        *modelPricingUnits `json:"pricing_units"`
}

// OutputModalities перечисляет типы выходных данных, например text.
type modelArchitecture struct {
	OutputModalities []string `json:"output_modalities"`
}

// modelPricing содержит цены RouterAI в рублях.
// Единицы цен определяются через PricingUnits.
type modelPricing struct {
	Prompt     *json.Number `json:"prompt"`
	Completion *json.Number `json:"completion"`
}

// modelPricingUnits содержит единицы тарификации.
// Значение token означает цену за один токен.
// Пустая строка означает, что единица не указана.
type modelPricingUnits struct {
	Prompt     string `json:"prompt"`
	Completion string `json:"completion"`
}

/*
Пример тела запроса генерации RouterAI:

{
  "model": "example/model",
  "messages": [{"role": "user", "content": "Извлеки название компании"}],
  "stream": false,
  "max_completion_tokens": 500,
  "response_format": {
    "type": "json_schema",
    "json_schema": {
      "name": "result",
      "strict": true,
      "schema": {
        "type": "object",
        "properties": {"name": {"type": "string"}},
        "required": ["name"],
        "additionalProperties": false
      }
    }
  }
}
*/
type chatRequest struct {
	Model               string              `json:"model"`
	Messages            []chatMessage       `json:"messages"`
	Stream              bool                `json:"stream"`
	Temperature         *float64            `json:"temperature,omitempty"`
	TopP                *float64            `json:"top_p,omitempty"`
	MaxCompletionTokens *uint64             `json:"max_completion_tokens,omitempty"`
	ResponseFormat      *chatResponseFormat `json:"response_format,omitempty"`
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatResponseFormat struct {
	Type       string         `json:"type"`
	JSONSchema chatJSONSchema `json:"json_schema"`
}

type chatJSONSchema struct {
	Name   string          `json:"name"`
	Strict bool            `json:"strict"`
	Schema json.RawMessage `json:"schema"`
}

// chatResponse содержит ответ без стриминга. Текст находится в choices[].message.content.
// Error сохраняется как JSON: форма ошибки генерации требует проверки реальным ответом.
type chatResponse struct {
	ID      string          `json:"id"`
	Model   string          `json:"model"`
	Choices []chatChoice    `json:"choices"`
	Usage   *chatUsage      `json:"usage"`
	Error   json.RawMessage `json:"error"`
}

type chatChoice struct {
	FinishReason *string              `json:"finish_reason"`
	Message      *chatResponseMessage `json:"message"`
	Error        json.RawMessage      `json:"error"`
}

type chatResponseMessage struct {
	Role        string            `json:"role"`
	Content     *string           `json:"content"`
	Refusal     *string           `json:"refusal"`
	ToolCalls   []json.RawMessage `json:"tool_calls"`
	Annotations []chatAnnotation  `json:"annotations"`
}

// chatUsage принимает названия из OpenAPI RouterAI и совместимые названия Chat Completions.
// Противоречащие друг другу счётчики не выбираются молча: преобразование вернёт ошибку.
// Cost — стоимость всего запроса в рублях, если провайдер её сообщил.
type chatUsage struct {
	InputTokens      *uint64      `json:"input_tokens"`
	OutputTokens     *uint64      `json:"output_tokens"`
	PromptTokens     *uint64      `json:"prompt_tokens"`
	CompletionTokens *uint64      `json:"completion_tokens"`
	Cost             *json.Number `json:"cost"`
}

type chatAnnotation struct {
	Type        string           `json:"type"`
	URLCitation *chatURLCitation `json:"url_citation"`
}

type chatURLCitation struct {
	URL     *string `json:"url"`
	Title   *string `json:"title"`
	Content *string `json:"content"`
}
