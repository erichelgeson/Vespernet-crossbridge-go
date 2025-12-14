// VesperNet PPP Bridge
// Copyright (C) 2025 Christian "fogWraith" Bergman
//
// This program is free software: you can redistribute it and/or modify
// it under the terms of the GNU General Public License as published by
// the Free Software Foundation, version 3 of the License, or
// (at your option) any later version.

package bridge

import (
	"fmt"
	"log"
	"net"
	"os"
	"sync"
	"time"

	"github.com/fogWraith/crossbridge-go/internal/config"
)

// SocketTransport handles TCP connection to VesperNet server
type SocketTransport struct {
	config    *config.BridgeConfig
	conn      net.Conn
	connected bool
	logger    *log.Logger
	mu        sync.RWMutex
}

// NewSocketTransport creates a new socket transport
func NewSocketTransport(cfg *config.BridgeConfig) *SocketTransport {
	return &SocketTransport{
		config: cfg,
		logger: log.New(os.Stderr, "[socket] ", log.LstdFlags),
	}
}

// Connect establishes a TCP connection to the server
func (s *SocketTransport) Connect(host string, port int) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	addr := fmt.Sprintf("%s:%d", host, port)
	s.logger.Printf("Connecting to %s", addr)

	conn, err := net.DialTimeout("tcp", addr, 30*time.Second)
	if err != nil {
		return fmt.Errorf("connection to %s failed: %w", addr, err)
	}

	s.conn = conn
	s.connected = true
	s.logger.Printf("Connected to %s", addr)

	return nil
}

// Read reads data from the socket with timeout
func (s *SocketTransport) Read(size int) ([]byte, error) {
	s.mu.RLock()
	conn := s.conn
	connected := s.connected
	s.mu.RUnlock()

	if !connected || conn == nil {
		return nil, fmt.Errorf("transport not connected")
	}

	if size <= 0 {
		size = s.config.BufferSize
	}

	// Set read timeout
	readTimeout := time.Duration(s.config.ReadTimeout * float64(time.Second))
	conn.SetReadDeadline(time.Now().Add(readTimeout))

	buf := make([]byte, size)
	n, err := conn.Read(buf)
	if err != nil {
		// Check for timeout (not an error, just no data)
		if netErr, ok := err.(net.Error); ok && netErr.Timeout() {
			return nil, nil
		}
		// Connection closed
		if err.Error() == "EOF" {
			s.mu.Lock()
			s.connected = false
			s.mu.Unlock()
			s.logger.Printf("Remote connection closed")
			return nil, nil
		}
		s.logger.Printf("Socket read error: %v", err)
		s.mu.Lock()
		s.connected = false
		s.mu.Unlock()
		return nil, err
	}

	if n == 0 {
		return nil, nil
	}

	return buf[:n], nil
}

// Write writes data to the socket
func (s *SocketTransport) Write(data []byte) (int, error) {
	s.mu.RLock()
	conn := s.conn
	connected := s.connected
	s.mu.RUnlock()

	if !connected || conn == nil {
		return 0, fmt.Errorf("transport not connected")
	}

	writeTimeout := time.Duration(s.config.WriteTimeout * float64(time.Second))

	// Handle large writes in chunks
	if len(data) < 8192 {
		conn.SetWriteDeadline(time.Now().Add(writeTimeout))
		n, err := conn.Write(data)
		if err != nil {
			s.logger.Printf("Socket write error: %v", err)
			s.mu.Lock()
			s.connected = false
			s.mu.Unlock()
			return n, err
		}
		return n, nil
	}

	// Chunked write for large data
	chunkSize := 8192
	bytesWritten := 0

	for i := 0; i < len(data); i += chunkSize {
		end := i + chunkSize
		if end > len(data) {
			end = len(data)
		}
		chunk := data[i:end]

		conn.SetWriteDeadline(time.Now().Add(writeTimeout))
		n, err := conn.Write(chunk)
		if err != nil {
			if netErr, ok := err.(net.Error); ok && netErr.Timeout() {
				// Retry with longer timeout
				conn.SetWriteDeadline(time.Now().Add(writeTimeout * 2))
				n, err = conn.Write(chunk)
				if err != nil {
					return bytesWritten, fmt.Errorf("write timeout on transfer")
				}
			} else {
				s.logger.Printf("Socket write error: %v", err)
				s.mu.Lock()
				s.connected = false
				s.mu.Unlock()
				return bytesWritten, err
			}
		}
		bytesWritten += n
	}

	return bytesWritten, nil
}

// Close closes the socket connection
func (s *SocketTransport) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.conn != nil {
		err := s.conn.Close()
		s.conn = nil
		s.connected = false
		s.logger.Printf("Socket transport closed")
		return err
	}

	return nil
}

// IsConnected returns true if connected to the server
func (s *SocketTransport) IsConnected() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return s.connected && s.conn != nil
}
