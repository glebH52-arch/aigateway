package grpcserver

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	aiv1 "aigateway/api/gen/ai/v1"
	"aigateway/internal/provider"
	"aigateway/internal/provider/openrouter"
	"aigateway/internal/provider/polza"
	routerai "aigateway/internal/provider/routerAI"
	"aigateway/internal/service"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
)

func testClient(t *testing.T, adapter provider.Provider) aiv1.AIGatewayServiceClient {
	t.Helper()
	gateway, err := service.New(adapter)
	if err != nil {
		t.Fatal(err)
	}
	gateway.SetRetry(provider.RetryConfig{Attempts: 3, BaseDelay: time.Millisecond, MaxDelay: time.Millisecond})
	listener := bufconn.Listen(1024 * 1024)
	server := grpc.NewServer()
	aiv1.RegisterAIGatewayServiceServer(server, New(gateway))
	go server.Serve(listener)
	conn, err := grpc.NewClient("passthrough:///local", grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) { return listener.Dial() }))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close(); server.Stop(); listener.Close() })
	return aiv1.NewAIGatewayServiceClient(conn)
}

func TestProviderScenarios(t *testing.T) {
	factories := map[string]func(*http.Client, string, string) provider.Provider{
		"openrouter": func(c *http.Client, k, u string) provider.Provider { return openrouter.New(c, k, u) },
		"routerai":   func(c *http.Client, k, u string) provider.Provider { return routerai.New(c, k, u) },
		"polza":      func(c *http.Client, k, u string) provider.Provider { return polza.New(c, k, u) },
	}
	for name, factory := range factories {
		t.Run(name, func(t *testing.T) {
			cases := []struct {
				name     string
				status   int
				body     string
				code     codes.Code
				reason   string
				schema   bool
				catalog  bool
				attempts int
			}{
				{"plain", 200, `{"choices":[{"finish_reason":"stop","message":{"role":"assistant","content":"hello"}}]}`, codes.OK, "", false, false, 1},
				{"schema", 200, `{"choices":[{"finish_reason":"stop","message":{"role":"assistant","content":"{\"ok\":true}"}}]}`, codes.OK, "", true, false, 1},
				{"invalid schema result", 200, `{"choices":[{"finish_reason":"stop","message":{"role":"assistant","content":"broken"}}]}`, codes.OK, "", true, false, 1},
				{"incomplete response", 200, `{"choices":`, codes.Unknown, "OUTCOME_UNKNOWN", false, false, 1},
				{"redirect", 307, `{}`, codes.FailedPrecondition, "PROVIDER_REDIRECT", false, false, 1},
				{"rate limit", 429, `{"error":{"message":"secret body"}}`, codes.ResourceExhausted, "RATE_LIMITED", false, false, 1},
				{"empty access", 401, ``, codes.FailedPrecondition, "PROVIDER_ACCESS_DENIED", false, false, 1},
				{"catalog empty access", 401, ``, codes.FailedPrecondition, "PROVIDER_ACCESS_DENIED", false, true, 1},
				{"access", 401, `{}`, codes.FailedPrecondition, "PROVIDER_ACCESS_DENIED", false, false, 1},
				{"quota", 402, `{}`, codes.ResourceExhausted, "PROVIDER_QUOTA_EXCEEDED", false, false, 1},
				{"missing", 404, `{}`, codes.NotFound, "PROVIDER_MODEL_NOT_FOUND", false, false, 1},
				{"rejected", 422, `{}`, codes.InvalidArgument, "PROVIDER_REJECTED_REQUEST", false, false, 1},
				{"unknown", 503, `{}`, codes.Unknown, "OUTCOME_UNKNOWN", false, false, 1},
				{"length", 200, `{"choices":[{"finish_reason":"length","message":{"role":"assistant","content":"partial"}}],"usage":{"prompt_tokens":3,"completion_tokens":1}}`, codes.FailedPrecondition, "GENERATION_TRUNCATED", false, false, 1},
				{"refusal", 200, `{"choices":[{"finish_reason":"stop","message":{"role":"assistant","refusal":"no"}}]}`, codes.FailedPrecondition, "MODEL_REFUSAL", false, false, 1},
				{"catalog empty", 200, `{"data":[]}`, codes.OK, "", false, true, 1},
				{"catalog rate", 429, `{}`, codes.ResourceExhausted, "RATE_LIMITED", false, true, 3},
				{"catalog unavailable", 503, `{}`, codes.Unavailable, "UNAVAILABLE", false, true, 3},
				{"catalog invalid", 200, `{}`, codes.DataLoss, "INVALID_PROVIDER_RESPONSE", false, true, 1},
			}
			for _, tc := range cases {
				t.Run(tc.name, func(t *testing.T) {
					var calls atomic.Int32
					httpServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
						calls.Add(1)
						w.WriteHeader(tc.status)
						io.WriteString(w, tc.body)
					}))
					defer httpServer.Close()
					client := testClient(t, factory(httpServer.Client(), "local", httpServer.URL))
					ctx, cancel := context.WithTimeout(context.Background(), time.Second)
					defer cancel()
					var err error
					var result *aiv1.GenerateResponse
					if tc.catalog {
						_, err = client.ListModels(ctx, &aiv1.ListModelRequest{})
					} else {
						req := &aiv1.GenerateRequest{Provider: name, Model: "local", Messages: []*aiv1.Message{{Role: "user", Content: "hello"}}}
						if tc.schema {
							schema := `{"type":"object","properties":{"ok":{"type":"boolean"}},"required":["ok"],"additionalProperties":false}`
							req.JsonSchema = &schema
						}
						result, err = client.Generate(ctx, req)
					}
					if status.Code(err) != tc.code {
						t.Fatalf("error = %v, want %v", err, tc.code)
					}
					if calls.Load() != int32(tc.attempts) {
						t.Fatalf("calls = %d", calls.Load())
					}
					if tc.reason != "" {
						found := false
						for _, d := range status.Convert(err).Details() {
							if info, ok := d.(*errdetails.ErrorInfo); ok && info.Reason == tc.reason {
								found = true
							}
						}
						if !found {
							t.Fatalf("missing reason: %v", err)
						}
					}
					if tc.name == "length" {
						found := false
						for _, d := range status.Convert(err).Details() {
							if partial, ok := d.(*aiv1.GenerateResponse); ok && partial.RawText == "partial" && partial.Usage.GetInputTokens() == 3 {
								found = true
							}
						}
						if !found {
							t.Fatal("missing partial response")
						}
					}
					if tc.name == "invalid schema result" && result.Status != aiv1.GenerationStatus_GENERATION_STATUS_INVALID_STRUCTURED_OUTPUT {
						t.Fatal(result)
					}
					if tc.name == "schema" && result.GetStructuredJson() == "" {
						t.Fatal(result)
					}
				})
			}
		})
	}
}
