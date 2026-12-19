package mcp

import (
	"cmp"
	"context"
	"slices"
	"unicode/utf8"

	"sublink/config"
	"sublink/models"
)

type profile struct {
	ID       int    `json:"id"`
	Username string `json:"username"`
	Nickname string `json:"nickname"`
}

type nicknameInput struct {
	Nickname string `json:"nickname" jsonschema:"The display name, up to 120 characters. An empty name clears it."`
}

type webActionInput struct {
	Action string `json:"action" jsonschema:"One of account_security, access_credentials, skill_download, backup_files, database_migration, ai_credentials, connector_credentials, airport_credentials, gateway_credentials, template_ai"`
}

type webAction struct {
	URL     string `json:"url"`
	Summary string `json:"summary"`
}

var profileActions = map[string]webAction{
	"account_security":      {URL: "/system/settings", Summary: "Sign in and open account security to manage your login details, MFA, or passkeys."},
	"access_credentials":    {URL: "/accesskey?tab=mcp", Summary: "Sign in and open External Access to manage access credentials."},
	"skill_download":        {URL: "/system/settings", Summary: "Sign in and use the Skill download in the page header."},
	"backup_files":          {URL: "/system/settings?tab=backup", Summary: "Sign in to configure backup destinations or download archives."},
	"database_migration":    {URL: "/system/settings?tab=databaseMigration", Summary: "Sign in to upload a migration file."},
	"ai_credentials":        {URL: "/system/settings?tab=ai", Summary: "Sign in to update the assistant's endpoint, credentials and request headers."},
	"connector_credentials": {URL: "/system/settings", Summary: "Sign in to manage Telegram, Cloudflare Tunnel and Sub-Store credentials."},
	"airport_credentials":   {URL: "/subscription/airports", Summary: "Sign in to add an airport or change its URL, headers and connection credentials."},
	"gateway_credentials":   {URL: "/system/proxy-gateway", Summary: "Sign in to create gateway accounts and manage their passwords."},
	"template_ai":           {URL: "/subscription/templates", Summary: "Sign in and open the template editor to run or review an AI editing session."},
}

func (s *Server) registerProfile() {
	addRead(s, "profiles_list", "List administrator account names and display names.", "profile",
		func(_ context.Context, state requestState, input pageInput) (pageResult[profile], error) {
			if err := input.normalize(); err != nil {
				return pageResult[profile]{}, err
			}
			users, err := state.user.All()
			if err != nil {
				return pageResult[profile]{}, err
			}
			slices.SortFunc(users, func(a, b models.User) int { return cmp.Compare(a.ID, b.ID) })
			items := make([]profile, 0, len(users))
			for _, user := range users {
				items = append(items, profile{user.ID, user.Username, user.Nickname})
			}
			return memoryPage(input, items), nil
		})
	addRead(s, "profile_get", "Read the current administrator's profile.", "profile",
		func(_ context.Context, state requestState, _ noArguments) (profile, error) {
			return profile{state.user.ID, state.user.Username, state.user.Nickname}, nil
		})
	addTool(s, "profile_update_nickname", "Update the current administrator's display name.", requirement{"profile", "write"}, toolEffects{idempotent: true},
		func(ctx context.Context, state requestState, input nicknameInput) (profile, error) {
			if utf8.RuneCountInString(input.Nickname) > 120 {
				return profile{}, errArgument
			}
			if err := state.user.UpdateNickname(ctx, input.Nickname); err != nil {
				return profile{}, err
			}
			return profile{state.user.ID, state.user.Username, input.Nickname}, nil
		})
	addRead(s, "web_action_open", "Get the sign-in protected page for an operation completed in the Web UI.", "profile",
		func(_ context.Context, state requestState, input webActionInput) (webAction, error) {
			action, ok := profileActions[input.Action]
			if !ok {
				return webAction{}, errArgument
			}
			action.URL = state.origin + config.GetWebBasePath() + action.URL
			return action, nil
		})
}
