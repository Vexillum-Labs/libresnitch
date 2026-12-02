package logger

import (
	"fmt"
	"log"
	"os"
	"strings"
)

type Level int

const (
	LevelDebug Level = iota
	LevelInfo
	LevelWarn
	LevelError
)

type Logger struct {
	level  Level
	logger *log.Logger
}

func New(level string) *Logger {
	l := LevelInfo
	switch strings.ToLower(level) {
	case "debug":
		l = LevelDebug
	case "warn":
		l = LevelWarn
	case "error":
		l = LevelError
	}

	return &Logger{
		level:  l,
		logger: log.New(os.Stderr, "[libresnitch] ", log.LstdFlags),
	}
}

func (l *Logger) Debug(format string, args ...any) {
	if l.level <= LevelDebug {
		l.logger.Printf("DEBUG "+format, args...)
	}
}

func (l *Logger) Info(format string, args ...any) {
	if l.level <= LevelInfo {
		l.logger.Printf("INFO  "+format, args...)
	}
}

func (l *Logger) Warn(format string, args ...any) {
	if l.level <= LevelWarn {
		l.logger.Printf("WARN  "+format, args...)
	}
}

func (l *Logger) Error(format string, args ...any) {
	if l.level <= LevelError {
		l.logger.Printf("ERROR "+format, args...)
		fmt.Fprintf(os.Stderr, format+"\n", args...)
	}
}
