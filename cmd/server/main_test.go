package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

func TestShutdownWaitsForActiveRequest(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	shutdownStarted := make(chan struct{})
	shutdownResult := make(chan error, 1)
	requestResult := make(chan error, 1)
	var releaseOnce sync.Once
	unblock := func() { releaseOnce.Do(func() { close(release) }) }

	testServer := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		<-release
		w.WriteHeader(http.StatusOK)
	}))
	testServer.Config.RegisterOnShutdown(func() { close(shutdownStarted) })
	testServer.Start()
	t.Cleanup(testServer.Close)
	t.Cleanup(unblock)

	go func() {
		response, err := testServer.Client().Get(testServer.URL)
		if err == nil {
			response.Body.Close()
			if response.StatusCode != http.StatusOK {
				err = fmt.Errorf("status = %d, want %d", response.StatusCode, http.StatusOK)
			}
		}
		requestResult <- err
	}()

	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("handler did not start")
	}

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		shutdownResult <- testServer.Config.Shutdown(ctx)
	}()

	select {
	case <-shutdownStarted:
	case <-time.After(5 * time.Second):
		t.Fatal("shutdown did not start")
	}
	select {
	case err := <-shutdownResult:
		t.Fatalf("shutdown returned while handler was blocked: %v", err)
	default:
	}

	unblock()
	select {
	case err := <-requestResult:
		if err != nil {
			t.Errorf("request failed: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Error("request did not finish")
	}
	select {
	case err := <-shutdownResult:
		if err != nil {
			t.Errorf("shutdown failed: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Error("shutdown did not finish")
	}
}
