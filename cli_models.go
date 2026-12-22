package claude

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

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

type cliListingBuffer struct {
	data     bytes.Buffer
	exceeded bool
	stop     context.CancelFunc
}

func (b *cliListingBuffer) Write(data []byte) (int, error) {
	if b.data.Len()+len(data) > cliListingMaxBytes {
		b.exceeded = true
		b.stop()
		return 0, errCLIListingTooLarge
	}
	return b.data.Write(data)
}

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
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	binary := streamBase(strings.Fields(getenv(envClaudeCmd)))[0]
	command := newGroupCommand(ctx, binary,
		"-p", "--input-format", "stream-json", "--output-format", "stream-json", "--verbose",
		"--tools", "", "--strict-mcp-config", "--no-session-persistence",
		"--settings", settingsWithoutHooks,
	)
	command.Env = probeEnv(getenv)
	command.Stdin = strings.NewReader(initializeRequest)
	out := cliListingBuffer{stop: stop}
	command.Stdout = &out
	err := runGroup(command)
	if out.exceeded {
		return nil, errCLIListingTooLarge
	}
	if err != nil {
		return nil, fmt.Errorf("list models of the claude cli: %w", errors.Join(err, ctx.Err()))
	}
	answer, err := initializeAnswerIn(out.data.Bytes())
	if err != nil {
		return nil, err
	}
	return specsFromCLI(answer.Models), nil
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
	for _, spec := range append(named, unnamed...) {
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
	return contracts.ModelSpec{
		ID:      modelID,
		Label:   model.DisplayName,
		Arg:     modelID,
		Efforts: model.Efforts,
		Route:   contracts.RouteNative,
		Hidden:  model.Overflow,
	}
}
