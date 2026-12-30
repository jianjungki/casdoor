// Copyright 2026 The Casdoor Authors. All Rights Reserved.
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

package edition

import "fmt"

type UpgradeOrder struct {
	Type       string            `json:"type"`
	Id         string            `json:"id"`
	License    string            `json:"license"`
	InstanceId string            `json:"instanceId,omitempty"`
	Version    string            `json:"version"`
	Note       string            `json:"note,omitempty"`
	Checksums  map[string]string `json:"checksums,omitempty"`
	IssuedTime string            `json:"issuedTime"`
	ExpireTime string            `json:"expireTime,omitempty"`
}

// SetUpgradeOrderHandler is kept for the dormant upgrade package. No order can arrive in this build.
func SetUpgradeOrderHandler(handler func(order *UpgradeOrder)) {}

func ParseUpgradeOrder(text string) (*UpgradeOrder, error) {
	return nil, fmt.Errorf("license upgrades are disabled in this build")
}

func GetUpgradeOrder() *UpgradeOrder {
	return nil
}
