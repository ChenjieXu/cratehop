package logger

import (
	"fmt"
	"os"
	"sync"
	"time"
)

type LogLevel int

const (
	DEBUG LogLevel = iota
	INFO
	WARN
	ERROR
)

const defaultMaxEntries = 1000

type LogEntry struct {
	Level     string `json:"level"`
	Message   string `json:"message"`
	Timestamp string `json:"timestamp"`
}

// Logger uses a ring buffer to store log entries, avoiding O(n) slice shifting on eviction.
type Logger struct {
	level      LogLevel
	entries    []LogEntry
	head       int // next write position
	count      int // number of entries currently in the buffer
	maxEntries int
	mu         sync.RWMutex
	file       *os.File
	onLog      func(level, message, timestamp string)
}

func NewLogger(level LogLevel) *Logger {
	return &Logger{
		level:      level,
		entries:    make([]LogEntry, defaultMaxEntries),
		head:       0,
		count:      0,
		maxEntries: defaultMaxEntries,
	}
}

// SetMaxEntries configures the maximum number of log entries to retain.
// Note: this resets the buffer.
func (l *Logger) SetMaxEntries(n int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if n > 0 {
		l.maxEntries = n
		l.entries = make([]LogEntry, n)
		l.head = 0
		l.count = 0
	}
}

func (l *Logger) SetLevel(level LogLevel) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.level = level
}

func (l *Logger) SetOutput(path string) error {
	l.mu.Lock()
	defer l.mu.Unlock()

	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
	if err != nil {
		return fmt.Errorf("failed to open log file: %w", err)
	}

	if l.file != nil {
		l.file.Close()
	}
	l.file = f
	return nil
}

func (l *Logger) SetLogCallback(fn func(level, message, timestamp string)) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.onLog = fn
}

func (l *Logger) log(level LogLevel, format string, args ...interface{}) {
	l.mu.Lock()

	if level < l.level {
		l.mu.Unlock()
		return
	}

	message := fmt.Sprintf(format, args...)
	timestamp := time.Now().Format(time.RFC3339)
	levelStr := levelString(level)

	entry := LogEntry{
		Level:     levelStr,
		Message:   message,
		Timestamp: timestamp,
	}

	// Ring buffer write: O(1) instead of O(n) slice shifting
	l.entries[l.head] = entry
	l.head = (l.head + 1) % l.maxEntries
	if l.count < l.maxEntries {
		l.count++
	}

	if l.file != nil {
		fmt.Fprintf(l.file, "[%s] %s %s\n", levelStr, timestamp, message)
	}

	callback := l.onLog
	l.mu.Unlock()

	if callback != nil {
		callback(levelStr, message, timestamp)
	}
}

func (l *Logger) Debug(format string, args ...interface{}) {
	l.log(DEBUG, format, args...)
}

func (l *Logger) Info(format string, args ...interface{}) {
	l.log(INFO, format, args...)
}

func (l *Logger) Warn(format string, args ...interface{}) {
	l.log(WARN, format, args...)
}

func (l *Logger) Error(format string, args ...interface{}) {
	l.log(ERROR, format, args...)
}

// GetEntries returns all log entries in chronological order.
// This linearizes the ring buffer, allocating a new slice on each call.
// Acceptable since the frontend already buffers logs locally and this is called infrequently.
func (l *Logger) GetEntries() []LogEntry {
	l.mu.RLock()
	defer l.mu.RUnlock()

	entries := make([]LogEntry, l.count)
	if l.count < l.maxEntries {
		// Buffer not yet full: entries are from index 0 to head-1
		copy(entries, l.entries[:l.count])
	} else {
		// Buffer full: oldest entry is at head, wrap around
		copy(entries, l.entries[l.head:])
		copy(entries[l.maxEntries-l.head:], l.entries[:l.head])
	}
	return entries
}

func (l *Logger) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()

	if l.file != nil {
		err := l.file.Close()
		l.file = nil
		return err
	}
	return nil
}

func levelString(level LogLevel) string {
	switch level {
	case DEBUG:
		return "DEBUG"
	case INFO:
		return "INFO"
	case WARN:
		return "WARN"
	case ERROR:
		return "ERROR"
	default:
		return "UNKNOWN"
	}
}
