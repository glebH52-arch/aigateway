package polza

import "encoding/json"

type modelResponse struct {
	Data    []model   `json:"data"`
	Error   *apiError `json:"error"`
	TraceID string    `json:"trace_id"`
}

type model struct {
	ID           string             `json:"id"`
	Name         string             `json:"name"`
	Architecture *modelArchitecture `json:"architecture"`
	TopProvider  *modelTopProvider  `json:"top_provider"`
}

type modelArchitecture struct {
	OutputModalities []string `json:"output_modalities"`
}

type modelTopProvider struct {
	ContextLength       *uint64            `json:"context_length"`
	MaxCompletionTokens *uint64            `json:"max_completion_tokens"`
	Pricing             *modelPricing      `json:"pricing"`
	Capabilities        *modelCapabilities `json:"capabilities"`
}

// modelPricing содержит строки с ценами уже за миллион токенов, а не за один.
type modelPricing struct {
	PromptPerMillion     *string `json:"prompt_per_million"`
	CompletionPerMillion *string `json:"completion_per_million"`
	Currency             string  `json:"currency"`
}

type modelCapabilities struct {
	JSONSchemaStrict *modelCapability `json:"json_schema_strict"`
}

type modelCapability struct {
	Status string `json:"status"`
}

/*
Пример запроса Polza без стриминга:

	{
	  "model": "example/model",
	  "messages": [{"role": "user", "content": "Извлеки название компании"}],
	  "stream": false,
	  "max_completion_tokens": 500,
	  "provider": {"require_parameters": true, "allow_fallbacks": false},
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
	Model               string                  `json:"model"`
	Messages            []chatMessage           `json:"messages"`
	Stream              bool                    `json:"stream"`
	Temperature         *float64                `json:"temperature,omitempty"`
	TopP                *float64                `json:"top_p,omitempty"`
	MaxCompletionTokens *uint64                 `json:"max_completion_tokens,omitempty"`
	ResponseFormat      *chatResponseFormat     `json:"response_format,omitempty"`
	Provider            chatProviderPreferences `json:"provider"`
}

type chatProviderPreferences struct {
	RequireParameters bool `json:"require_parameters"`
	AllowFallbacks    bool `json:"allow_fallbacks"`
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

type chatResponse struct {
	ID       string       `json:"id"`
	Model    string       `json:"model"`
	Provider string       `json:"provider"`
	Choices  []chatChoice `json:"choices"`
	Usage    *chatUsage   `json:"usage"`
	Error    *apiError    `json:"error"`
	TraceID  string       `json:"trace_id"`
}

type chatChoice struct {
	FinishReason *string              `json:"finish_reason"`
	Message      *chatResponseMessage `json:"message"`
}

type chatResponseMessage struct {
	Role        string            `json:"role"`
	Content     *string           `json:"content"`
	Refusal     *string           `json:"refusal"`
	ToolCalls   []json.RawMessage `json:"tool_calls"`
	Annotations []chatAnnotation  `json:"annotations"`
}

// CostRUB — стоимость всего запроса в рублях; Cost — её документированный синоним.
// Неизвестные значения остаются nil. Токены не восстанавливаем из total_tokens.
type chatUsage struct {
	PromptTokens     *uint64      `json:"prompt_tokens"`
	CompletionTokens *uint64      `json:"completion_tokens"`
	CostRUB          *json.Number `json:"cost_rub"`
	Cost             *json.Number `json:"cost"`
}

type apiError struct {
	Code     string          `json:"code"`
	Message  string          `json:"message"`
	TraceID  string          `json:"trace_id"`
	Details  json.RawMessage `json:"details"`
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
