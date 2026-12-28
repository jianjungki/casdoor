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
	"sort"
	"strings"
	"time"

	"github.com/casdoor/casdoor/util"
	"github.com/xorm-io/core"
)

func (syncer *Syncer) syncUsers() (err error) {
	if len(syncer.TableColumns) == 0 {
		return fmt.Errorf("The syncer table columns should not be empty")
	}

	start := time.Now()
	fmt.Printf("[syncer: %s/%s] syncUsers() started (%d table columns)\n", syncer.Owner, syncer.Name, len(syncer.TableColumns))
	defer func() {
		status := "OK"
		if err != nil {
			status = fmt.Sprintf("ERROR: %v", err)
		} else {
			// Persist last successful sync time so operators can detect a
			// syncer that silently stopped syncing via a stale last_sync.
			_ = updateSyncerLastSync(syncer)
		}
		fmt.Printf("[syncer: %s/%s] syncUsers() finished in %s, status=%s\n", syncer.Owner, syncer.Name, time.Since(start).Round(time.Millisecond), status)
	}()

	users, err := GetUsers(syncer.Organization)
	if err != nil {
		return err
	}

	oUsers, err := syncer.getOriginalUsers()
	if err != nil {
		return err
	}

	fmt.Printf("[syncer: %s/%s] local users=%d, upstream users=%d\n", syncer.Owner, syncer.Name, len(users), len(oUsers))

	var affiliationMap map[int]string
	if syncer.AffiliationTable != "" {
		_, affiliationMap, err = syncer.getAffiliationMap()
		if err != nil {
			return err
		}
	}

	key := syncer.getLocalPrimaryKey()

	// Build the local user map while detecting problems (duplicate or empty key
	// values) that would otherwise silently drop/merge users.
	myUsers := map[string]*User{}
	for _, m := range users {
		k := syncer.getUserValue(m, key)
		if k == "" || key == "id" && k == m.Id && m.Id == "" {
			fmt.Printf("[syncer: %s/%s][WARN] local user '%s' has empty primary key '%s', skipping to avoid silent corruption\n", syncer.Owner, syncer.Name, m.Name, key)
			continue
		}
		if pre, dup := myUsers[k]; dup {
			fmt.Printf("[syncer: %s/%s][WARN] DUPLICATE local primary key '%s'=%q used by users '%s' and '%s', last one wins - possible silent data loss\n",
				syncer.Owner, syncer.Name, key, k, pre.Name, m.Name)
		}
		myUsers[k] = m
	}

	// Same detection for the upstream (original) users map.
	myOUsers := map[string]*User{}
	for _, m := range oUsers {
		k := syncer.getUserValue(m, key)
		if k == "" {
			fmt.Printf("[syncer: %s/%s][WARN] upstream user '%s' has empty primary key '%s', skipping to avoid silent corruption\n", syncer.Owner, syncer.Name, m.Name, key)
			continue
		}
		if pre, dup := myOUsers[k]; dup {
			fmt.Printf("[syncer: %s/%s][WARN] DUPLICATE upstream primary key '%s'=%q used by users '%s' and '%s', last one wins - possible silent data loss\n",
				syncer.Owner, syncer.Name, key, k, pre.Name, m.Name)
		}
		myOUsers[k] = m
	}

	newUsers := []*User{}
	for _, oUser := range oUsers {
		primary := syncer.getUserValue(oUser, key)

		if _, ok := myUsers[primary]; !ok {
			newUser := syncer.createUserFromOriginalUser(oUser, affiliationMap)
			newUser.Hash = syncer.calculateHash(oUser)
			fmt.Printf("New user: %v\n", newUser)
			newUsers = append(newUsers, newUser)
		} else {
			user := myUsers[primary]
			oHash := syncer.calculateHash(oUser)
			if user.Hash == user.PreHash {
				if user.Hash != oHash {
					updatedUser := syncer.createUserFromOriginalUser(oUser, affiliationMap)
					updatedUser.Hash = oHash
					updatedUser.PreHash = oHash

					fmt.Printf("Update from oUser to user: %v\n", updatedUser)
					_, err = syncer.updateUserForOriginalFields(updatedUser, key)
					if err != nil {
						return err
					}
				}
			} else {
				if user.PreHash == oHash {
					if syncer.writesUsersBack() {
						updatedOUser := syncer.createOriginalUserFromUser(user)

						fmt.Printf("Update from user to oUser: %v\n", updatedOUser)
						_, err = syncer.updateUser(updatedOUser)
						if err != nil {
							return err
						}
					}

					// update preHash
					user.PreHash = user.Hash
					_, err = SetUserField(user, "pre_hash", user.PreHash)
					if err != nil {
						return err
					}
				} else {
					if user.Hash == oHash {
						// update preHash
						user.PreHash = user.Hash
						_, err = SetUserField(user, "pre_hash", user.PreHash)
						if err != nil {
							return err
						}
					} else {
						// True two-way conflict: the local user was modified
						// (user.Hash != user.PreHash), upstream was modified too
						// (user.PreHash != oHash), and they disagree
						// (user.Hash != oHash). The code below silently
						// overwrites the local change with the upstream value.
						// Surface a loud warning so this never happens silently.
						fmt.Printf("[syncer: %s/%s][CONFLICT] two-way modification conflict on key '%s'=%q for user '%s': local hash differs from upstream, OVERWRITING local changes with upstream source of truth\n",
							syncer.Owner, syncer.Name, key, primary, user.Name)

						updatedUser := syncer.createUserFromOriginalUser(oUser, affiliationMap)
						updatedUser.Hash = oHash
						updatedUser.PreHash = oHash

						fmt.Printf("Update from oUser to user (2nd condition, conflict - local overwritten): %v\n", updatedUser)
						_, err = syncer.updateUserForOriginalFields(updatedUser, key)
						if err != nil {
							return err
						}
					}
				}
			}
		}
	}

	if len(newUsers) != 0 {
		_, err = addUsersInBatch(newUsers, true)
		if err != nil {
			return err
		}

		// Trigger webhooks for syncer user additions
		for _, newUser := range newUsers {
			TriggerWebhookForUser("new-user-syncer", newUser)
		}
	}

	if syncer.syncsUserGroups() {
		err = syncer.syncUserGroups(users, oUsers, key)
		if err != nil {
			return err
		}
	}

	if syncer.writesUsersBack() {
		for _, user := range users {
			primary := syncer.getUserValue(user, key)
			if _, ok := myOUsers[primary]; !ok {
				newOUser := syncer.createOriginalUserFromUser(user)

				fmt.Printf("New oUser: %v\n", newOUser)
				_, err = syncer.addUser(newOUser)
				if err != nil {
					return err
				}
			}
		}
	} else if len(oUsers) != 0 {
		policy := syncer.getOrphanUserPolicy()
		switch policy {
		case "delete":
			err = syncer.deleteRemovedUsers(users, myOUsers, key)
		case "disable":
			err = syncer.forbidRemovedUsersWithFilter(users, myOUsers, key, false)
		default:
			err = syncer.forbidRemovedUsers(users, myOUsers, key)
		}
		if err != nil {
			return err
		}
	}

	return nil
}

func (syncer *Syncer) getOrphanUserPolicy() string {
	policy := strings.ToLower(strings.TrimSpace(syncer.OrphanUserPolicy))
	if policy == "" && syncer.Type == "DingTalk" {
		// DingTalk syncers existed before RegisterType/RegisterSource were
		// recorded, so the built-in "created by this syncer" check misses old
		// leavers. A non-write-back DingTalk directory is the source of truth.
		return "disable"
	}
	return policy
}

// forbidRemovedUsers forbids the users created by this syncer that no longer exist upstream
func (syncer *Syncer) forbidRemovedUsers(users []*User, myOUsers map[string]*User, key string) error {
	return syncer.forbidRemovedUsersWithFilter(users, myOUsers, key, true)
}

func (syncer *Syncer) forbidRemovedUsersWithFilter(users []*User, myOUsers map[string]*User, key string, onlySyncerCreated bool) error {
	registerSource := fmt.Sprintf("%s/%s", syncer.Organization, syncer.Name)
	for _, user := range users {
		if user.IsForbidden || user.IsAdmin {
			continue
		}
		if onlySyncerCreated && (user.RegisterType != "Add Users" || user.RegisterSource != registerSource) {
			continue
		}

		if _, ok := myOUsers[syncer.getUserValue(user, key)]; ok {
			continue
		}

		fmt.Printf("Forbid user removed from oUsers: %s\n", user.GetId())
		user.IsForbidden = true
		user.Hash = ""
		user.PreHash = ""
		_, err := ormer.Engine.ID(core.PK{user.Owner, user.Name}).Cols("is_forbidden", "hash", "pre_hash").Update(user)
		if err != nil {
			return err
		}

		TriggerWebhookForUser("forbid-user", user)

		err = TerminateUserAccess(user)
		if err != nil {
			return err
		}
	}

	return nil
}

func (syncer *Syncer) deleteRemovedUsers(users []*User, myOUsers map[string]*User, key string) error {
	deleted := 0
	for _, user := range users {
		if user.IsAdmin {
			continue
		}
		if _, ok := myOUsers[syncer.getUserValue(user, key)]; ok {
			continue
		}

		fmt.Printf("[syncer: %s/%s][ORPHAN] deleting local user '%s' (no longer present upstream)\n", syncer.Owner, syncer.Name, user.Name)
		_, err := DeleteUser(user)
		if err != nil {
			fmt.Printf("[syncer: %s/%s][ORPHAN] failed to delete user '%s': %s\n", syncer.Owner, syncer.Name, user.Name, err.Error())
			continue
		}
		deleted++
	}
	if deleted != 0 {
		fmt.Printf("[syncer: %s/%s] orphan handling: %d deleted (policy=delete)\n", syncer.Owner, syncer.Name, deleted)
	}
	return nil
}

// syncsUserGroups reports whether the syncer reads the group membership of the users from the upstream directory
func (syncer *Syncer) syncsUserGroups() bool {
	return syncer.Type == "Google Workspace"
}

// syncUserGroups puts the existing users into the groups they have upstream, keeping the groups the upstream directory does not have
func (syncer *Syncer) syncUserGroups(users []*User, oUsers []*OriginalUser, key string) error {
	oGroups, err := syncer.getOriginalGroups()
	if err != nil {
		return err
	}

	// Users synced before also hold bare group names
	upstreamGroups := map[string]bool{}
	for _, oGroup := range oGroups {
		upstreamGroups[oGroup.Name] = true
		upstreamGroups[util.GetId(syncer.Organization, oGroup.Name)] = true
	}

	myUsers := map[string]*User{}
	for _, user := range users {
		myUsers[syncer.getUserValue(user, key)] = user
	}

	for _, oUser := range oUsers {
		user, ok := myUsers[syncer.getUserValue(oUser, key)]
		if !ok {
			continue
		}

		groups := []string{}
		for _, group := range user.Groups {
			if !upstreamGroups[group] && !util.InSlice(groups, group) {
				groups = append(groups, group)
			}
		}
		for _, group := range oUser.Groups {
			if !util.InSlice(groups, group) {
				groups = append(groups, group)
			}
		}

		if isSameGroupSet(user.Groups, groups) {
			continue
		}

		fmt.Printf("Update groups of user: %s, %v -> %v\n", user.GetId(), user.Groups, groups)
		user.Groups = groups
		_, err = ormer.Engine.ID(core.PK{user.Owner, user.Name}).Cols("groups").Update(user)
		if err != nil {
			return err
		}

		_, err = userEnforcer.UpdateGroupsForUser(user.GetId(), user.Groups)
		if err != nil {
			return err
		}
	}

	return nil
}

func isSameGroupSet(a []string, b []string) bool {
	a = append([]string{}, a...)
	b = append([]string{}, b...)
	sort.Strings(a)
	sort.Strings(b)
	return strings.Join(a, "\n") == strings.Join(b, "\n")
}
