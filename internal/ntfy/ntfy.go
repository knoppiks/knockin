// Package ntfy sends notifications to a topic of an ntfy server.
package ntfy

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const (
	sendTimeout = 10 * time.Second
	longestWait = 10 // Notifications that are open at the same time.
	title       = "New admission"
)

// Config names the topic.
type Config struct {
	URL   string
	Token string // Empty: the topic needs none.
}

// Notifier sends each notification once, in the background.
type Notifier struct {
	config Config
	client *http.Client
	logger *slog.Logger
	ctx    context.Context // Ends when Close gives up.
	cancel context.CancelFunc
	slots  chan struct{}
	open   sync.WaitGroup
}

// New returns a Notifier. Call Close at the end.
func New(config Config, logger *slog.Logger) *Notifier {
	ctx, cancel := context.WithCancel(context.Background())
	return &Notifier{
		config: config,
		client: &http.Client{
			Timeout: sendTimeout,
			// A redirect could send the token and the message to another host.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
		logger: logger,
		ctx:    ctx,
		cancel: cancel,
		slots:  make(chan struct{}, longestWait),
	}
}

// Send returns at once. If the notification fails, the log has the reason. Do not call it
// after Close.
func (n *Notifier) Send(message string) {
	select {
	case n.slots <- struct{}{}:
	default:
		n.logger.Warn("dropped a notification: too many are open")
		return
	}
	n.open.Go(func() {
		defer func() { <-n.slots }()
		if err := n.post(message); err != nil {
			n.logger.Warn("cannot send a notification", "error", err)
		}
	})
}

// Close waits for the open notifications, and cancels them when ctx ends.
func (n *Notifier) Close(ctx context.Context) {
	stop := context.AfterFunc(ctx, n.cancel)
	defer stop()
	n.open.Wait()
	n.cancel()
}

func (n *Notifier) post(message string) error {
	request, err := http.NewRequestWithContext(n.ctx, http.MethodPost, n.config.URL, strings.NewReader(message))
	if err != nil {
		return withoutURL(err)
	}
	request.Header.Set("Content-Type", "text/plain; charset=utf-8")
	request.Header.Set("Title", title)
	if n.config.Token != "" {
		request.Header.Set("Authorization", "Bearer "+n.config.Token)
	}
	response, err := n.client.Do(request)
	if err != nil {
		return withoutURL(err)
	}
	_ = response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("the ntfy server answered %s", response.Status)
	}
	return nil
}

// withoutURL keeps the topic out of the log: on a public server, it is like a password.
func withoutURL(err error) error {
	var urlError *url.Error
	if errors.As(err, &urlError) {
		return urlError.Err
	}
	return err
}
