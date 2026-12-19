package mcp

import (
	"context"
	"encoding/json"
	"slices"
	"sort"
	"strings"

	"sublink/models"
	"sublink/services"
)

type tagName struct {
	Name string `json:"name"`
}

type tagInput struct {
	tagName
	GroupName   string `json:"groupName,omitempty"`
	Color       string `json:"color,omitempty"`
	Description string `json:"description,omitempty"`
}

type tagRuleInput struct {
	ID          int                  `json:"id,omitempty" jsonschema:"Omit to create a rule"`
	TagName     string               `json:"tagName"`
	Name        string               `json:"name"`
	Enabled     bool                 `json:"enabled"`
	TriggerType string               `json:"triggerType" jsonschema:"subscription_update or speed_test"`
	Conditions  models.TagConditions `json:"conditions"`
}

type nodeTagsInput struct {
	resourceIDs
	Operation string   `json:"operation" jsonschema:"add, remove, or replace"`
	Tags      []string `json:"tags"`
}

type namesResult struct {
	Items []string `json:"items"`
}

func (s *Server) registerTags() {
	const module = "tags"
	addRead(s, "tags_list", "List configured tags.", module,
		func(_ context.Context, _ requestState, input pageInput) (pageResult[models.Tag], error) {
			if err := input.normalize(); err != nil {
				return pageResult[models.Tag]{}, err
			}
			items, err := (&models.Tag{}).List()
			return memoryPage(input, items), err
		})
	addRead(s, "tags_groups", "List tag groups.", module,
		func(context.Context, requestState, noArguments) (namesResult, error) {
			return namesResult{Items: models.GetExistingGroups()}, nil
		})
	addTool(s, "tags_create", "Create a tag with an optional exclusive group.", requirement{module, "write"}, toolEffects{}, createTag)
	addTool(s, "tags_update", "Update the group, color and description of an existing tag.", requirement{module, "write"}, toolEffects{idempotent: true}, updateTag)
	addTool(s, "tags_delete", "Delete a tag and remove its rules and node assignments.", requirement{module, "write"}, toolEffects{destructive: true},
		func(_ context.Context, _ requestState, input tagName) (changeResult, error) {
			var tag models.Tag
			if err := tag.GetByName(input.Name); err != nil {
				return changeResult{}, err
			}
			err := tag.Delete()
			return changeResult{OK: err == nil}, err
		})
	addRead(s, "tag_rules_list", "List automatic tag rules.", module,
		func(_ context.Context, _ requestState, input pageInput) (pageResult[models.TagRule], error) {
			if err := input.normalize(); err != nil {
				return pageResult[models.TagRule]{}, err
			}
			items, err := (&models.TagRule{}).List()
			sort.Slice(items, func(i, j int) bool { return items[i].ID < items[j].ID })
			return memoryPage(input, items), err
		})
	addTool(s, "tag_rules_save", "Create or replace an automatic tag rule.", requirement{module, "write"}, toolEffects{destructive: true}, saveTagRule)
	addTool(s, "tag_rules_delete", "Delete an automatic tag rule.", requirement{module, "write"}, toolEffects{destructive: true, idempotent: true},
		func(_ context.Context, _ requestState, input resourceID) (changeResult, error) {
			if input.ID <= 0 {
				return changeResult{}, errArgument
			}
			err := (&models.TagRule{ID: input.ID}).Delete()
			return changeResult{OK: err == nil}, err
		})
	addTool(s, "tag_rules_run", "Apply a saved tag rule to existing nodes in a background task.", requirement{module, "write"}, toolEffects{destructive: true},
		func(_ context.Context, state requestState, input resourceID) (taskIDResult, error) {
			if input.ID <= 0 {
				return taskIDResult{}, errArgument
			}
			id, err := services.StartMCPTagRule(input.ID, state.id)
			return taskIDResult{TaskID: id}, err
		})
	addRead(s, "node_tags_get", "Read a node's current tag assignments.", module,
		func(_ context.Context, _ requestState, input nodeID) (namesResult, error) {
			if input.ID <= 0 {
				return namesResult{}, errArgument
			}
			node := models.Node{ID: input.ID}
			if err := node.GetByID(); err != nil {
				return namesResult{}, err
			}
			return namesResult{Items: node.GetTagNames()}, nil
		})
	addTool(s, "node_tags_update", "Add one tag, remove tags, or replace all tags on the selected nodes.", requirement{module, "write"}, toolEffects{destructive: true, idempotent: true},
		changeNodeTags)
}

func (t tagInput) valid() bool {
	return strings.TrimSpace(t.Name) != "" && t.Name == strings.TrimSpace(t.Name) &&
		len(t.Name) <= 100 && !strings.Contains(t.Name, ",") && len(t.GroupName) <= 100 &&
		len(t.Color) <= 32 && len(t.Description) <= 4096
}

func createTag(_ context.Context, _ requestState, input tagInput) (models.Tag, error) {
	if !input.valid() {
		return models.Tag{}, errArgument
	}
	if models.TagExists(input.Name) {
		return models.Tag{}, errConflict
	}
	tag := models.Tag{Name: input.Name, GroupName: input.GroupName, Color: input.Color, Description: input.Description}
	err := tag.Add()
	return tag, err
}

func updateTag(_ context.Context, _ requestState, input tagInput) (models.Tag, error) {
	if !input.valid() {
		return models.Tag{}, errArgument
	}
	var tag models.Tag
	if err := tag.GetByName(input.Name); err != nil {
		return tag, err
	}
	tag.GroupName, tag.Color, tag.Description = input.GroupName, input.Color, input.Description
	err := tag.Update()
	return tag, err
}

func saveTagRule(_ context.Context, _ requestState, input tagRuleInput) (models.TagRule, error) {
	var rule models.TagRule
	if input.ID < 0 || strings.TrimSpace(input.Name) == "" || len(input.Name) > 191 ||
		!slices.Contains([]string{"subscription_update", "speed_test"}, input.TriggerType) ||
		!models.TagExists(input.TagName) || len(input.Conditions.Conditions) == 0 || len(input.Conditions.Conditions) > 64 {
		return rule, errArgument
	}
	encoded, err := json.Marshal(input.Conditions)
	if err != nil {
		return rule, err
	}
	if input.ID != 0 {
		if err := rule.GetByID(input.ID); err != nil {
			return rule, err
		}
	}
	rule.Name, rule.TagName, rule.Enabled = input.Name, input.TagName, input.Enabled
	rule.TriggerType, rule.Conditions = input.TriggerType, string(encoded)
	if rule.ID != 0 {
		err := rule.Update()
		return rule, err
	}
	// Use the requested enabled value on insert despite the model's database default.
	err = rule.CreateWithEnabled(input.Enabled)
	return rule, err
}

func changeNodeTags(_ context.Context, _ requestState, input nodeTagsInput) (changeResult, error) {
	if !validIDs(input.IDs) || len(input.Tags) > 100 ||
		slices.ContainsFunc(input.Tags, func(tag string) bool { return !models.TagExists(tag) }) {
		return changeResult{}, errArgument
	}
	var err error
	switch input.Operation {
	case "add":
		if len(input.Tags) != 1 {
			return changeResult{}, errArgument
		}
		err = models.BatchAddTagToNodes(input.IDs, input.Tags[0])
	case "remove":
		if len(input.Tags) == 0 {
			return changeResult{}, errArgument
		}
		err = models.BatchRemoveTagsFromNodes(input.IDs, input.Tags)
	case "replace":
		err = models.BatchSetTagsForNodes(input.IDs, input.Tags)
	default:
		return changeResult{}, errArgument
	}
	return changeResult{OK: err == nil}, err
}
