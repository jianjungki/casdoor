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
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/beego/beego/v2/core/logs"
	"github.com/casdoor/casdoor/util"
	"github.com/robfig/cron/v3"
)

var (
	cronMap   = map[string]*cron.Cron{}
	cronMapMu sync.Mutex
)

const defaultSyncTimeout = 10 * time.Minute

func init() {
	RegisterClusterEvent("syncer", func(id string) {
		owner, name, err := util.GetOwnerAndNameFromIdWithError(id)
		if err != nil {
			return
		}
		syncer, err := getSyncer(owner, name)
		if err != nil {
			logs.Error("the syncer %s is not rescheduled: %s", id, err.Error())
			return
		}
		if syncer == nil {
			clearCron(id)
			return
		}
		err = scheduleSyncerJob(syncer)
		if err != nil {
			logs.Error("the syncer %s is not rescheduled: %s", id, err.Error())
		}
	})
}

func syncerID(syncer *Syncer) string {
	return syncer.Owner + "/" + syncer.Name
}

func getCronMap(id string) *cron.Cron {
	cronMapMu.Lock()
	defer cronMapMu.Unlock()
	m, ok := cronMap[id]
	if !ok {
		m = cron.New(cron.WithChain(cron.SkipIfStillRunning(cron.DefaultLogger)))
		cronMap[id] = m
	}
	return m
}

func clearCron(id string) {
	cronMapMu.Lock()
	c, ok := cronMap[id]
	delete(cronMap, id)
	cronMapMu.Unlock()
	if ok {
		// Do not wait for a running job: a hung upstream would block syncer updates.
		c.Stop()
	}
}

// runSyncerWithTimeout surfaces a stuck sync while RunSyncer's lock keeps the
// run itself single-flight.
func runSyncerWithTimeout(syncer *Syncer, kind string) error {
	id := syncerID(syncer)
	startedAt := time.Now()
	fmt.Printf("[syncer: %s] %s started\n", id, kind)
	defer func() {
		fmt.Printf("[syncer: %s] %s finished in %s\n", id, kind, time.Since(startedAt).Round(time.Millisecond))
	}()

	done := make(chan error, 1)
	go func() {
		done <- RunSyncer(syncer)
	}()

	timer := time.NewTimer(defaultSyncTimeout)
	defer timer.Stop()
	select {
	case err := <-done:
		return err
	case <-timer.C:
		fmt.Printf("[syncer: %s] %s timed out after %s, waiting for in-flight run to finish\n", id, kind, defaultSyncTimeout)
		return <-done
	}
}

// runSyncerAsync queues a syncer run and returns immediately. RunSyncer's lock
// prevents duplicate runs when an API request, an initial run, and a cron tick
// happen at the same time.
func runSyncerAsync(syncer *Syncer, kind string) {
	fmt.Printf("[syncer: %s] %s queued\n", syncerID(syncer), kind)
	util.SafeGoroutine(func() {
		err := runSyncerWithTimeout(syncer, kind)
		if err != nil && !errors.Is(err, errSyncerRunning) {
			recordSyncerError(syncer, err)
			fmt.Printf("[syncer: %s] %s error: %s\n", syncerID(syncer), kind, err.Error())
		}
	})
}

// scheduleSyncerJob runs the syncer every interval, on the leader node only in a cluster
func scheduleSyncerJob(syncer *Syncer) error {
	deleteSyncerJob(syncer)

	if !syncer.IsEnabled {
		return nil
	}

	if syncer.SyncInterval <= 0 {
		fmt.Printf("[syncer: %s] SyncInterval=%d is invalid (<=0), skipping periodic scheduling\n", syncerID(syncer), syncer.SyncInterval)
		return nil
	}

	schedule := fmt.Sprintf("@every %ds", syncer.SyncInterval)
	cron := getCronMap(syncerID(syncer))
	_, err := cron.AddFunc(schedule, func() {
		if ShouldRunScheduledJob() {
			runSyncerNoError(syncer)
		}
	})
	if err != nil {
		return err
	}

	cron.Start()
	return nil
}

func addSyncerJob(syncer *Syncer) error {
	id := syncerID(syncer)
	if id == "/" {
		return fmt.Errorf("syncer owner and name must not be empty")
	}

	err := scheduleSyncerJob(syncer)
	if err != nil || !syncer.IsEnabled {
		return err
	}

	// Queue the initial sync instead of blocking the add/update HTTP request.
	runSyncerAsync(syncer, "initial")
	return nil
}

func runSyncerNoError(syncer *Syncer) {
	err := runSyncerWithTimeout(syncer, "cron")
	if err != nil && !errors.Is(err, errSyncerRunning) {
		recordSyncerError(syncer, err)
		fmt.Printf("runSyncerNoError() error: %s\n", err.Error())
	}
}

func deleteSyncerJob(syncer *Syncer) {
	clearCron(syncerID(syncer))
	// Close any open connections when deleting the job
	_ = syncer.Close()
}
