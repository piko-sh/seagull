// Copyright 2026 PolitePixels Limited
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

// This project stands against fascism, authoritarianism, and all forms of
// oppression. We built this to empower people, not to enable those who would
// strip others of their rights and dignity.

package parallel_test

import (
	"errors"
	"runtime"
	"testing"

	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/internal/parallel"
)

func TestMapReturnsResultsInInputOrder(t *testing.T) {
	t.Parallel()
	second := make(chan struct{})
	values, err := parallel.Map(3, 2, func(i int) (int, error) {
		if i == 0 {
			<-second
		}
		if i == 1 {
			close(second)
		}
		return i + 1, nil
	})
	require.NoError(t, err)
	require.Equal(t, []int{1, 2, 3}, values)
}

func TestMapReportsTheFirstFailedInput(t *testing.T) {
	t.Parallel()
	first := errors.New("first")
	second := make(chan struct{})
	values, err := parallel.Map(3, 2, func(i int) (int, error) {
		if i == 0 {
			<-second
			return 0, first
		}
		if i == 1 {
			close(second)
			panic("later")
		}
		return i, nil
	})
	require.ErrorIs(t, err, first)
	require.Nil(t, values)
	require.PanicsWithValue(t, "earliest", func() {
		_, _ = parallel.Map(4, 2, func(i int) (int, error) {
			if i == 0 {
				panic("earliest")
			}
			return i, nil
		})
	})
}

func TestWorkerCountHonoursTheHost(t *testing.T) {
	t.Parallel()
	require.Equal(t, 1, parallel.Workers(false))
	if runtime.GOOS == "js" && runtime.GOARCH == "wasm" {
		require.Equal(t, 1, parallel.Workers(true))
		return
	}
	require.Equal(t, runtime.GOMAXPROCS(0), parallel.Workers(true))
}
