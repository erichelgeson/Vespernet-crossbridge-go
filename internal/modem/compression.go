// VesperNet PPP Bridge
// Copyright (C) 2025 Christian "fogWraith" Bergman
//
// This program is free software: you can redistribute it and/or modify
// it under the terms of the GNU General Public License as published by
// the Free Software Foundation, version 3 of the License, or
// (at your option) any later version.

package modem

import (
	"bytes"
	"compress/zlib"
	"io"
	"log"
	"os"
	"sync"
)

// Compression prefix for compressed data
var compressionPrefix = []byte{0x1b, 0x43}

// Compression handles zlib compression/decompression
type Compression struct {
	enabled         bool
	level           int
	ratio           float64
	bytesCompressed int64
	bytesOriginal   int64
	logger          *log.Logger
	mu              sync.RWMutex
}

// NewCompression creates a new compression handler
func NewCompression() *Compression {
	return &Compression{
		enabled: false,
		level:   1,
		logger:  log.New(os.Stderr, "[compress] ", log.LstdFlags),
	}
}

// Enable enables compression at the specified level
func (c *Compression) Enable(level int) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.enabled = true
	if level < 1 {
		level = 1
	} else if level > 9 {
		level = 9
	}
	c.level = level
	c.logger.Printf("Compression enabled (level %d)", c.level)
}

// Disable disables compression
func (c *Compression) Disable() {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.enabled = false
	c.logger.Printf("Compression disabled")
}

// IsEnabled returns true if compression is enabled
func (c *Compression) IsEnabled() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.enabled
}

// Compress compresses data if compression is enabled and data is large enough
func (c *Compression) Compress(data []byte) ([]byte, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	// Don't compress small data or if disabled
	if !c.enabled || len(data) < 64 {
		return data, nil
	}

	var buf bytes.Buffer
	writer, err := zlib.NewWriterLevel(&buf, c.level)
	if err != nil {
		c.logger.Printf("Compression error: %v", err)
		return data, nil
	}

	_, err = writer.Write(data)
	if err != nil {
		writer.Close()
		c.logger.Printf("Compression error: %v", err)
		return data, nil
	}
	writer.Close()

	compressed := buf.Bytes()

	// Only use compression if it saves at least 20%
	if len(compressed) < int(float64(len(data))*0.8) {
		c.bytesOriginal += int64(len(data))
		c.bytesCompressed += int64(len(compressed))
		if c.bytesOriginal > 0 {
			c.ratio = (1.0 - float64(c.bytesCompressed)/float64(c.bytesOriginal)) * 100
		}

		// Prepend compression prefix
		result := make([]byte, len(compressionPrefix)+len(compressed))
		copy(result, compressionPrefix)
		copy(result[len(compressionPrefix):], compressed)
		return result, nil
	}

	return data, nil
}

// Decompress decompresses data if it has the compression prefix
func (c *Compression) Decompress(data []byte) ([]byte, error) {
	if len(data) < 3 {
		return data, nil
	}

	// Check for compression prefix
	if !bytes.HasPrefix(data, compressionPrefix) {
		return data, nil
	}

	compressedData := data[len(compressionPrefix):]

	reader, err := zlib.NewReader(bytes.NewReader(compressedData))
	if err != nil {
		c.logger.Printf("Decompression error: %v", err)
		return data, nil
	}
	defer reader.Close()

	decompressed, err := io.ReadAll(reader)
	if err != nil {
		c.logger.Printf("Decompression error: %v", err)
		return data, nil
	}

	c.logger.Printf("Decompressed %d -> %d bytes", len(compressedData), len(decompressed))
	return decompressed, nil
}

// Stats returns compression statistics
func (c *Compression) Stats() map[string]interface{} {
	c.mu.RLock()
	defer c.mu.RUnlock()

	return map[string]interface{}{
		"enabled":          c.enabled,
		"level":            c.level,
		"ratio":            c.ratio,
		"bytes_original":   c.bytesOriginal,
		"bytes_compressed": c.bytesCompressed,
	}
}
