package routerai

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

func (p *Provider) Name() string {
	return "routerai"
}
