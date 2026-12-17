// Package audit distributes request events to registered observers.
package audit

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"sync"
	"time"

	"go.uber.org/zap"
)

// Event описывает успешное создание ссылки (shorten) или переход по ней (follow).
// TS хранит Unix-время в секундах, URL — оригинальный адрес.
// Пустой UserID опускается при сериализации JSON.
type Event struct {
	TS     int64  `json:"ts"`
	Action string `json:"action"`
	UserID string `json:"user_id,omitempty"`
	URL    string `json:"url"`
}

// Observer принимает событие аудита; ошибка доставки возвращается издателю.
// Реализация должна поддерживать конкурентные вызовы Update.
type Observer interface {
	// Update принимает событие аудита с контекстом доставки.
	Update(context.Context, Event) error
}

const queueSize = 256

type delivery struct {
	ctx   context.Context
	event Event
}

// Publisher доставляет события каждому наблюдателю через отдельную очередь.
type Publisher struct {
	mu      sync.RWMutex
	queues  []chan delivery
	workers sync.WaitGroup
}

// NewPublisher запускает по одному обработчику на наблюдателя.
// После завершения публикации вызовите Close.
func NewPublisher(logg *zap.Logger, observers ...Observer) *Publisher {
	if logg == nil {
		logg = zap.NewNop()
	}
	p := &Publisher{}
	for _, observer := range observers {
		queue := make(chan delivery, queueSize)
		p.queues = append(p.queues, queue)
		p.workers.Go(func() {
			for d := range queue {
				if err := observer.Update(d.ctx, d.event); err != nil {
					logg.Error("audit delivery failed", zap.Error(err))
				}
			}
		})
	}
	return p
}

// Notify пропускает переполненные очереди, не ожидая освобождения места.
// Завершение исходного запроса не отменяет доставку.
func (p *Publisher) Notify(ctx context.Context, event Event) {
	d := delivery{ctx: context.WithoutCancel(ctx), event: event}
	p.mu.RLock()
	defer p.mu.RUnlock()
	for _, queue := range p.queues {
		select {
		case queue <- d:
		default:
		}
	}
}

// Close прекращает приём событий и ждёт обработки очередей.
func (p *Publisher) Close() {
	p.mu.Lock()
	for _, queue := range p.queues {
		close(queue)
	}
	p.queues = nil
	p.mu.Unlock()
	p.workers.Wait()
}

// FileObserver последовательно добавляет JSON-события в файл аудита.
// Запись и закрытие защищены мьютексом.
type FileObserver struct {
	mu   sync.Mutex
	file *os.File
}

// NewFileObserver открывает или создаёт файл в режиме добавления.
// Новый файл получает права 0600. После работы необходимо вызвать Close.
func NewFileObserver(path string) (*FileObserver, error) {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
	if err != nil {
		return nil, fmt.Errorf("open audit file: %w", err)
	}
	return &FileObserver{file: file}, nil
}

// Update добавляет событие в конец файла отдельной строкой JSON.
// Контекст не используется для отмены файловой записи.
func (o *FileObserver) Update(_ context.Context, event Event) error {
	data, err := json.Marshal(event)
	if err != nil {
		return err
	}
	data = append(data, '\n')
	o.mu.Lock()
	_, err = o.file.Write(data)
	o.mu.Unlock()
	return err
}

// Close закрывает файл аудита. Вызывается после завершения отправки событий.
func (o *FileObserver) Close() error {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.file.Close()
}

// HTTPObserver отправляет события JSON-запросами POST удалённому приёмнику.
type HTTPObserver struct {
	url    string
	client *http.Client
}

// NewHTTPObserver создаёт приёмник для абсолютного HTTP(S) URL.
// Таймаут каждой попытки — пять секунд. Перенаправления отключены.
func NewHTTPObserver(endpoint string) (*HTTPObserver, error) {
	parsed, err := url.Parse(endpoint)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return nil, fmt.Errorf("audit URL must be an absolute HTTP or HTTPS URL")
	}
	return &HTTPObserver{url: endpoint, client: &http.Client{
		Timeout:       5 * time.Second,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse },
	}}, nil
}

// Update отправляет событие методом POST с Content-Type application/json.
// При сетевой ошибке или ответе 5xx повторяет запрос через 100 и 200 мс.
func (o *HTTPObserver) Update(ctx context.Context, event Event) error {
	body, err := json.Marshal(event)
	if err != nil {
		return err
	}
	const maxAttempts = 3
	for attempt := 1; ; attempt++ {
		retry, err := o.send(ctx, body)
		if !retry || attempt == maxAttempts {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(100 * time.Millisecond << (attempt - 1)):
		}
	}
}

func (o *HTTPObserver) send(ctx context.Context, body []byte) (bool, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, o.url, bytes.NewReader(body))
	if err != nil {
		return false, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := o.client.Do(req)
	if err != nil {
		return true, err
	}
	// The response status determines delivery success; closing its read-only body
	// must not replace that result with a transport cleanup error.
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return resp.StatusCode >= 500 && resp.StatusCode < 600, fmt.Errorf("audit server returned status %d", resp.StatusCode)
	}
	return false, nil
}
