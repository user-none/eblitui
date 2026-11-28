// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package desktop

import (
	"reflect"
	"testing"

	"github.com/user-none/eblitui/coreif"
)

// fixedStatus is a coreif.StatusProvider that reports one start progress
type fixedStatus struct{ p coreif.Progress }

func (f *fixedStatus) StartProgress() coreif.Progress { return f.p }

func TestLaunchStatus(t *testing.T) {
	coreProgress := coreif.Progress{Stage: "Compiling shaders", Detail: []string{"A"}, Done: 1, Total: 3}
	tests := []struct {
		name     string
		provider coreif.StatusProvider
		stage    string // the launch's own stage; empty for none stored
		starting bool
		want     coreif.Progress
	}{
		{"no stage stored", nil, "", false, coreif.Progress{}},
		{"core not a provider", nil, "Starting", true, coreif.Progress{Stage: "Starting"}},
		{"core progress while starting", &fixedStatus{coreProgress}, "Starting", true, coreProgress},
		{"core progress with no stage", &fixedStatus{coreif.Progress{}}, "Starting", true, coreif.Progress{Stage: "Starting"}},
		{"not starting", &fixedStatus{coreProgress}, "Loading achievements", false, coreif.Progress{Stage: "Loading achievements"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := &gameLaunch{statusProvider: tt.provider}
			if tt.stage != "" {
				l.setStage(tt.stage)
			}
			l.starting.Store(tt.starting)
			gm := &GameplayManager{pending: l}
			if got := gm.LaunchStatus(); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("LaunchStatus() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestLaunchStatusNoLaunch(t *testing.T) {
	gm := &GameplayManager{}
	if got := gm.LaunchStatus(); !reflect.DeepEqual(got, coreif.Progress{}) {
		t.Errorf("LaunchStatus() with no launch = %+v, want the zero progress", got)
	}
}
