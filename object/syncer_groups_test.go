// Copyright 2021 The Casdoor Authors. All Rights Reserved.
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//      http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package object

import (
	"fmt"
	"slices"
	"testing"

	"github.com/casbin/casbin/v2"
	casbinmodel "github.com/casbin/casbin/v2/model"
	"github.com/casdoor/casdoor/util"
	"github.com/xorm-io/xorm"
)

func TestCalculateHashIncludesSyncedGroups(t *testing.T) {
	for _, syncerType := range []string{"DingTalk", "WeCom", "Google Workspace"} {
		t.Run(syncerType, func(t *testing.T) {
			syncer := &Syncer{
				Type:         syncerType,
				Organization: "test-org",
				TableColumns: []*TableColumn{
					{Name: "userid", CasdoorName: "Name", IsHashed: true},
				},
			}
			user := &OriginalUser{Name: "u1", Groups: []string{"test-org/100"}}
			originalHash := syncer.calculateHash(user)
			user.Groups = []string{"test-org/200"}
			if originalHash == syncer.calculateHash(user) {
				t.Fatal("hash should change when synced groups change")
			}
			user.Groups = nil
			if originalHash == syncer.calculateHash(user) {
				t.Fatal("hash should change when all synced groups are removed")
			}
		})
	}
}

func TestNormalizeSyncedUserGroups(t *testing.T) {
	syncer := &Syncer{Type: "DingTalk", Organization: "test-org"}
	for _, tt := range []struct {
		name   string
		groups []string
		want   []string
	}{
		{name: "nil"},
		{name: "empty", groups: []string{}},
		{name: "blank", groups: []string{"", " \t"}},
		{name: "bare IDs", groups: []string{"100", "test-org/99"}, want: []string{"test-org/100", "test-org/99"}},
		{name: "trim sort deduplicate", groups: []string{" 200 ", "test-org/100", "100", "", " test-org/200 "}, want: []string{"test-org/100", "test-org/200"}},
		{name: "email group", groups: []string{" team@example.com "}, want: []string{"test-org/team@example.com"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			original := slices.Clone(tt.groups)
			got := syncer.normalizeSyncedUserGroups(tt.groups)
			if !slices.Equal(got, tt.want) {
				t.Fatalf("expected groups %v, got %v", tt.want, got)
			}
			if !slices.Equal(tt.groups, original) {
				t.Fatal("normalization must not mutate the input groups")
			}
		})
	}
}

func TestCalculateHashSyncedGroupNormalization(t *testing.T) {
	syncer := &Syncer{
		Type:         "DingTalk",
		Organization: "test-org",
		TableColumns: []*TableColumn{{Name: "userid", CasdoorName: "Name", IsHashed: true}},
	}
	for _, tt := range []struct {
		name   string
		groups []string
		value  string
	}{
		{name: "nil"},
		{name: "empty", groups: []string{}},
		{name: "blank", groups: []string{"", " \t"}},
		{name: "ordered", groups: []string{"test-org/100", "test-org/200"}, value: "test-org/100,test-org/200"},
		{name: "reordered", groups: []string{"test-org/200", "test-org/100"}, value: "test-org/100,test-org/200"},
		{name: "trimmed bare duplicates", groups: []string{" 200 ", "test-org/100", "100", ""}, value: "test-org/100,test-org/200"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			user := &OriginalUser{Name: "u1", Groups: tt.groups}
			// managesForbidden() contributes the (unmapped) IsForbidden slot for DingTalk.
			want := util.GetMd5Hash("u1||" + tt.value)
			if got := syncer.calculateHash(user); got != want {
				t.Fatalf("expected canonical hash %s, got %s", want, got)
			}
			stored := syncer.createUserFromOriginalUser(user, nil)
			if syncer.calculateHash(stored) != want {
				t.Fatal("upstream and persisted group representations must have the same hash")
			}
		})
	}
}

func TestCalculateHashMappedGroupsOnce(t *testing.T) {
	for _, tt := range []struct {
		name    string
		columns []*TableColumn
	}{
		{name: "unmapped"},
		{name: "unhashed mapping", columns: []*TableColumn{{Name: "departments", CasdoorName: "Groups"}}},
		{name: "hashed mapping", columns: []*TableColumn{{Name: "departments", CasdoorName: "Groups", IsHashed: true}}},
		{name: "duplicate mappings", columns: []*TableColumn{
			{Name: "departments", CasdoorName: "Groups", IsHashed: true},
			{Name: "groups", CasdoorName: "Groups", IsHashed: true},
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			syncer := &Syncer{
				Type:         "DingTalk",
				Organization: "test-org",
				TableColumns: append([]*TableColumn{{Name: "userid", CasdoorName: "Name", IsHashed: true}}, tt.columns...),
			}
			user := &OriginalUser{Name: "u1", Groups: []string{"test-org/100"}}
			want := util.GetMd5Hash("u1||test-org/100")
			if got := syncer.calculateHash(user); got != want {
				t.Fatalf("groups must be hashed exactly once: expected %s, got %s", want, got)
			}
		})
	}
}

func TestCalculateHashLarkPreservesLegacyHash(t *testing.T) {
	syncer := &Syncer{
		Type:         "Lark",
		Organization: "test-org",
		TableColumns: []*TableColumn{{Name: "userid", CasdoorName: "Name", IsHashed: true}},
	}
	provider := &LarkSyncerProvider{Syncer: syncer}
	user := provider.larkUserToOriginalUser(&LarkUser{UserId: "u1"})
	want := util.GetMd5Hash("u1|")
	if got := syncer.calculateHash(user); got != want {
		t.Fatalf("Lark must retain its pre-migration hash: expected %s, got %s", want, got)
	}
	user.Groups = []string{"test-org/local-group"}
	if syncer.calculateHash(user) != want {
		t.Fatal("local Lark memberships must not affect the upstream sync hash")
	}
}

func TestUpdateUserForOriginalFieldsGroups(t *testing.T) {
	engine, err := xorm.NewEngine("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	engine.SetMaxOpenConns(1)
	previousOrmer := ormer
	ormer = &Ormer{Engine: engine}
	t.Cleanup(func() {
		ormer = previousOrmer
		if err := engine.Close(); err != nil {
			t.Error(err)
		}
	})
	if err := engine.Sync2(new(User)); err != nil {
		t.Fatal(err)
	}

	modelText := `[request_definition]
r = sub, obj, act

[policy_definition]
p = sub, obj, act

[role_definition]
g = _, _

[policy_effect]
e = some(where (p.eft == allow))

[matchers]
m = g(r.sub, p.sub) && r.obj == p.obj && r.act == p.act`
	model, err := casbinmodel.NewModelFromString(modelText)
	if err != nil {
		t.Fatal(err)
	}
	enforcer, err := casbin.NewSyncedEnforcer(model)
	if err != nil {
		t.Fatal(err)
	}
	previousUserEnforcer := userEnforcer
	userEnforcer = NewUserGroupEnforcer(enforcer)
	t.Cleanup(func() { userEnforcer = previousUserEnforcer })

	for i, tt := range []struct {
		name         string
		syncerType   string
		groups       []string
		want         []string
		mappedGroups bool
	}{
		{name: "DingTalk", syncerType: "DingTalk", groups: []string{" new "}, want: []string{"test-org/new"}},
		{name: "WeCom mapped groups", syncerType: "WeCom", groups: []string{"new"}, want: []string{"test-org/new"}, mappedGroups: true},
		// Google Workspace memberships are reconciled by syncUserGroups() after the user
		// updates, so this direct update must leave the existing groups alone.
		{name: "Google Workspace deferred groups", syncerType: "Google Workspace", groups: []string{"team@example.com"}, want: []string{"test-org/local-group"}, mappedGroups: true},
		{name: "DingTalk removal", syncerType: "DingTalk"},
		{name: "Lark preserves local groups", syncerType: "Lark", want: []string{"test-org/local-group"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			name := fmt.Sprintf("u%d", i)
			oldUser := &User{
				Owner: "test-org", Name: name, DisplayName: "Before",
				Groups:   []string{"test-org/local-group"},
				Password: "local-password", PasswordSalt: "local-salt", PasswordType: "plain",
			}
			if _, err := engine.Insert(oldUser); err != nil {
				t.Fatal(err)
			}
			syncer := &Syncer{
				Type: tt.syncerType, Organization: "test-org", IsReadOnly: true,
				TableColumns: []*TableColumn{
					{Name: "userid", CasdoorName: "Name", IsHashed: true},
					{Name: "name", CasdoorName: "DisplayName"},
					{CasdoorName: "Password"}, {CasdoorName: "PasswordSalt"}, {CasdoorName: "PasswordType"},
				},
			}
			if tt.mappedGroups {
				syncer.TableColumns = append(syncer.TableColumns, &TableColumn{CasdoorName: "Groups"}, &TableColumn{CasdoorName: "Groups"})
			}
			incoming := syncer.createUserFromOriginalUser(&OriginalUser{Name: name, DisplayName: "After", Groups: tt.groups}, nil)
			incoming.Hash, incoming.PreHash = "next-hash", "next-hash"
			if updated, err := syncer.updateUserForOriginalFields(incoming, "name"); err != nil || !updated {
				t.Fatalf("expected successful user update: updated=%v, error=%v", updated, err)
			}
			var stored User
			if found, err := engine.Where("owner = ? AND name = ?", "test-org", name).Get(&stored); err != nil || !found {
				t.Fatalf("expected persisted user: found=%v, error=%v", found, err)
			}
			if !slices.Equal(stored.Groups, tt.want) {
				t.Fatalf("expected persisted groups %v, got %v", tt.want, stored.Groups)
			}
			if stored.DisplayName != "After" || stored.Hash != "next-hash" || stored.PreHash != "next-hash" {
				t.Fatal("expected mapped fields and sync hashes to be updated")
			}
			if stored.Password != oldUser.Password || stored.PasswordSalt != oldUser.PasswordSalt || stored.PasswordType != oldUser.PasswordType {
				t.Fatal("an API sync without password data must preserve the local password")
			}
		})
	}
}
