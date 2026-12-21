package richmenu

import (
	"context"
	"errors"
	"testing"

	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/model"
)

type fakeAPI struct {
	linked []string
	err    error
}

func (f *fakeAPI) LinkRichMenuIdToUser(userID, richMenuID string) (struct{}, error) {
	f.linked = append(f.linked, userID+"->"+richMenuID)
	return struct{}{}, f.err
}

type fakeUsers struct {
	updates []map[string]any
	err     error
}

func (f *fakeUsers) UpdateFields(_ context.Context, _ string, fields map[string]any) error {
	f.updates = append(f.updates, fields)
	return f.err
}

const (
	lightID = "richmenu-light"
	darkID  = "richmenu-dark"
)

func TestResolve(t *testing.T) {
	tests := []struct {
		name      string
		choice    string
		appTheme  string
		wantTheme string
	}{
		{"auto without app theme", model.ChatMenuAuto, "", model.ChatMenuLight},
		{"auto with dark app theme", model.ChatMenuAuto, model.ChatMenuDark, model.ChatMenuDark},
		{"auto with light app theme", model.ChatMenuAuto, model.ChatMenuLight, model.ChatMenuLight},
		{"empty choice follows app", "", model.ChatMenuDark, model.ChatMenuDark},
		{"light ignores dark app theme", model.ChatMenuLight, model.ChatMenuDark, model.ChatMenuLight},
		{"dark ignores light app theme", model.ChatMenuDark, model.ChatMenuLight, model.ChatMenuDark},
		{"unknown choice is light", "sepia", model.ChatMenuDark, model.ChatMenuLight},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Resolve(tt.choice, tt.appTheme); got != tt.wantTheme {
				t.Fatalf("Resolve(%q, %q) = %q, want %q", tt.choice, tt.appTheme, got, tt.wantTheme)
			}
		})
	}
}

func TestMenuIDFallsBackToLightWhenDarkMissing(t *testing.T) {
	withDark := NewLinker(nil, nil, lightID, darkID)
	if got := withDark.MenuID(model.ChatMenuDark); got != darkID {
		t.Fatalf("dark menu ID = %q, want %q", got, darkID)
	}

	noDark := NewLinker(nil, nil, lightID, "")
	if got := noDark.MenuID(model.ChatMenuDark); got != lightID {
		t.Fatalf("dark fallback = %q, want %q", got, lightID)
	}

	var nilLinker *Linker
	if got := nilLinker.MenuID(model.ChatMenuLight); got != "" {
		t.Fatalf("nil linker menu ID = %q, want empty", got)
	}
}

func TestApply(t *testing.T) {
	ctx := context.Background()

	t.Run("links when menu differs and saves it", func(t *testing.T) {
		api, users := &fakeAPI{}, &fakeUsers{}
		u := &model.User{LineUserID: "U1", ChatMenuTheme: model.ChatMenuDark}
		if err := NewLinker(api, users, lightID, darkID).Apply(ctx, u, false); err != nil {
			t.Fatalf("Apply: %v", err)
		}
		if len(api.linked) != 1 || api.linked[0] != "U1->"+darkID {
			t.Fatalf("linked = %v", api.linked)
		}
		if u.RichMenuID != darkID {
			t.Fatalf("user RichMenuID = %q", u.RichMenuID)
		}
		if len(users.updates) != 1 || users.updates[0]["rich_menu_id"] != darkID {
			t.Fatalf("updates = %v", users.updates)
		}
	})

	t.Run("skips when already linked", func(t *testing.T) {
		api, users := &fakeAPI{}, &fakeUsers{}
		u := &model.User{LineUserID: "U1", ChatMenuTheme: model.ChatMenuLight, RichMenuID: lightID}
		if err := NewLinker(api, users, lightID, darkID).Apply(ctx, u, false); err != nil {
			t.Fatalf("Apply: %v", err)
		}
		if len(api.linked) != 0 || len(users.updates) != 0 {
			t.Fatalf("expected no calls, linked=%v updates=%v", api.linked, users.updates)
		}
	})

	t.Run("force relinks the same menu", func(t *testing.T) {
		api, users := &fakeAPI{}, &fakeUsers{}
		u := &model.User{LineUserID: "U1", ChatMenuTheme: model.ChatMenuLight, RichMenuID: lightID}
		if err := NewLinker(api, users, lightID, darkID).Apply(ctx, u, true); err != nil {
			t.Fatalf("Apply: %v", err)
		}
		if len(api.linked) != 1 || api.linked[0] != "U1->"+lightID {
			t.Fatalf("linked = %v", api.linked)
		}
	})

	t.Run("dark falls back to light ID when dark ID empty", func(t *testing.T) {
		api := &fakeAPI{}
		u := &model.User{LineUserID: "U1", ChatMenuTheme: model.ChatMenuDark}
		if err := NewLinker(api, nil, lightID, "").Apply(ctx, u, false); err != nil {
			t.Fatalf("Apply: %v", err)
		}
		if len(api.linked) != 1 || api.linked[0] != "U1->"+lightID {
			t.Fatalf("linked = %v", api.linked)
		}
	})

	t.Run("no-op without configured IDs", func(t *testing.T) {
		api := &fakeAPI{}
		u := &model.User{LineUserID: "U1"}
		if err := NewLinker(api, nil, "", "").Apply(ctx, u, false); err != nil {
			t.Fatalf("Apply: %v", err)
		}
		if len(api.linked) != 0 {
			t.Fatalf("expected no link call, got %v", api.linked)
		}
	})

	t.Run("nil linker and nil api are no-ops", func(t *testing.T) {
		u := &model.User{LineUserID: "U1"}
		var nilLinker *Linker
		if err := nilLinker.Apply(ctx, u, true); err != nil {
			t.Fatalf("nil linker: %v", err)
		}
		if err := NewLinker(nil, nil, lightID, darkID).Apply(ctx, u, true); err != nil {
			t.Fatalf("nil api: %v", err)
		}
	})

	t.Run("link error is returned and nothing saved", func(t *testing.T) {
		api := &fakeAPI{err: errors.New("line down")}
		users := &fakeUsers{}
		u := &model.User{LineUserID: "U1"}
		if err := NewLinker(api, users, lightID, darkID).Apply(ctx, u, false); err == nil {
			t.Fatal("expected error")
		}
		if u.RichMenuID != "" || len(users.updates) != 0 {
			t.Fatalf("state changed after failed link: id=%q updates=%v", u.RichMenuID, users.updates)
		}
	})
}
