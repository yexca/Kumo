package logging

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"
)

type Logger struct {
	mu      sync.Mutex
	writers map[string]*dailyWriter
	app     *log.Logger
	auth    *log.Logger
}

func New(dir string) (*Logger, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	logger := &Logger{writers: map[string]*dailyWriter{}}
	appWriter := logger.writer(dir, "app")
	authWriter := logger.writer(dir, "auth")
	logger.app = log.New(io.MultiWriter(os.Stdout, appWriter), "app ", log.LstdFlags|log.LUTC|log.Lmsgprefix)
	logger.auth = log.New(io.MultiWriter(os.Stdout, authWriter), "auth ", log.LstdFlags|log.LUTC|log.Lmsgprefix)
	return logger, nil
}

func (l *Logger) App() *log.Logger {
	return l.app
}

func (l *Logger) Auth() *log.Logger {
	return l.auth
}

func (l *Logger) Close() {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, writer := range l.writers {
		_ = writer.close()
	}
}

func (l *Logger) JSONL(category string, value any) error {
	bytes, err := json.Marshal(value)
	if err != nil {
		return err
	}
	bytes = append(bytes, '\n')
	_, err = l.writer("", category).Write(bytes)
	return err
}

func (l *Logger) writer(dir, category string) *dailyWriter {
	l.mu.Lock()
	defer l.mu.Unlock()
	if writer, ok := l.writers[category]; ok {
		return writer
	}
	if dir == "" {
		for _, writer := range l.writers {
			dir = writer.dir
			break
		}
	}
	writer := &dailyWriter{dir: dir, category: category}
	l.writers[category] = writer
	return writer
}

type dailyWriter struct {
	mu       sync.Mutex
	dir      string
	category string
	date     string
	file     *os.File
}

func (w *dailyWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if err := w.rotateLocked(); err != nil {
		return 0, err
	}
	return w.file.Write(p)
}

func (w *dailyWriter) close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.file == nil {
		return nil
	}
	err := w.file.Close()
	w.file = nil
	return err
}

func (w *dailyWriter) rotateLocked() error {
	date := time.Now().UTC().Format("2006-01-02")
	if w.file != nil && w.date == date {
		return nil
	}
	if w.file != nil {
		_ = w.file.Close()
		w.file = nil
	}
	if err := os.MkdirAll(w.dir, 0o755); err != nil {
		return err
	}
	file, err := os.OpenFile(filepath.Join(w.dir, fmt.Sprintf("%s-%s.log", w.category, date)), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	w.file = file
	w.date = date
	return nil
}
