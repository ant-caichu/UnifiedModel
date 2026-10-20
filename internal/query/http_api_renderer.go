package query

import (
	"fmt"
	"strings"

	"github.com/alibaba/UnifiedModel/internal/query/planrender"
	apperrors "github.com/alibaba/UnifiedModel/pkg/errors"
)

// httpAPIRenderer renders HTTP API query requests for event backends.
// It generates a structured request with URL, method, headers, and body
// that the caller will execute against the API.
type httpAPIRenderer struct{}

func (httpAPIRenderer) Family() string { return "http-api" }

func (httpAPIRenderer) SupportsMethod(m planrender.Method) bool {
	return m == planrender.MethodGetEvents
}

func (httpAPIRenderer) Render(req planrender.Request) (map[string]any, error) {
	// 1. Extract API configuration from storage spec
	baseURL := stringValue(req.Storage.Spec["base_url"])
	endpoint := stringValue(req.Storage.Spec["endpoint"])
	method := firstNonEmpty(stringValue(req.Storage.Spec["method"]), "GET")
	authType := stringValue(req.Storage.Spec["auth_type"]) // "bearer", "api_key", "basic"

	if baseURL == "" || endpoint == "" {
		return nil, apperrors.WithDetails(
			apperrors.CodeQueryPlanError,
			"http-api renderer requires base_url and endpoint in storage spec",
			map[string]string{
				"storage_kind": req.Storage.Kind,
				"storage_name": req.Storage.Name,
			},
		)
	}

	// 2. Build query parameters
	queryParams := map[string]any{}

	// Entity ID mapping
	if len(req.EntityIDs) > 0 {
		// Try "id" first (common in data_links), then "entity_id" (from entity_fields)
		entityField := resolveEntityField(req.DataLinkMapping, "id", "")
		if entityField == "" {
			entityField = resolveEntityField(req.DataLinkMapping, "entity_id", "__entity_id__")
		}
		storageField := mapStorageField(req.StorageLinkMapping, entityField)
		if storageField == "" {
			storageField = entityField
		}
		queryParams[storageField] = req.EntityIDs
	}

	// Time range
	if req.StartTime != "" {
		timeField := firstNonEmpty(
			stringValue(req.DataSet.Spec["start_time_field"]),
			stringValue(req.DataSet.Spec["time_field"]),
			"start_time",
		)
		storageTimeField := mapStorageField(req.StorageLinkMapping, timeField)
		if storageTimeField == "" {
			storageTimeField = timeField
		}
		queryParams["start_time"] = req.StartTime
		queryParams["time_field"] = storageTimeField
	}
	if req.EndTime != "" {
		timeField := firstNonEmpty(
			stringValue(req.DataSet.Spec["end_time_field"]),
			stringValue(req.DataSet.Spec["time_field"]),
			"end_time",
		)
		storageTimeField := mapStorageField(req.StorageLinkMapping, timeField)
		if storageTimeField == "" {
			storageTimeField = timeField
		}
		queryParams["end_time"] = req.EndTime
		if _, exists := queryParams["time_field"]; !exists {
			queryParams["time_field"] = storageTimeField
		}
	}

	// Parse SPL where syntax into API filters
	if req.MethodQuery != "" {
		filters, err := parseSPLWhereToAPIFilters(req.MethodQuery)
		if err != nil {
			return nil, err
		}
		// Apply storage field mapping to filters
		for i, filter := range filters {
			if field, ok := filter["field"].(string); ok {
				storageField := mapStorageField(req.StorageLinkMapping, field)
				if storageField != "" {
					filters[i]["field"] = storageField
				}
			}
		}
		queryParams["filters"] = filters
	}

	// Entity query (text search)
	if req.EntityQuery != "" {
		queryParams["entity_query"] = req.EntityQuery
	}

	// Data filter from data_link
	if req.DataFilter != "" {
		queryParams["data_filter"] = req.DataFilter
	}

	// Limit
	if req.Limit > 0 {
		defaultLimit := intValue(req.Storage.Spec["default_limit"])
		maxLimit := intValue(req.Storage.Spec["max_limit"])
		effectiveLimit := req.Limit
		if maxLimit > 0 && effectiveLimit > maxLimit {
			effectiveLimit = maxLimit
		}
		if defaultLimit > 0 && effectiveLimit > defaultLimit {
			effectiveLimit = defaultLimit
		}
		queryParams["limit"] = effectiveLimit
	}

	// 3. Build complete API request
	fullURL := fmt.Sprintf("%s%s", strings.TrimRight(baseURL, "/"), endpoint)

	out := map[string]any{
		"api_type":     "http",
		"method":       method,
		"url":          fullURL,
		"query_params": queryParams,
		"auth_type":    authType,
		"headers":      buildAPIHeaders(req.Storage.Spec),
	}

	// Add body for POST/PUT requests
	if method != "GET" && method != "DELETE" {
		out["body"] = queryParams
	}

	return out, nil
}

// parseSPLWhereToAPIFilters parses SPL where syntax into API filter structures.
// Example: "platform = 'aliyun' and scenario = 'config_change'"
// Converts to: [{"field": "platform", "op": "eq", "value": "aliyun"}, ...]
func parseSPLWhereToAPIFilters(query string) ([]map[string]any, error) {
	// Simple SPL where parser for basic equality and IN operators
	// This is a simplified implementation; can be enhanced later
	filters := []map[string]any{}

	// Split by "and" (case-insensitive)
	parts := splitByAnd(query)
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}

		// Parse simple equality: field = 'value' or field = "value"
		if strings.Contains(part, "=") && !strings.Contains(part, "in") {
			eqParts := strings.SplitN(part, "=", 2)
			if len(eqParts) == 2 {
				field := strings.TrimSpace(eqParts[0])
				value := strings.TrimSpace(eqParts[1])
				// Remove quotes
				value = strings.Trim(value, "'\"")
				filters = append(filters, map[string]any{
					"field": field,
					"op":    "eq",
					"value": value,
				})
			}
		} else if strings.Contains(strings.ToLower(part), " in ") {
			// Parse IN operator: field in ['value1', 'value2']
			inParts := strings.SplitN(strings.ToLower(part), " in ", 2)
			if len(inParts) == 2 {
				field := strings.TrimSpace(strings.Split(part, " in ")[0])
				valuesStr := strings.TrimSpace(inParts[1])
				// Parse array: ['value1', 'value2']
				values := parseArrayValues(valuesStr)
				filters = append(filters, map[string]any{
					"field":  field,
					"op":     "in",
					"values": values,
				})
			}
		}
	}

	return filters, nil
}

// splitByAnd splits a query string by "and" (case-insensitive)
func splitByAnd(query string) []string {
	// Simple split by " and " (case-insensitive)
	lower := strings.ToLower(query)
	parts := []string{}
	start := 0
	for i := 0; i < len(lower)-4; i++ {
		if lower[i:i+5] == " and " {
			parts = append(parts, query[start:i])
			start = i + 5
		}
	}
	parts = append(parts, query[start:])
	return parts
}

// parseArrayValues parses array values from string like "['value1', 'value2']"
func parseArrayValues(s string) []string {
	// Remove brackets
	s = strings.Trim(s, "[]")
	// Split by comma
	parts := strings.Split(s, ",")
	values := []string{}
	for _, part := range parts {
		part = strings.TrimSpace(part)
		// Remove quotes
		part = strings.Trim(part, "'\"")
		if part != "" {
			values = append(values, part)
		}
	}
	return values
}

// buildAPIHeaders builds HTTP headers from storage spec
func buildAPIHeaders(spec map[string]any) map[string]string {
	headers := map[string]string{
		"Content-Type": "application/json",
		"Accept":       "application/json",
	}

	// Add authentication headers
	authType := stringValue(spec["auth_type"])
	switch authType {
	case "bearer":
		if token := stringValue(spec["auth_token"]); token != "" {
			// Support environment variable substitution
			if strings.HasPrefix(token, "${") && strings.HasSuffix(token, "}") {
				// Leave as placeholder for caller to substitute
				headers["Authorization"] = "Bearer " + token
			} else {
				headers["Authorization"] = "Bearer " + token
			}
		}
	case "api_key":
		if apiKey := stringValue(spec["api_key"]); apiKey != "" {
			headerName := firstNonEmpty(stringValue(spec["api_key_header"]), "X-API-Key")
			headers[headerName] = apiKey
		}
	case "basic":
		username := stringValue(spec["auth_username"])
		password := stringValue(spec["auth_password"])
		if username != "" && password != "" {
			// Basic auth is typically base64 encoded, but we leave it for the caller
			headers["Authorization"] = "Basic " + username + ":" + password
		}
	}

	// Add custom headers if specified
	if customHeaders, ok := spec["headers"].(map[string]any); ok {
		for k, v := range customHeaders {
			if strVal, ok := v.(string); ok {
				headers[k] = strVal
			}
		}
	}

	return headers
}

// Helper functions for field mapping

func resolveEntityField(dataLinkMapping map[string]any, key, defaultValue string) string {
	if val, ok := dataLinkMapping[key]; ok {
		if strVal, ok := val.(string); ok && strVal != "" {
			return strVal
		}
	}
	return defaultValue
}

func mapStorageField(storageLinkMapping map[string]any, field string) string {
	if val, ok := storageLinkMapping[field]; ok {
		if strVal, ok := val.(string); ok && strVal != "" {
			return strVal
		}
	}
	return ""
}
