package websearcher

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"

	"golang.org/x/time/rate"
)

// tavilyService represents the Tavily-backed web searcher service.
type tavilyService struct {
	apiKey  string
	mu      *sync.Mutex
	limiter *rate.Limiter
	client  *http.Client
}

// tavilySearchRequest is the request body for the Tavily search API.
type tavilySearchRequest struct {
	Query      string `json:"query"`
	MaxResults int    `json:"max_results"`
	APIKey     string `json:"api_key"`
}

// tavilySearchResponse is the response body from the Tavily search API.
type tavilySearchResponse struct {
	Results []tavilyResult `json:"results"`
}

// tavilyResult represents a single search result from Tavily.
type tavilyResult struct {
	URL   string  `json:"url"`
	Title string  `json:"title"`
	Score float64 `json:"score"`
}

// NewTavilyService creates a new instance of the Tavily web searcher service.
// Parameters:
// - apiKey: The Tavily API key.
// - mu: A mutex for synchronizing access to shared resources.
// - limiter: A rate limiter to control the rate of API requests.
// Returns: A new instance of the Service interface and an error if any occurred.
func NewTavilyService(apiKey string, mu *sync.Mutex, limiter *rate.Limiter) (Service, error) {
	if apiKey == "" {
		return nil, fmt.Errorf("tavily API key is required")
	}

	return &tavilyService{
		apiKey:  apiKey,
		mu:      mu,
		limiter: limiter,
		client:  &http.Client{},
	}, nil
}

// Search searches the given query using the Tavily API and returns result URLs.
func (s *tavilyService) Search(ctx context.Context, query string, limit uint8) (urls []string, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err = s.limiter.Wait(ctx); err != nil {
		return nil, fmt.Errorf("rate limit exceeded: %w", err)
	}
	if limit > 20 {
		limit = 20
	}

	reqBody := tavilySearchRequest{
		Query:      query,
		MaxResults: int(limit),
		APIKey:     s.apiKey,
	}

	bodyBytes, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.tavily.com/search", strings.NewReader(string(bodyBytes)))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := s.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to search: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("tavily API returned status %d", resp.StatusCode)
	}

	var searchResp tavilySearchResponse
	if err = json.NewDecoder(resp.Body).Decode(&searchResp); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	if len(searchResp.Results) == 0 {
		return nil, fmt.Errorf("no results found")
	}

	urls = make([]string, 0, len(searchResp.Results))
	for _, r := range searchResp.Results {
		urls = append(urls, r.URL)
	}

	return urls, nil
}
