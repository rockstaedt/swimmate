package main

import (
	"context"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/rockstaedt/swimmate/internal/testutils"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestServeFinishesInFlightRequestsOnShutdown(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	addr := listener.Addr().String()
	require.NoError(t, listener.Close())

	started := make(chan struct{})
	srv := &http.Server{
		Addr: addr,
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			close(started)
			time.Sleep(200 * time.Millisecond)
			_, _ = w.Write([]byte("done"))
		}),
	}

	ctx, cancel := context.WithCancel(context.Background())
	serveErr := make(chan error, 1)
	go func() { serveErr <- serve(ctx, srv, testutils.NewTestLogger()) }()

	require.Eventually(t, func() bool {
		conn, err := net.Dial("tcp", addr)
		if err == nil {
			_ = conn.Close()
		}
		return err == nil
	}, 2*time.Second, 10*time.Millisecond)

	type result struct {
		status int
		err    error
	}
	resp := make(chan result, 1)
	go func() {
		r, err := http.Get("http://" + addr)
		if err != nil {
			resp <- result{err: err}
			return
		}
		_ = r.Body.Close()
		resp <- result{status: r.StatusCode}
	}()

	<-started
	cancel()

	res := <-resp
	assert.NoError(t, res.err, "in-flight request is completed")
	assert.Equal(t, http.StatusOK, res.status)
	assert.NoError(t, <-serveErr, "shutdown is clean")
}
