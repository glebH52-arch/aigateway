package openrouter

import "net/http"

type Provider struct {
	client  *http.Client
	apiKey  string
	baseURL string
}

func New(client *http.Client, apiKey string, baseURL string) *Provider {
	return &Provider{
		client:  client,
		apiKey:  apiKey,
		baseURL: baseURL,
	}
}

func (o *Provider) Name() string {
	return "openrouter"
}
