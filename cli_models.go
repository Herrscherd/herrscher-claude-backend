package claude

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/Herrscherd/herrscher-backend-kit/child"
	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
)

const (
	envClaudeCmd          = "CLAUDE_CMD"
	initializeRequestID   = "list-models"
	initializeRequest     = `{"type":"control_request","request_id":"` + initializeRequestID + `","request":{"subtype":"initialize"}}` + "\n"
	controlResponseType   = "control_response"
	controlSuccess        = "success"
	defaultModelAlias     = "default"
	settingsWithoutHooks  = `{"disableAllHooks":true}`
	controlFrameLineBreak = "\n"
	cliListingMaxBytes    = 4 << 20
)

var (
	errCLIModelsUnanswered = newCatalogError(i18n.English, keyModelsUnanswered, nil)
	errCLIListingTooLarge  = newCatalogError(i18n.English, keyModelsTooLarge, nil)
)

type controlFrame struct {
	Type     string          `json:"type"`
	Response controlResponse `json:"response"`
}

type controlResponse struct {
	Subtype   string          `json:"subtype"`
	RequestID string          `json:"request_id"`
	Response  json.RawMessage `json:"response"`
}

type initializeAnswer struct {
	Models []cliModel `json:"models"`
}

type cliModel struct {
	Value         string   `json:"value"`
	ResolvedModel string   `json:"resolvedModel"`
	DisplayName   string   `json:"displayName"`
	Overflow      bool     `json:"overflow"`
	Efforts       []string `json:"supportedEffortLevels"`
}

func listCLIModels(ctx context.Context, getenv func(string) string) ([]contracts.ModelSpec, error) {
	output, err := readCLI(ctx, getenv, initializeRequest,
		"-p", "--input-format", "stream-json", "--output-format", "stream-json", "--verbose",
		"--tools", "", "--strict-mcp-config", "--no-session-persistence",
		"--settings", settingsWithoutHooks,
	)
	if errors.Is(err, errCLIListingTooLarge) {
		return nil, err
	}
	if err != nil {
		return nil, fmt.Errorf("list models of the claude cli: %w", err)
	}
	answer, err := initializeAnswerIn(output)
	if err != nil {
		return nil, err
	}
	return specsFromCLI(answer.Models), nil
}

func isCLISignedOut(ctx context.Context, getenv func(string) string) (bool, error) {
	output, runErr := readCLI(ctx, getenv, "", "auth", "status")
	if errors.Is(runErr, errCLIListingTooLarge) {
		return false, runErr
	}
	if runErr != nil && len(bytes.TrimSpace(output)) == 0 {
		return false, fmt.Errorf("read the login of the claude cli: %w", runErr)
	}
	signedIn, err := loginStatus{}.SignedIn(output)
	if err != nil {
		return false, fmt.Errorf("read the login of the claude cli: %w", errors.Join(runErr, err))
	}
	return !signedIn, nil
}

func readCLI(ctx context.Context, getenv func(string) string, stdin string, args ...string) ([]byte, error) {
	binary := streamBase(strings.Fields(getenv(envClaudeCmd)))[0]
	run, err := child.Command{Argv: append([]string{binary}, args...), Env: probeEnv(getenv)}.Start(ctx, stdin, nil)
	if err != nil {
		return nil, err
	}
	defer run.Stop()
	output, readErr := child.Read(run, readCLIListing)
	waitErr := run.Wait()
	if errors.Is(readErr, errCLIListingTooLarge) {
		return nil, errCLIListingTooLarge
	}
	if err := errors.Join(child.IgnoreCut(readErr), waitErr); err != nil {
		return output, errors.Join(err, ctx.Err())
	}
	return output, nil
}

func readCLIListing(output io.Reader) ([]byte, error) {
	listing, err := io.ReadAll(io.LimitReader(output, cliListingMaxBytes+1))
	if len(listing) > cliListingMaxBytes {
		return nil, errCLIListingTooLarge
	}
	return listing, err
}

func initializeAnswerIn(output []byte) (initializeAnswer, error) {
	for line := range bytes.SplitSeq(output, []byte(controlFrameLineBreak)) {
		var frame controlFrame
		if json.Unmarshal(line, &frame) != nil || !frame.answersInitialize() {
			continue
		}
		var answer initializeAnswer
		if err := json.Unmarshal(frame.Response.Response, &answer); err != nil {
			return initializeAnswer{}, fmt.Errorf("decode the models of the claude cli: %w", err)
		}
		return answer, nil
	}
	return initializeAnswer{}, errCLIModelsUnanswered
}

func (f *controlFrame) answersInitialize() bool {
	return f.Type == controlResponseType && f.Response.RequestID == initializeRequestID && f.Response.Subtype == controlSuccess
}

func specsFromCLI(models []cliModel) []contracts.ModelSpec {
	defaultID := ""
	var named, unnamed []contracts.ModelSpec
	for index := range models {
		model := &models[index]
		spec := specFromCLI(model)
		if model.Value == defaultModelAlias {
			defaultID = spec.ID
			spec.Label = spec.ID
			unnamed = append(unnamed, spec)
			continue
		}
		named = append(named, spec)
	}
	specs := make([]contracts.ModelSpec, 0, len(models))
	seen := make(map[string]bool, len(models))
	ordered := slices.Concat(named, unnamed)
	for index := range ordered {
		spec := ordered[index]
		if spec.ID == "" || seen[spec.ID] {
			continue
		}
		seen[spec.ID] = true
		spec.Default = spec.ID == defaultID
		specs = append(specs, spec)
	}
	return specs
}

func specFromCLI(model *cliModel) contracts.ModelSpec {
	modelID := cmp.Or(model.ResolvedModel, model.Value)
	return withModelFacts(contracts.ModelSpec{
		ID:      modelID,
		Label:   model.DisplayName,
		Arg:     modelID,
		Efforts: model.Efforts,
		Route:   contracts.RouteNative,
		Hidden:  model.Overflow,
	}, modelID)
}
