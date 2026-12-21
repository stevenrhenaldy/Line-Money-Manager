// Package richmenu links each user's chosen LINE rich menu (light or dark).
package richmenu

import (
	"context"
	"fmt"

	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/model"
)

// linkAPI is the part of the LINE Messaging API client used to link menus.
type linkAPI interface {
	LinkRichMenuIdToUser(userId string, richMenuId string) (struct{}, error)
}

// userUpdater saves user columns, such as the rich menu last linked.
type userUpdater interface {
	UpdateFields(ctx context.Context, lineUserID string, fields map[string]any) error
}

// Linker links each user's chosen LINE rich menu.
type Linker struct {
	api     linkAPI
	users   userUpdater
	lightID string
	darkID  string
}

// NewLinker builds a Linker. A nil api makes every call a no-op.
func NewLinker(api linkAPI, users userUpdater, lightID, darkID string) *Linker {
	return &Linker{api: api, users: users, lightID: lightID, darkID: darkID}
}

// Resolve returns "light" or "dark" for the user's choice and last reported app theme.
// Auto follows the app theme and uses light when no theme was reported.
func Resolve(choice, appTheme string) string {
	switch choice {
	case model.ChatMenuDark:
		return model.ChatMenuDark
	case model.ChatMenuAuto, "":
		if appTheme == model.ChatMenuDark {
			return model.ChatMenuDark
		}
		return model.ChatMenuLight
	default:
		return model.ChatMenuLight
	}
}

// MenuID returns the rich menu ID for a resolved theme ("" when none is configured).
// Dark falls back to the light menu when no dark menu ID is configured.
func (l *Linker) MenuID(theme string) string {
	if l == nil {
		return ""
	}
	if theme == model.ChatMenuDark && l.darkID != "" {
		return l.darkID
	}
	return l.lightID
}

// Apply links the user's menu unless it is already linked; force relinks anyway.
func (l *Linker) Apply(ctx context.Context, user *model.User, force bool) error {
	if l == nil || l.api == nil || user == nil {
		return nil
	}
	menuID := l.MenuID(Resolve(user.ChatMenuTheme, user.ChatMenuAppTheme))
	if menuID == "" {
		return nil
	}
	if !force && user.RichMenuID == menuID {
		return nil
	}

	if _, err := l.api.LinkRichMenuIdToUser(user.LineUserID, menuID); err != nil {
		return fmt.Errorf("link rich menu: %w", err)
	}
	user.RichMenuID = menuID
	if l.users == nil {
		return nil
	}
	if err := l.users.UpdateFields(ctx, user.LineUserID, map[string]any{"rich_menu_id": menuID}); err != nil {
		return fmt.Errorf("save linked rich menu: %w", err)
	}
	return nil
}
