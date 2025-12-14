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
	"net"
	"os"
	"sync"
	"time"
)

// TCPSocketConnection wraps a TCP socket as a serial connection
type TCPSocketConnection struct {
	host         string
	port         int
	readTimeout  time.Duration
	writeTimeout time.Duration
	conn         net.Conn
	logger       *log.Logger
	mu           sync.Mutex
	closed       bool
}

// NewTCPSocketConnection creates a new TCP socket connection
func NewTCPSocketConnection(host string, port int, readTimeout, writeTimeout time.Duration) (*TCPSocketConnection, error) {
	t := &TCPSocketConnection{
		host:         host,
		port:         port,
		readTimeout:  readTimeout,
		writeTimeout: writeTimeout,
		logger:       log.New(os.Stderr, "[tcp-serial] ", log.LstdFlags),
	}

	if err := t.connect(); err != nil {
		return nil, err
	}

	return t, nil
}

func (t *TCPSocketConnection) connect() error {
	addr := fmt.Sprintf("%s:%d", t.host, t.port)
	conn, err := net.DialTimeout("tcp", addr, 30*time.Second)
	if err != nil {
		return fmt.Errorf("failed to connect to TCP socket %s: %w", addr, err)
	}

	t.conn = conn
	t.logger.Printf("TCP socket serial connection opened: %s", addr)

	return nil
}

// Read reads data from the TCP socket
func (t *TCPSocketConnection) Read(size int) ([]byte, error) {
	t.mu.Lock()
	defer t.mu.Unlock()

	if t.conn == nil || t.closed {
		return nil, nil
	}

	// Set read deadline
	t.conn.SetReadDeadline(time.Now().Add(t.readTimeout))

	buf := make([]byte, size)
	n, err := t.conn.Read(buf)
	if err != nil {
		// Check for timeout (not an error, just no data)
		if netErr, ok := err.(net.Error); ok && netErr.Timeout() {
			return nil, nil
		}
		// Connection closed by remote
		if err.Error() == "EOF" {
			t.logger.Printf("TCP socket connection closed by remote")
			t.closeInternal()
			return nil, nil
		}
		// Check for connection reset (Windows errno 10054)
		t.logger.Printf("TCP socket connection error: %v", err)
		t.closeInternal()
		return nil, nil
	}

	if n == 0 {
		return nil, nil
	}

	return buf[:n], nil
}

// Write writes data to the TCP socket
func (t *TCPSocketConnection) Write(data []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()

	if t.conn == nil || t.closed {
		return 0, nil
	}

	// Set write deadline
	t.conn.SetWriteDeadline(time.Now().Add(t.writeTimeout))

	n, err := t.conn.Write(data)
	if err != nil {
		if netErr, ok := err.(net.Error); ok && netErr.Timeout() {
			t.logger.Printf("TCP socket write timeout after %v", t.writeTimeout)
			return 0, nil
		}
		t.logger.Printf("TCP socket write error: %v", err)
		t.closeInternal()
		return 0, nil
	}

	return n, nil
}

// Flush is a no-op for TCP sockets
func (t *TCPSocketConnection) Flush() error {
	return nil
}

// Close closes the TCP socket
func (t *TCPSocketConnection) Close() error {
	t.mu.Lock()
	defer t.mu.Unlock()

	return t.closeInternal()
}

func (t *TCPSocketConnection) closeInternal() error {
	if t.conn != nil && !t.closed {
		err := t.conn.Close()
		t.closed = true
		t.conn = nil
		t.logger.Printf("TCP socket serial connection closed")
		return err
	}
	return nil
}

// IsConnected returns true if the connection is open
func (t *TCPSocketConnection) IsConnected() bool {
	t.mu.Lock()
	defer t.mu.Unlock()

	if t.conn == nil || t.closed {
		return false
	}

	// Try to peek at the connection to check if it's still alive
	t.conn.SetReadDeadline(time.Now().Add(1 * time.Millisecond))
	one := make([]byte, 1)
	_, err := t.conn.Read(one)
	t.conn.SetReadDeadline(time.Time{}) // Clear deadline

	if err != nil {
		if netErr, ok := err.(net.Error); ok && netErr.Timeout() {
			// Timeout is fine, connection is still alive
			return true
		}
		// Any other error means connection is dead
		return false
	}

	return true
}
