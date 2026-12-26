package messaging

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"
	"qpass/internal/modules/queue/application"
	"qpass/internal/platform/config"
	"qpass/internal/platform/realtime"
)

const filter = "qpass.branch.>"

type Service struct {
	live                           chan application.QueueNotification
	overflow                       atomic.Int64
	resync                         atomic.Bool
	local                          atomic.Int64
	publishTime                    atomic.Int64
	boundary                       time.Time
	db                             *pgxpool.Pool
	cfg                            config.Messaging
	log                            *slog.Logger
	hub                            *realtime.Hub
	connected, ready               atomic.Bool
	published, failures, dbErrors  atomic.Int64
	received, rejected, duplicates atomic.Int64
	redelivered, lag, delay        atomic.Int64
	shadow, stale, broadcast       atomic.Int64
	revisions                      map[string]int64
}

func New(db *pgxpool.Pool, c config.Messaging, log *slog.Logger, h *realtime.Hub) *Service {
	return &Service{live: make(chan application.QueueNotification, 1024), db: db, cfg: c, log: log, hub: h, revisions: map[string]int64{}}
}

func (s *Service) Run(ctx context.Context) {
	if s.cfg.Mode != "jetstream" {
		if s.cfg.Mode != "shadow" {
			s.deliverLocal(ctx)
			return
		}
		done := make(chan struct{})
		go func() { defer close(done); s.deliverLocal(ctx) }()
		defer func() { <-done }()
	}
	for attempt := 1; ctx.Err() == nil; attempt++ {
		start := time.Now()
		s.session(ctx)
		if ctx.Err() != nil {
			return
		}
		if time.Since(start) > time.Minute {
			attempt = 1
		}
		s.log.Warn("messaging.unavailable", "attempt", attempt)
		select {
		case <-ctx.Done():
			return
		case <-time.After(backoff(min(attempt, 5))):
		}
	}
}

func (s *Service) session(parent context.Context) {
	c := s.cfg
	ctx, stop := context.WithCancel(parent)
	defer stop()
	nc, err := nats.Connect(c.URL, nats.Name("qpass"), nats.UserInfo("qpass", c.Password),
		nats.Timeout(c.Connect), nats.PingInterval(5*time.Second), nats.MaxPingsOutstanding(2), nats.ReconnectBufSize(0), nats.NoReconnect(),
		// Reconnect in Run, so every connection establishes a fresh snapshot boundary.
		nats.DisconnectErrHandler(func(_ *nats.Conn, _ error) {
			if ctx.Err() == nil {
				s.log.Warn("nats.disconnected")
				stop()
			}
		}),
		nats.ErrorHandler(func(_ *nats.Conn, _ *nats.Subscription, _ error) { s.log.Warn("nats.async_error") }))
	if err != nil {
		return
	}
	defer func() { stop(); nc.Close() }()
	s.connected.Store(nc.IsConnected())
	defer s.connected.Store(false)
	js, err := jetstream.New(nc)
	if err != nil {
		return
	}
	setup, end := context.WithTimeout(ctx, c.Connect)
	defer end()
	// On startup or re-subscription, prior operations belong to snapshot recovery.
	if err := s.db.QueryRow(setup, "SELECT clock_timestamp()").Scan(&s.boundary); err != nil {
		return
	}
	// Create is intentionally non-updating. An incompatible stream needs operator review.
	stream, err := js.CreateStream(setup, jetstream.StreamConfig{
		Name: c.Stream, Subjects: []string{filter},
		Storage: jetstream.FileStorage, Retention: jetstream.LimitsPolicy, Replicas: c.Replicas,
		MaxAge: c.Age, MaxBytes: c.Bytes, Duplicates: c.Window, MaxMsgSize: 65536})
	if err != nil {
		s.log.Error("nats.stream.setup_failed")
		return
	}
	consumer, err := stream.CreateConsumer(setup, jetstream.ConsumerConfig{
		FilterSubject: filter, DeliverPolicy: jetstream.DeliverNewPolicy,
		AckPolicy: jetstream.AckExplicitPolicy, AckWait: c.Ack, MaxDeliver: 5,
		MaxAckPending: 128, InactiveThreshold: time.Minute})
	if err != nil {
		s.log.Error("nats.consumer.setup_failed")
		return
	}
	end()
	s.ready.Store(true)
	defer s.ready.Store(false)
	s.log.Info("messaging.ready", "mode", c.Mode, "consumer", consumer.CachedInfo().Name)
	if c.Mode == "jetstream" {
		s.hub.Reconcile()
	}
	var wg sync.WaitGroup
	for range c.Workers {
		wg.Go(func() { s.work(ctx, js) })
	}
	defer func() {
		stop()
		wg.Wait()
		if nc.IsConnected() {
			drain, done := context.WithTimeout(context.Background(), time.Second)
			defer done()
			_ = nc.FlushWithContext(drain)
		}
	}()
	nextCheck := time.Now()
	for ctx.Err() == nil && !nc.IsClosed() {
		if time.Now().After(nextCheck) {
			check, cancel := context.WithTimeout(ctx, 3*time.Second)
			info, err := consumer.Info(check)
			if err == nil {
				s.lag.Store(int64(info.NumPending) + int64(info.NumAckPending))
				s.cleanup(check)
			}
			cancel()
			if err != nil && nc.IsConnected() {
				return
			}
			nextCheck = time.Now().Add(10 * time.Second)
		}
		msg, err := consumer.Next(jetstream.FetchMaxWait(time.Second))
		if errors.Is(err, nats.ErrTimeout) {
			continue
		}
		if err != nil {
			return
		}
		if ctx.Err() == nil {
			s.receive(ctx, msg)
		}
	}
}

// Direct selects the post-commit path. JetStream has no direct broadcaster.
func (s *Service) Direct() application.EventPublisher {
	if s.cfg.Mode == "jetstream" {
		return nil
	}
	return localPublisher{s}
}

type localPublisher struct{ s *Service }

func (p localPublisher) Publish(ctx context.Context, n application.QueueNotification) error {
	select {
	case p.s.live <- n:
		return nil
	default:
		p.s.overflow.Add(1)
		p.s.resync.Store(true)
		return errors.New("local delivery queue full")
	}
}

func (s *Service) deliverLocal(ctx context.Context) {
	publisher := realtime.Publisher{Hub: s.hub}
	for {
		select {
		case <-ctx.Done():
			return
		case n := <-s.live:
			if err := publisher.Publish(ctx, n); err != nil {
				s.log.Warn("local.delivery.failed", "event_id", n.EventID)
				s.resync.Store(true)
			} else {
				s.local.Add(1)
			}
			if s.resync.Swap(false) {
				s.hub.Reconcile()
			}
		}
	}
}
