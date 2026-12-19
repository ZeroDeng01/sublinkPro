package mcp

import (
	"context"
	"errors"
	"io/fs"
	"strings"

	"sublink/models"
	"sublink/services"

	"gorm.io/gorm"
)

const templateDirectory = "template"

type templateName struct {
	Name string `json:"name"`
}

type templateSummary struct {
	Name             string `json:"name"`
	Category         string `json:"category"`
	HasRuleSource    bool   `json:"hasRuleSource"`
	UsesProxy        bool   `json:"usesProxy"`
	EnableIncludeAll bool   `json:"enableIncludeAll"`
}

type templateDetail struct {
	templateSummary
	Content string `json:"content"`
}

type templateInput struct {
	templateName
	Create   bool   `json:"create" jsonschema:"Set true to create a file or false to replace an existing file"`
	Category string `json:"category"`
	Content  string `json:"content"`
}

type templatePresets struct {
	Items []services.ACL4SSRPreset `json:"items"`
}

type inlineTemplateConversion struct {
	ACL        string `json:"acl" jsonschema:"ACL text containing inline rules and group declarations"`
	Category   string `json:"category" jsonschema:"Either clash or surge"`
	Template   string `json:"template,omitempty"`
	IncludeAll bool   `json:"enableIncludeAll,omitempty"`
}

func (s *Server) registerTemplates() {
	const module = "templates"
	addRead(s, "templates_convert_inline", "Convert supplied inline ACL rules and groups into Clash or Surge template text.", module,
		func(_ context.Context, _ requestState, input inlineTemplateConversion) (textResult, error) {
			if len(input.ACL)+len(input.Template) > messageLimit/2 {
				return textResult{}, errArgument
			}
			content, err := services.ConvertInlineTemplateRules(input.ACL, input.Category, input.Template, input.IncludeAll)
			if errors.Is(err, services.ErrInvalidInlineTemplateRules) {
				err = errArgument
			}
			return textResult{Text: content}, err
		})
	addRead(s, "templates_list", "List installed templates without downloading their contents.", module, listTemplates)
	addRead(s, "templates_get", "Read a template's saved content and rule configuration summary.", module,
		func(_ context.Context, _ requestState, input templateName) (templateDetail, error) {
			text, err := services.ReadTemplateFile(templateDirectory, input.Name, messageLimit/2)
			if err != nil {
				return templateDetail{}, templateError(err)
			}
			summary, err := summarizeTemplate(input.Name)
			return templateDetail{templateSummary: summary, Content: text}, err
		})
	addRead(s, "templates_usage", "List the subscriptions which reference a template.", module,
		func(_ context.Context, _ requestState, input templateName) (namesResult, error) {
			if _, err := services.TemplateFilePath(templateDirectory, input.Name); err != nil {
				return namesResult{}, templateError(err)
			}
			items, err := services.GetTemplateUsageSubscriptions(input.Name)
			return namesResult{Items: items}, err
		})
	addRead(s, "templates_rule_presets", "List the built-in ACL4SSR rule source choices.", module,
		func(context.Context, requestState, noArguments) (templatePresets, error) {
			return templatePresets{Items: services.ACL4SSRPresets()}, nil
		})
	addTool(s, "templates_save", "Create a template or replace an existing template's content while retaining saved rule connection settings.", requirement{module, "write"}, toolEffects{destructive: true},
		func(_ context.Context, _ requestState, input templateInput) (templateSummary, error) {
			category := input.Category
			if (category != "clash" && category != "surge") ||
				strings.TrimSpace(input.Content) == "" || len(input.Content) > messageLimit/2 ||
				!services.ValidateTemplateCandidate(services.TemplateValidationInput{Category: category, CandidateText: input.Content}).Valid {
				return templateSummary{}, errArgument
			}
			oldName := input.Name
			if input.Create {
				oldName = ""
			}
			if err := services.SaveTemplateFile(templateDirectory, oldName, input.Name, input.Content, category, nil); err != nil {
				return templateSummary{}, templateError(err)
			}
			return summarizeTemplate(input.Name)
		})
	addTool(s, "templates_delete", "Delete a template that is not used by any subscription.", requirement{module, "write"}, toolEffects{destructive: true},
		func(_ context.Context, _ requestState, input templateName) (changeResult, error) {
			err := services.DeleteTemplateFile(templateDirectory, input.Name, true)
			return changeResult{OK: err == nil}, templateError(err)
		})
}

func listTemplates(_ context.Context, _ requestState, input pageInput) (pageResult[templateSummary], error) {
	if err := input.normalize(); err != nil {
		return pageResult[templateSummary]{}, err
	}
	names, err := services.ListTemplateFiles(templateDirectory)
	if err != nil {
		return pageResult[templateSummary]{}, err
	}
	selected := memoryPage(input, names)
	items := make([]templateSummary, 0, len(selected.Items))
	for _, name := range selected.Items {
		item, err := summarizeTemplate(name)
		if err != nil {
			return pageResult[templateSummary]{}, err
		}
		items = append(items, item)
	}
	return pageResult[templateSummary]{Items: items, Total: selected.Total, Page: selected.Page, PageSize: selected.PageSize}, nil
}

func summarizeTemplate(name string) (templateSummary, error) {
	category := models.InferTemplateCategory(name)
	meta := models.Template{}
	err := meta.FindByName(name)
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return templateSummary{}, err
	}
	if meta.Category == "clash" || meta.Category == "surge" {
		category = meta.Category
	}
	return templateSummary{name, category, meta.RuleSource != "", meta.UseProxy, meta.EnableIncludeAll}, nil
}

func templateError(err error) error {
	switch {
	case errors.Is(err, services.ErrInvalidTemplateName):
		return errArgument
	case errors.Is(err, services.ErrTemplateExists), errors.Is(err, services.ErrTemplateInUse):
		return errConflict
	case errors.Is(err, fs.ErrNotExist):
		return gorm.ErrRecordNotFound
	default:
		return err
	}
}
