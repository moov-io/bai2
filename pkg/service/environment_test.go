// Copyright 2022 The Moov Authors
// Use of this source code is governed by an Apache License
// license that can be found in the LICENSE file.

package service_test

import (
	"bytes"
	"net"
	"os"
	"sync"
	"testing"

	"github.com/go-kit/log"
	baseLog "github.com/moov-io/base/log"

	"github.com/moov-io/bai2/pkg/service"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.buf.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.buf.String()
}

func Test_Environment_Startup(t *testing.T) {
	a := assert.New(t)

	env := &service.Environment{
		Logger: baseLog.NewLogger(log.NewLogfmtLogger(log.NewSyncWriter(os.Stderr))),
	}

	env, err := service.NewEnvironment(env)
	require.NoError(t, err)
	env.Config.Servers.Admin.Bind.Address = "127.0.0.1:0"
	env.Config.Servers.Public.Bind.Address = "127.0.0.1:0"

	shutdown := env.RunServers(false)

	env1, err := service.NewEnvironment(&service.Environment{})
	a.Nil(err)
	env1.Shutdown()

	t.Cleanup(shutdown)
}

func Test_Environment_RunServers_PortInUse(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer ln.Close()

	var logBuf syncBuffer
	env := &service.Environment{
		Logger: baseLog.NewLogger(log.NewLogfmtLogger(&logBuf)),
	}
	env, err = service.NewEnvironment(env)
	require.NoError(t, err)
	env.Config.Servers.Admin.Bind.Address = ln.Addr().String()
	env.Config.Servers.Public.Bind.Address = "127.0.0.1:0"

	shutdown := env.RunServers(false)
	shutdown()

	assert.Contains(t, logBuf.String(), "problem creating admin server")
}
