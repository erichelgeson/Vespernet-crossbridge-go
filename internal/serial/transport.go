// VesperNet PPP Bridge
// Copyright (C) 2025 Christian "fogWraith" Bergman
//
// This program is free software: you can redistribute it and/or modify
// it under the terms of the GNU General Public License as published by
// the Free Software Foundation, version 3 of the License, or
// (at your option) any later version.

package serial

import (
	"fmt"
	"log"
	"os"
	"sync"
	"time"
)

// Transport provides an async wrapper around serial connections using goroutines
type Transport struct {
	bufferSize   int
	readTimeout  time.Duration
	writeTimeout time.Duration
	connection   Connection
	readChan     chan []byte
	writeChan    chan writeRequest
	connected    bool
	stopChan     chan struct{}
	logger       *log.Logger
	mu           sync.RWMutex
	wg           sync.WaitGroup
}

type writeRequest struct {
	data     []byte
	resultCh chan writeResult
}

type writeResult struct {
	n   int
	err error
}

// NewTransport creates a new serial transport
func NewTransport(bufferSize int, readTimeout, writeTimeout time.Duration) *Transport {
	return &Transport{
		bufferSize:   bufferSize,
		readTimeout:  readTimeout,
		writeTimeout: writeTimeout,
		readChan:     make(chan []byte, 100),
		writeChan:    make(chan writeRequest, 100),
		stopChan:     make(chan struct{}),
		logger:       log.New(os.Stderr, "[transport] ", log.LstdFlags),
	}
}

// Connect establishes a serial connection
func (t *Transport) Connect(device string, baudRate int) error {
	t.mu.Lock()
	defer t.mu.Unlock()

	if t.connected {
		return fmt.Errorf("already connected")
	}

	t.logger.Printf("Connecting to serial device %s", device)

	connType := DetectConnectionType(device)
	t.logger.Printf("Detected connection type: %s", connType)

	cfg := &Config{
		Device:         device,
		BaudRate:       baudRate,
		ReadTimeout:    t.readTimeout,
		WriteTimeout:   t.writeTimeout,
		ConnectionType: connType,
	}

	conn, err := CreateConnection(cfg)
	if err != nil {
		return fmt.Errorf("serial connection failed: %w", err)
	}

	t.connection = conn
	t.connected = true
	t.stopChan = make(chan struct{})

	// Start read and write goroutines
	t.wg.Add(2)
	go t.readLoop()
	go t.writeLoop()

	t.logger.Printf("Connected to serial device %s", device)

	return nil
}

func (t *Transport) readLoop() {
	defer t.wg.Done()

	consecutiveEmptyReads := 0

	for {
		select {
		case <-t.stopChan:
			t.logger.Printf("Serial read loop stopped")
			return
		default:
		}

		t.mu.RLock()
		conn := t.connection
		connected := t.connected
		t.mu.RUnlock()

		if !connected || conn == nil {
			return
		}

		if !conn.IsConnected() {
			t.logger.Printf("Serial connection lost, stopping read loop")
			t.mu.Lock()
			t.connected = false
			t.mu.Unlock()
			return
		}

		data, err := conn.Read(t.bufferSize)
		if err != nil {
			t.logger.Printf("Serial read error: %v", err)
			t.mu.Lock()
			t.connected = false
			t.mu.Unlock()
			return
		}

		if len(data) > 0 {
			consecutiveEmptyReads = 0
			select {
			case t.readChan <- data:
			case <-t.stopChan:
				return
			default:
				// Channel full, drop data (shouldn't happen normally)
				t.logger.Printf("Read channel full, dropping %d bytes", len(data))
			}
		} else {
			consecutiveEmptyReads++

			// Check connection health periodically
			if consecutiveEmptyReads >= 10 {
				if !conn.IsConnected() {
					t.logger.Printf("Serial device disconnected (empty reads), stopping read loop")
					t.mu.Lock()
					t.connected = false
					t.mu.Unlock()
					return
				}
				consecutiveEmptyReads = 0
			}

			time.Sleep(10 * time.Millisecond)
		}
	}
}

func (t *Transport) writeLoop() {
	defer t.wg.Done()

	for {
		select {
		case <-t.stopChan:
			t.logger.Printf("Serial write loop stopped")
			return

		case req := <-t.writeChan:
			t.mu.RLock()
			conn := t.connection
			connected := t.connected
			t.mu.RUnlock()

			if !connected || conn == nil {
				req.resultCh <- writeResult{0, fmt.Errorf("not connected")}
				continue
			}

			if !conn.IsConnected() {
				t.logger.Printf("Serial connection lost, stopping write loop")
				t.mu.Lock()
				t.connected = false
				t.mu.Unlock()
				req.resultCh <- writeResult{0, fmt.Errorf("connection lost")}
				return
			}

			n, err := conn.Write(req.data)
			if err != nil {
				req.resultCh <- writeResult{n, err}
				continue
			}

			if n == 0 && len(req.data) > 0 {
				if !conn.IsConnected() {
					t.logger.Printf("Serial write failed, connection lost")
					t.mu.Lock()
					t.connected = false
					t.mu.Unlock()
					req.resultCh <- writeResult{0, fmt.Errorf("connection lost")}
					return
				}
				t.logger.Printf("Serial write timeout, but connection still active")
			}

			conn.Flush()
			req.resultCh <- writeResult{n, nil}
		}
	}
}

// Read reads data from the serial transport with timeout
func (t *Transport) Read() ([]byte, error) {
	t.mu.RLock()
	connected := t.connected
	t.mu.RUnlock()

	if !connected {
		return nil, fmt.Errorf("serial transport not connected")
	}

	select {
	case data := <-t.readChan:
		return data, nil
	case <-time.After(t.readTimeout):
		return nil, nil
	case <-t.stopChan:
		return nil, fmt.Errorf("transport closed")
	}
}

// Write writes data to the serial transport
func (t *Transport) Write(data []byte) (int, error) {
	t.mu.RLock()
	connected := t.connected
	t.mu.RUnlock()

	if !connected {
		return 0, fmt.Errorf("serial transport not connected")
	}

	resultCh := make(chan writeResult, 1)
	req := writeRequest{
		data:     data,
		resultCh: resultCh,
	}

	select {
	case t.writeChan <- req:
	case <-time.After(t.writeTimeout):
		return 0, fmt.Errorf("write queue timeout")
	case <-t.stopChan:
		return 0, fmt.Errorf("transport closed")
	}

	select {
	case result := <-resultCh:
		return result.n, result.err
	case <-time.After(t.writeTimeout):
		return 0, fmt.Errorf("write timeout")
	case <-t.stopChan:
		return 0, fmt.Errorf("transport closed")
	}
}

// Close closes the serial transport
func (t *Transport) Close() error {
	t.mu.Lock()

	if !t.connected {
		t.mu.Unlock()
		return nil
	}

	t.connected = false

	// Close the underlying connection FIRST to unblock any Read() calls
	var closeErr error
	if t.connection != nil {
		closeErr = t.connection.Close()
		t.connection = nil
	}

	// Signal goroutines to stop
	close(t.stopChan)
	t.mu.Unlock()

	// Wait for goroutines to finish (they should exit now that connection is closed)
	t.wg.Wait()

	t.logger.Printf("Serial transport closed")
	return closeErr
}

// IsConnected returns true if the transport is connected
func (t *Transport) IsConnected() bool {
	t.mu.RLock()
	defer t.mu.RUnlock()

	if !t.connected || t.connection == nil {
		return false
	}

	return t.connection.IsConnected()
}
