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

//go:build !skipCi

package object

import (
	"fmt"
	"testing"

	"github.com/casdoor/casdoor/util"
)

func TestCalculateHashIncludesSyncedGroups(t *testing.T) {
	syncer := &Syncer{
		Type:         "DingTalk",
		Organization: "vzoom",
		TableColumns: []*TableColumn{
			{Name: "userid", CasdoorName: "Name", IsHashed: true},
		},
	}
	base := &OriginalUser{Name: "u1", Groups: []string{util.GetId("vzoom", "100")}}
	h1 := syncer.calculateHash(base)
	base.Groups = []string{util.GetId("vzoom", "200")}
	h2 := syncer.calculateHash(base)
	if h1 == h2 {
		t.Fatalf("hash should change when synced groups change")
	}
}

func TestNormalizeSyncedUserGroups(t *testing.T) {
	syncer := &Syncer{Type: "DingTalk", Organization: "vzoom"}
	got := syncer.normalizeSyncedUserGroups([]string{"1052452706", util.GetId("vzoom", "99")})
	if len(got) != 2 {
		t.Fatalf("expected 2 groups, got %v", got)
	}
	if got[0] != util.GetId("vzoom", "1052452706") || got[1] != util.GetId("vzoom", "99") {
		t.Fatalf("bare dept id should become owner/name, got %v", got)
	}
}

func TestGetUsers(t *testing.T) {
	InitConfig()
	syncers, _ := GetSyncers("admin")
	syncer := syncers[0]
	syncer.initAdapter()
	users, _ := syncer.getOriginalUsers()
	for _, user := range users {
		fmt.Printf("%v\n", user)
	}
}

func TestSyncUsers(t *testing.T) {
	InitConfig()

	RunSyncUsersJob()
}
