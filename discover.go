package claude

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/plugin"
)

const (
	anthropicVersion   = "2026-10-21"
	apiVersionHeader   = "Anthropic-Version"
	modelsPageLimit    = "1000"
	modelsMaxPages     = 20
	modelsMaxBodyBytes = 4 << 20
	modelsLifecycle    = "active"
	nativeModelType    = "model"
	claudeIDPrefix     = "claude-"
	gatewayIDPrefix    = "gw-"

	effortSupportedField = "supported"
)

const anthropicAPIBaseURL = "https://api.anthropic.com"

var (
	errModelsStatus     = newCatalogError(i18n.English, keyModelsRefused, nil)
	errModelsPagination = newCatalogError(i18n.English, keyModelsPagination, nil)
	errModelsTooMany    = newCatalogError(i18n.English, keyModelsTooMany, nil)
	errModelsRedirect   = newCatalogError(i18n.English, keyModelsRedirect, nil)
)

type modelsPage struct {
	Data    []apiModel `json:"data"`
	HasMore bool       `json:"has_more"`
	LastID  string     `json:"last_id"`
}

type apiModel struct {
	ID           string          `json:"id"`
	DisplayName  string          `json:"display_name"`
	Type         string          `json:"type"`
	Lifecycle    string          `json:"lifecycle"`
	MaxInput     int             `json:"max_input_tokens"`
	Capabilities apiCapabilities `json:"capabilities"`
}

type apiCapabilities struct {
	Effort apiEffort `json:"effort"`
}

type apiEffort struct {
	Supported bool
	Levels    []string
}

type effortLevel struct {
	Supported bool `json:"supported"`
}

func (e *apiEffort) UnmarshalJSON(data []byte) error {
	*e = apiEffort{}
	decoder := json.NewDecoder(bytes.NewReader(data))
	opening, err := decoder.Token()
	if err != nil {
		return fmt.Errorf("decode effort: %w", err)
	}
	if opening != json.Delim('{') {
		return nil
	}
	for decoder.More() {
		if err := e.readField(decoder); err != nil {
			return fmt.Errorf("decode effort: %w", err)
		}
	}
	return nil
}

func (e *apiEffort) readField(decoder *json.Decoder) error {
	name, err := decoder.Token()
	if err != nil {
		return err
	}
	var value json.RawMessage
	if err := decoder.Decode(&value); err != nil {
		return err
	}
	if name == effortSupportedField {
		return json.Unmarshal(value, &e.Supported)
	}
	var level effortLevel
	if text, ok := name.(string); ok && json.Unmarshal(value, &level) == nil && level.Supported {
		e.Levels = append(e.Levels, text)
	}
	return nil
}

func discover(ctx context.Context, access plugin.DiscoveryAccess) ([]contracts.ModelSpec, error) {
	return discoverFrom(ctx, access, newModelsClient(), anthropicAPIBaseURL)
}

func newModelsClient() *http.Client {
	return &http.Client{CheckRedirect: keepKeyOnSameHostHTTPS}
}

func keepKeyOnSameHostHTTPS(next *http.Request, via []*http.Request) error {
	origin := via[0].URL
	if origin.Scheme != "https" || next.URL.Scheme != "https" || !strings.EqualFold(next.URL.Host, origin.Host) {
		return errModelsRedirect
	}
	return nil
}

func discoverFrom(ctx context.Context, access plugin.DiscoveryAccess, client *http.Client, nativeBaseURL string) ([]contracts.ModelSpec, error) {
	var specs []contracts.ModelSpec
	if access.Gateway.BaseURL() != "" && access.Gateway.Token() != "" {
		gateway, err := listModels(ctx, client, access.Gateway.BaseURL(), access.Gateway.Token(), contracts.RouteGateway)
		if err != nil {
			return nil, err
		}
		specs = append(specs, gateway...)
	}
	if !access.Policy.Allows(contracts.RouteNative) {
		return specs, nil
	}
	native, err := listNativeModels(ctx, access.Getenv, client, nativeBaseURL)
	if errors.Is(err, plugin.ErrSignedOut) && len(specs) > 0 {
		return specs, nil
	}
	if err != nil {
		return nil, err
	}
	return append(specs, native...), nil
}

func listNativeModels(ctx context.Context, getenv func(string) string, client *http.Client, baseURL string) ([]contracts.ModelSpec, error) {
	if key := strings.TrimSpace(getenv(envAnthropicKey)); key != "" {
		return listModels(ctx, client, baseURL, key, contracts.RouteNative)
	}
	signedOut, err := isCLISignedOut(ctx, getenv)
	if err != nil {
		return nil, err
	}
	if signedOut {
		return nil, plugin.ErrSignedOut
	}
	return listCLIModels(ctx, getenv)
}

func listModels(ctx context.Context, client *http.Client, baseURL, key string, route contracts.Route) ([]contracts.ModelSpec, error) {
	var specs []contracts.ModelSpec
	seen := make(map[string]bool)
	afterID := ""
	for page := 0; ; page++ {
		if page == modelsMaxPages {
			return nil, errModelsTooMany
		}
		body, err := fetchModelsPage(ctx, client, baseURL, key, afterID)
		if err != nil {
			return nil, err
		}
		for _, model := range body.Data {
			spec, ok := specFromAPI(model, route)
			if !ok || seen[spec.ID] {
				continue
			}
			seen[spec.ID] = true
			specs = append(specs, spec)
		}
		if !body.HasMore {
			return specs, nil
		}
		if body.LastID == "" {
			return nil, errModelsPagination
		}
		afterID = body.LastID
	}
}

func fetchModelsPage(ctx context.Context, client *http.Client, baseURL, key, afterID string) (modelsPage, error) {
	query := url.Values{}
	query.Set("limit", modelsPageLimit)
	query.Set("lifecycle", modelsLifecycle)
	if afterID != "" {
		query.Set("after_id", afterID)
	}
	endpoint := strings.TrimSuffix(baseURL, "/") + "/v1/models?" + query.Encode()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, http.NoBody)
	if err != nil {
		return modelsPage{}, fmt.Errorf("build models request: %w", err)
	}
	request.Header.Set("X-Api-Key", key)
	request.Header.Set(apiVersionHeader, anthropicVersion)
	response, err := client.Do(request)
	if err != nil {
		return modelsPage{}, fmt.Errorf("list models: %w", err)
	}
	return readModelsResponse(response)
}

func readModelsResponse(response *http.Response) (modelsPage, error) {
	body, readErr := decodeModelsPage(response)
	if closeErr := response.Body.Close(); closeErr != nil && readErr == nil {
		return modelsPage{}, fmt.Errorf("close models response: %w", closeErr)
	}
	return body, readErr
}

func decodeModelsPage(response *http.Response) (modelsPage, error) {
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return modelsPage{}, fmt.Errorf("%w: %s", errModelsStatus, response.Status)
	}
	var body modelsPage
	if err := json.NewDecoder(io.LimitReader(response.Body, modelsMaxBodyBytes)).Decode(&body); err != nil {
		return modelsPage{}, fmt.Errorf("decode models page: %w", err)
	}
	return body, nil
}

func specFromAPI(model apiModel, route contracts.Route) (contracts.ModelSpec, bool) {
	if model.Type != nativeModelType || model.ID == "" {
		return contracts.ModelSpec{}, false
	}
	if route == contracts.RouteNative && !strings.HasPrefix(model.ID, claudeIDPrefix) {
		return contracts.ModelSpec{}, false
	}
	if model.Lifecycle != "" && model.Lifecycle != modelsLifecycle {
		return contracts.ModelSpec{}, false
	}
	spec := contracts.ModelSpec{
		ID:            model.ID,
		Label:         model.DisplayName,
		Arg:           model.ID,
		Efforts:       efforts(model.Capabilities.Effort),
		ContextWindow: model.MaxInput,
		Route:         route,
	}
	if route == contracts.RouteGateway {
		spec.ID = gatewayIDPrefix + model.ID
	}
	return withModelFacts(spec, model.ID), true
}

func efforts(effort apiEffort) []string {
	if !effort.Supported {
		return nil
	}
	return effort.Levels
}
