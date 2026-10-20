package query

import (
	"testing"

	"github.com/alibaba/UnifiedModel/internal/query/planrender"
	"github.com/alibaba/UnifiedModel/pkg/model"
)

func TestHTTPAPIRenderer_GETRequest(t *testing.T) {
	renderer := httpAPIRenderer{}

	if renderer.Family() != "http-api" {
		t.Errorf("expected family 'http-api', got %q", renderer.Family())
	}

	if !renderer.SupportsMethod(planrender.MethodGetEvents) {
		t.Error("expected renderer to support get_events method")
	}

	if renderer.SupportsMethod(planrender.MethodGetMetrics) {
		t.Error("expected renderer to NOT support get_metrics method")
	}

	req := planrender.Request{
		Method: planrender.MethodGetEvents,
		DataSet: model.UModelElement{
			Kind:   "event_set",
			Domain: "devops",
			Name:   "devops.event.ops_activity",
			Spec: map[string]any{
				"time_field":       "start_time",
				"start_time_field": "start_time",
				"end_time_field":   "end_time",
			},
		},
		Storage: model.UModelElement{
			Kind:   "http_api",
			Domain: "devops",
			Name:   "devops.openapi.ops_activity",
			Spec: map[string]any{
				"base_url":      "https://api.ops.example.com",
				"endpoint":      "/v1/activities",
				"method":        "GET",
				"auth_type":     "bearer",
				"auth_token":    "test-token",
				"default_limit": 100,
				"max_limit":     1000,
			},
		},
		DataLinkMapping: map[string]any{
			"id":          "service_id",
			"environment": "environment",
		},
		StorageLinkMapping: map[string]any{
			"service_id":  "service_id",
			"environment": "environment",
			"start_time":  "start_time",
			"end_time":    "end_time",
		},
		EntityIDs: []string{"svc-123"},
		MethodQuery: "platform = 'aliyun' and scenario = 'config_change'",
		StartTime: "2026-10-01T00:00:00Z",
		EndTime:   "2026-10-20T23:59:59Z",
		Limit:     50,
	}

	result, err := renderer.Render(req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Verify API type
	if result["api_type"] != "http" {
		t.Errorf("expected api_type 'http', got %v", result["api_type"])
	}

	// Verify method
	if result["method"] != "GET" {
		t.Errorf("expected method 'GET', got %v", result["method"])
	}

	// Verify URL
	expectedURL := "https://api.ops.example.com/v1/activities"
	if result["url"] != expectedURL {
		t.Errorf("expected URL %q, got %v", expectedURL, result["url"])
	}

	// Verify query params
	queryParams, ok := result["query_params"].(map[string]any)
	if !ok {
		t.Fatal("expected query_params to be a map")
	}

	// Check entity ID mapping
	if serviceIDs, ok := queryParams["service_id"].([]string); !ok || len(serviceIDs) != 1 || serviceIDs[0] != "svc-123" {
		t.Errorf("expected service_id to be ['svc-123'], got %v", queryParams["service_id"])
	}

	// Check time range
	if queryParams["start_time"] != "2026-10-01T00:00:00Z" {
		t.Errorf("expected start_time '2026-10-01T00:00:00Z', got %v", queryParams["start_time"])
	}
	if queryParams["end_time"] != "2026-10-20T23:59:59Z" {
		t.Errorf("expected end_time '2026-10-20T23:59:59Z', got %v", queryParams["end_time"])
	}

	// Check filters
	filters, ok := queryParams["filters"].([]map[string]any)
	if !ok || len(filters) != 2 {
		t.Fatalf("expected 2 filters, got %v", queryParams["filters"])
	}

	// Verify headers
	headers, ok := result["headers"].(map[string]string)
	if !ok {
		t.Fatal("expected headers to be a map")
	}
	if headers["Authorization"] != "Bearer test-token" {
		t.Errorf("expected Authorization header 'Bearer test-token', got %v", headers["Authorization"])
	}
}

func TestHTTPAPIRenderer_MissingConfig(t *testing.T) {
	renderer := httpAPIRenderer{}

	req := planrender.Request{
		Method: planrender.MethodGetEvents,
		DataSet: model.UModelElement{
			Kind: "event_set",
			Spec: map[string]any{},
		},
		Storage: model.UModelElement{
			Kind: "http_api",
			Spec: map[string]any{
				// Missing base_url and endpoint
			},
		},
	}

	_, err := renderer.Render(req)
	if err == nil {
		t.Error("expected error for missing base_url/endpoint, got nil")
	}
}

func TestParseSPLWhereToAPIFilters(t *testing.T) {
	tests := []struct {
		name     string
		query    string
		expected int
	}{
		{
			name:     "simple equality",
			query:    "platform = 'aliyun'",
			expected: 1,
		},
		{
			name:     "multiple conditions",
			query:    "platform = 'aliyun' and scenario = 'config_change'",
			expected: 2,
		},
		{
			name:     "empty query",
			query:    "",
			expected: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			filters, err := parseSPLWhereToAPIFilters(tt.query)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if len(filters) != tt.expected {
				t.Errorf("expected %d filters, got %d", tt.expected, len(filters))
			}
		})
	}
}

func TestBuildAPIHeaders(t *testing.T) {
	spec := map[string]any{
		"auth_type":  "bearer",
		"auth_token": "test-token-123",
	}

	headers := buildAPIHeaders(spec)

	if headers["Content-Type"] != "application/json" {
		t.Errorf("expected Content-Type 'application/json', got %v", headers["Content-Type"])
	}
	if headers["Authorization"] != "Bearer test-token-123" {
		t.Errorf("expected Authorization 'Bearer test-token-123', got %v", headers["Authorization"])
	}
}
