// Copyright 2021 The Casdoor Authors. All Rights Reserved.
//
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
	"strings"

	"github.com/casdoor/casdoor/conf"
	"github.com/casdoor/casdoor/util"
)

// syncerPopulatesGroupsFromUpstream is true for API syncers that set User.Groups from
// the provider (dept membership) rather than via TableColumns. Those groups must be
// included in the sync hash and in SQL update columns, otherwise department moves in
// DingTalk/WeCom never reach Casdoor after the user is first created.
func syncerPopulatesGroupsFromUpstream(syncerType string) bool {
	switch syncerType {
	case "DingTalk", "WeCom", "Google Workspace":
		return true
	default:
		return false
	}
}

func (syncer *Syncer) groupsHashValue(groups []string) string {
	return strings.Join(syncer.normalizeSyncedUserGroups(groups), ",")
}

// normalizeSyncedUserGroups ensures group IDs use the Casdoor "owner/name" form.
// Legacy DingTalk syncs sometimes stored bare department IDs, which break the
// user edit UI (tags show numbers instead of department names).
func (syncer *Syncer) normalizeSyncedUserGroups(groups []string) []string {
	if len(groups) == 0 {
		return groups
	}
	out := make([]string, 0, len(groups))
	for _, g := range groups {
		g = strings.TrimSpace(g)
		if g == "" {
			continue
		}
		if !strings.Contains(g, "/") {
			g = util.GetId(syncer.Organization, g)
		}
		out = append(out, g)
	}
	slices.Sort(out)
	return slices.Compact(out)
}

type OriginalUser = User

func (syncer *Syncer) getOriginalUsers() ([]*OriginalUser, error) {
	provider := GetSyncerProvider(syncer)
	return provider.GetOriginalUsers()
}

func (syncer *Syncer) addUser(user *OriginalUser) (bool, error) {
	provider := GetSyncerProvider(syncer)
	return provider.AddUser(user)
}

func (syncer *Syncer) getCasdoorColumns() []string {
	res := []string{}
	for _, tableColumn := range syncer.TableColumns {
		if tableColumn.CasdoorName != "Id" {
			v := util.CamelToSnakeCase(tableColumn.CasdoorName)
			// CasdoorName is org-admin controlled and these values become column names in
			// an UPDATE SET clause, so drop anything that is not a plain SQL identifier.
			if !util.FilterSQLIdentifier(v) {
				continue
			}
			res = append(res, v)
		}
	}
	return res
}

// managesForbidden reports whether the syncer reads the account status from the upstream directory into IsForbidden
func (syncer *Syncer) managesForbidden() bool {
	switch syncer.Type {
	case "WeCom", "DingTalk", "Lark", "Okta", "SCIM", "Azure AD", "Google Workspace", "Active Directory", "AWS IAM", "Keycloak":
		return true
	default:
		return false
	}
}

func (syncer *Syncer) updateUser(user *OriginalUser) (bool, error) {
	provider := GetSyncerProvider(syncer)
	return provider.UpdateUser(user)
}

func (syncer *Syncer) updateUserForOriginalFields(user *User, key string) (bool, error) {
	var err error
	oldUser := User{}

	// key is the snake_cased CasdoorName of the syncer's key column, which an org admin
	// controls, and it is concatenated into the WHERE clause below, so reject any value
	// that is not a plain SQL identifier to keep it from injecting SQL into Casdoor's DB.
	if !util.FilterSQLIdentifier(key) {
		return false, fmt.Errorf("object.updateUserForOriginalFields() error: invalid key field: %s", key)
	}

	existed, err := ormer.Engine.Where(key+" = ? and owner = ?", syncer.getUserValue(user, key), user.Owner).Get(&oldUser)
	if err != nil {
		return false, err
	}
	if !existed {
		return false, nil
	}

	if user.Avatar != oldUser.Avatar && user.Avatar != "" {
		user.PermanentAvatar, err = getPermanentAvatarUrl(user.Owner, user.Name, user.Avatar, true)
		if err != nil {
			return false, err
		}
	}

	columns := syncer.getCasdoorColumns()
	columns = append(columns, "affiliation", "hash", "pre_hash")

	// Skip password-related columns when the incoming user has no password data.
	// API-based syncers (DingTalk, WeCom, Lark, etc.) do not provide passwords,
	// so updating these columns would wipe out locally set passwords.
	if user.Password == "" {
		filtered := make([]string, 0, len(columns))
		for _, col := range columns {
			if col != "password" && col != "password_salt" && col != "password_type" {
				filtered = append(filtered, col)
			}
		}
		columns = filtered
	}

	// Add provider-specific field for API-based syncers to enable login binding
	// This allows synced users to login via their provider accounts
	switch syncer.Type {
	case "WeCom":
		columns = append(columns, "wecom")
	case "DingTalk":
		columns = append(columns, "dingtalk")
	case "Lark":
		columns = append(columns, "lark")
	}

	if syncer.managesForbidden() && !util.InSlice(columns, "is_forbidden") {
		columns = append(columns, "is_forbidden")
	}

	if syncerPopulatesGroupsFromUpstream(syncer.Type) {
		columns = append(columns, "groups")
	}
	slices.Sort(columns)
	columns = slices.Compact(columns)

	// syncUserGroups() updates the groups of these syncers, keeping the groups assigned in Casdoor
	if syncer.syncsUserGroups() {
		columns = util.DeleteVal(columns, "groups")
	}

	affected, err := ormer.Engine.Where(key+" = ? and owner = ?", syncer.getUserValue(&oldUser, key), oldUser.Owner).Cols(columns...).Update(user)
	if err != nil {
		return false, err
	}

	if affected != 0 {
		if util.InSlice(columns, "groups") {
			_, err = userEnforcer.UpdateGroupsForUser(user.GetId(), user.Groups)
			if err != nil {
				return true, err
			}
		}

		triggerUserForbiddenWebhook(&oldUser, user, columns)
		triggerUserDeletedWebhook(&oldUser, user, columns)

		// A user disabled in the upstream directory is forced offline like one forbidden by an admin
		if isUserAccessRevoked(&oldUser, user, columns) {
			err = TerminateUserAccess(&oldUser)
			if err != nil {
				return true, err
			}
		}
	}

	return affected != 0, nil
}

func (syncer *Syncer) calculateHash(user *OriginalUser) string {
	values := []string{}
	m := syncer.GetMapFromOriginalUser(user)
	groupsFromUpstream := syncerPopulatesGroupsFromUpstream(syncer.Type)
	for _, tableColumn := range syncer.TableColumns {
		if tableColumn.IsHashed {
			// API memberships are hashed once below, independently of column mappings.
			if groupsFromUpstream && strings.EqualFold(tableColumn.CasdoorName, "Groups") {
				continue
			}
			values = append(values, m[tableColumn.Name])
		}
	}
	if syncer.managesForbidden() {
		values = append(values, util.BoolToString(user.IsForbidden))
	}

	if groupsFromUpstream {
		values = append(values, syncer.groupsHashValue(user.Groups))
	}

	s := strings.Join(values, "|")
	return util.GetMd5Hash(s)
}

func (syncer *Syncer) initAdapter() error {
	provider := GetSyncerProvider(syncer)
	return provider.InitAdapter()
}

const (
	// syncerEnabledEnv controls whether THIS instance runs the periodic syncers.
	// In a multi-replica (e.g. Kubernetes) deployment, every replica would
	// otherwise run every syncer simultaneously, causing duplicate/racing syncs
	// against the same upstream source. Operators should set this to "true" on
	// exactly ONE replica and "false" on the rest so only a single replica is
	// the active syncer worker. Defaults to true (enabled) to preserve existing
	// single-instance behavior.
	syncerEnabledEnv = "CASDOOR_SYNCER_ENABLED"
)

// isSyncerEnabled reports whether this process should act as the sync worker.
// It defaults to true; set CASDOOR_SYNCER_ENABLED=false on replica pods that
// must NOT run syncers. An invalid (non-empty, non-bool) value is treated as
// enabled to avoid accidentally turning syncs off.
func isSyncerEnabled() bool {
	raw := conf.GetConfigString(syncerEnabledEnv)
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "true", "1", "yes", "on":
		return true
	case "false", "0", "no", "off":
		return false
	default:
		fmt.Printf("[syncer] WARN: invalid %s value %q, treating as enabled\n", syncerEnabledEnv, raw)
		return true
	}
}

func RunSyncUsersJob() {
	// Only a single replica should run syncers (see isSyncerEnabled). Without
	// this gate, every replica in a multi-replica deployment would start the
	// same cron jobs and sync the same upstream source concurrently.
	if !isSyncerEnabled() {
		fmt.Printf("[syncer] %s is disabled on this instance, skipping periodic sync scheduling\n", syncerEnabledEnv)
		return
	}

	// Schedule jobs for ALL syncers (not just owner "admin"), otherwise a
	// syncer owned by a non-admin would never be started on boot and would
	// silently stop syncing.
	syncers, err := GetSyncers("")
	if err != nil {
		fmt.Printf("RunSyncUsersJob() error: %s\n", err.Error())
		return
	}

	// A failing syncer must not stop the others; its error is already in its error text
	for _, syncer := range syncers {
		// Isolate each syncer: a panic while scheduling one syncer must not
		// prevent the remaining syncers from being scheduled.
		func(s *Syncer) {
			defer func() {
				if r := recover(); r != nil {
					fmt.Printf("RunSyncUsersJob: panic while scheduling syncer %s/%s: %v\n", s.Owner, s.Name, r)
				}
			}()
			if ShouldRunScheduledJob() {
				err = addSyncerJob(s)
			} else {
				err = scheduleSyncerJob(s)
			}
			if err != nil {
				fmt.Printf("RunSyncUsersJob: failed to start syncer %s/%s: %v\n", s.Owner, s.Name, err)
			}
		}(syncer)
	}

	// Keep this goroutine alive (the whole point of the periodic cron jobs).
	select {}
}
