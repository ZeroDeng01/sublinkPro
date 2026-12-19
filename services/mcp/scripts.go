package mcp

import (
	"context"
	"strings"

	"sublink/models"
)

type scriptSummary struct {
	ID      int    `json:"id"`
	Name    string `json:"name"`
	Version string `json:"version"`
}

type scriptInput struct {
	ID      int    `json:"id,omitempty" jsonschema:"Omit to create a script"`
	Name    string `json:"name"`
	Version string `json:"version,omitempty"`
	Content string `json:"content"`
}

func (s *Server) registerScripts() {
	const module = "scripts"
	addRead(s, "scripts_list", "List installed subscription scripts and their versions.", module,
		func(_ context.Context, _ requestState, input pageInput) (pageResult[scriptSummary], error) {
			if err := input.normalize(); err != nil {
				return pageResult[scriptSummary]{}, err
			}
			rows, total, err := (&models.Script{}).ListPaginated(input.Page, input.PageSize)
			items := make([]scriptSummary, 0, len(rows))
			for _, row := range rows {
				items = append(items, scriptSummary{row.ID, row.Name, row.Version})
			}
			return pageResult[scriptSummary]{Items: items, Total: total, Page: input.Page, PageSize: input.PageSize}, err
		})
	addRead(s, "scripts_get", "Read the source of an installed subscription script.", module,
		func(_ context.Context, _ requestState, input resourceID) (models.Script, error) {
			if input.ID <= 0 {
				return models.Script{}, errArgument
			}
			script, err := models.GetScriptByID(input.ID)
			if err != nil {
				return models.Script{}, err
			}
			return *script, nil
		})
	addRead(s, "scripts_usage", "List subscriptions using a script.", module,
		func(_ context.Context, _ requestState, input resourceID) (namesResult, error) {
			if input.ID <= 0 {
				return namesResult{}, errArgument
			}
			items, err := models.GetScriptUsageSubscriptions(input.ID)
			return namesResult{Items: items}, err
		})
	addTool(s, "scripts_save", "Create or replace a saved subscription transformation script.", requirement{module, "write"}, toolEffects{destructive: true},
		func(_ context.Context, _ requestState, input scriptInput) (scriptSummary, error) {
			if input.ID < 0 || strings.TrimSpace(input.Name) == "" || len(input.Name) > 191 ||
				len(input.Version) > 128 || strings.TrimSpace(input.Content) == "" || len(input.Content) > messageLimit/2 {
				return scriptSummary{}, errArgument
			}
			if input.Version == "" {
				input.Version = "0.0.0"
			}
			script := models.Script{ID: input.ID, Name: input.Name, Version: input.Version, Content: input.Content}
			if script.CheckNameVersion() {
				return scriptSummary{}, errConflict
			}
			if script.ID == 0 {
				err := script.Add()
				return scriptSummary{script.ID, script.Name, script.Version}, err
			}
			if _, err := models.GetScriptByID(script.ID); err != nil {
				return scriptSummary{}, err
			}
			err := script.Update()
			return scriptSummary{script.ID, script.Name, script.Version}, err
		})
	addTool(s, "scripts_delete", "Delete a script that is not assigned to a subscription.", requirement{module, "write"}, toolEffects{destructive: true, idempotent: true},
		func(_ context.Context, _ requestState, input resourceID) (changeResult, error) {
			if input.ID <= 0 {
				return changeResult{}, errArgument
			}
			usedBy, err := models.GetScriptUsageSubscriptions(input.ID)
			if err != nil {
				return changeResult{}, err
			}
			if len(usedBy) != 0 {
				return changeResult{}, errConflict
			}
			err = (&models.Script{ID: input.ID}).Del()
			return changeResult{OK: err == nil}, err
		})
}
