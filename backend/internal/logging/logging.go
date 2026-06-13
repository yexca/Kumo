package logging

import (
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"
)

type Logger struct {
	mu    sync.Mutex
	files []*os.File
	app   *log.Logger
	auth  *log.Logger
}

func New(dir string) (*Logger, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	appFile, err := dailyFile(dir, "app")
	if err != nil {
		return nil, err
	}
	authFile, err := dailyFile(dir, "auth")
	if err != nil {
		appFile.Close()
		return nil, err
	}
	appWriter := io.MultiWriter(os.Stdout, appFile)
	authWriter := io.MultiWriter(os.Stdout, authFile)
	return &Logger{
		files: []*os.File{appFile, authFile},
		app:   log.New(appWriter, "app ", log.LstdFlags|log.LUTC|log.Lmsgprefix),
		auth:  log.New(authWriter, "auth ", log.LstdFlags|log.LUTC|log.Lmsgprefix),
	}, nil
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
	for _, f := range l.files {
		_ = f.Close()
	}
}

func dailyFile(dir, category string) (*os.File, error) {
	name := fmt.Sprintf("%s-%s.log", category, time.Now().UTC().Format("2006-01-02"))
	return os.OpenFile(filepath.Join(dir, name), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
}
