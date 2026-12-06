package openrouter

import "encoding/json"

// model описывает одну модель из каталога OpenRouter.
// ID используется в запросе генерации, Name — для отображения пользователю.
// ContextLength — размер контекстного окна в токенах.
// SupportedParameters перечисляет поддерживаемые параметры API, например temperature.
// Architecture содержит форматы результата, Pricing — тарифы,
// TopProvider — ограничения основного поставщика модели внутри OpenRouter.
type model struct {
	ID                  string             `json:"id"`
	Name                string             `json:"name"`
	ContextLength       *uint64            `json:"context_length"`
	SupportedParameters []string           `json:"supported_parameters"`
	Architecture        *modelArchitecture `json:"architecture"`
	Pricing             *modelPricing      `json:"pricing"`
	TopProvider         *modelTopProvider  `json:"top_provider"`
}

// modelArchitecture содержит сведения о форматах результата модели.
// OutputModalities перечисляет типы выходных данных, например text или image.
type modelArchitecture struct {
	OutputModalities []string `json:"output_modalities"`
}

// modelPricing содержит тарифы OpenRouter в долларах США за один токен.
// Prompt — цена входного токена, Completion — выходного.
type modelPricing struct {
	Prompt     *string `json:"prompt"`
	Completion *string `json:"completion"`
}

// modelTopProvider содержит ограничения основного поставщика модели внутри OpenRouter.
// MaxCompletionTokens — максимальное количество токенов в ответе; nil — лимит неизвестен.
type modelTopProvider struct {
	MaxCompletionTokens *uint64 `json:"max_completion_tokens"`
}

type modelResponse struct {
	Data []model `json:"data"`
}

/*
OpenRouter ожидает такой формат запроса:

	{
	  "model": "example/model",
	  "messages": [
	    {"role": "user", "content": "Извлеки название компании"}
	  ],
	  "max_completion_tokens": 500,
	  "response_format": {
	    "type": "json_schema",
	    "json_schema": {
	      "name": "result",
	      "strict": true,
	      "schema": {
	        "type": "object",
	        "properties": {
	          "company_name": {"type": "string"}
	        },
	        "required": ["company_name"],
	        "additionalProperties": false
	      }
	    }
	  }
	}
*/
type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatJSONSchema struct {
	Name   string          `json:"name"`
	Strict bool            `json:"strict"`
	Schema json.RawMessage `json:"schema"`
}

type chatResponseFormat struct {
	Type       string         `json:"type"`
	JSONSchema chatJSONSchema `json:"json_schema"`
}

type chatRequest struct {
	Model               string                   `json:"model"`
	Messages            []chatMessage            `json:"messages"`
	Temperature         *float64                 `json:"temperature,omitempty"`
	TopP                *float64                 `json:"top_p,omitempty"`
	MaxCompletionTokens *uint64                  `json:"max_completion_tokens,omitempty"`
	ResponseFormat      *chatResponseFormat      `json:"response_format,omitempty"`
	Provider            *chatProviderPreferences `json:"provider,omitempty"`
}

type chatProviderPreferences struct {
	RequireParameters bool `json:"require_parameters"`
	AllowFallbacks    bool `json:"allow_fallbacks"`
}

/*
Пример ответа OpenRouter на запрос генерации без стриминга:

	{
	  "id": "gen-example",
	  "model": "example/model",
	  "choices": [
	    {
	      "finish_reason": "stop",
	      "message": {
	        "role": "assistant",
	        "content": "{\"company_name\":\"Ромашка\"}"
	      }
	    }
	  ],
	  "usage": {
	    "prompt_tokens": 120,
	    "completion_tokens": 15,
	    "cost": 0.0000123
	  }
	}

Сгенерированный текст находится в choices[].message.content.
FinishReason содержит причину завершения: stop — обычное завершение,
length — остановка по ограничению длины.
Usage содержит расход токенов и стоимость всего запроса.
*/

type chatResponse struct {
	ID      string       `json:"id"`
	Model   string       `json:"model"`
	Choices []chatChoice `json:"choices"`
	Usage   *chatUsage   `json:"usage"`
	Error   *chatError   `json:"error"`
}

type chatChoice struct {
	FinishReason *string              `json:"finish_reason"`
	Message      *chatResponseMessage `json:"message"`
	Error        *chatError           `json:"error"`
}

type chatResponseMessage struct {
	Role        string            `json:"role"`
	Content     *string           `json:"content"`
	Annotations []chatAnnotation  `json:"annotations"`
	Refusal     *string           `json:"refusal"`
	ToolCalls   []json.RawMessage `json:"tool_calls"`
}

type chatUsage struct {
	PromptTokens     *uint64      `json:"prompt_tokens"`
	CompletionTokens *uint64      `json:"completion_tokens"`
	Cost             *json.Number `json:"cost"`
}

type chatError struct {
	Code     int             `json:"code"`
	Message  string          `json:"message"`
	Metadata json.RawMessage `json:"metadata"`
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
