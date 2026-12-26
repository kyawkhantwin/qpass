package config

import (
	"errors"
	"net/url"
	"regexp"
	"strings"
	"time"
)

type Messaging struct {
	Mode     string        `env:"REALTIME_TRANSPORT" envDefault:"local"`
	Epoch    string        `env:"REALTIME_EPOCH"`
	URL      string        `env:"NATS_URL" envDefault:"nats://nats:4222"`
	Password string        `env:"NATS_PASSWORD"`
	Stream   string        `env:"NATS_STREAM" envDefault:"QPASS_EVENTS"`
	Replicas int           `env:"NATS_REPLICAS" envDefault:"1"`
	Age      time.Duration `env:"NATS_MAX_AGE" envDefault:"72h"`
	Bytes    int64         `env:"NATS_MAX_BYTES" envDefault:"1073741824"`
	Window   time.Duration `env:"NATS_DUPLICATES" envDefault:"2m"`
	Connect  time.Duration `env:"NATS_CONNECT_TIMEOUT" envDefault:"5s"`
	Timeout  time.Duration `env:"NATS_PUBLISH_TIMEOUT" envDefault:"5s"`
	Ack      time.Duration `env:"NATS_ACK_WAIT" envDefault:"15s"`
	Workers  int           `env:"OUTBOX_WORKERS" envDefault:"2"`
	Batch    int           `env:"OUTBOX_BATCH_SIZE" envDefault:"32"`
	Poll     time.Duration `env:"OUTBOX_POLL_INTERVAL" envDefault:"250ms"`
	Attempts int           `env:"OUTBOX_MAX_ATTEMPTS" envDefault:"20"`
	Retain   time.Duration `env:"OUTBOX_RETENTION" envDefault:"168h"`
}

func (m Messaging) Validate() error {
	if m.Mode == "local" || m.Mode == "" {
		return nil
	}
	invalid := errors.New("invalid realtime mode, epoch, credentials or limits")
	name := regexp.MustCompile("^[A-Za-z0-9_-]{1,64}$")
	if (m.Mode != "shadow" && m.Mode != "jetstream") || (m.Mode == "jetstream" && !name.MatchString(m.Epoch)) || !name.MatchString(m.Stream) || len(m.Password) < 16 {
		return invalid
	}
	for _, raw := range strings.Split(m.URL, ",") {
		u, err := url.Parse(raw)
		if err != nil || u.Hostname() == "" || u.User != nil || (u.Scheme != "nats" && u.Scheme != "tls") || u.RawQuery != "" || u.Path != "" {
			return invalid
		}
	}
	if (m.Replicas != 1 && m.Replicas != 3 && m.Replicas != 5) ||
		m.Bytes < 65536 || m.Window < time.Second || m.Age < m.Window || m.Retain < time.Minute || m.Ack < time.Second ||
		m.Connect < time.Millisecond || m.Connect > 30*time.Second ||
		m.Timeout < time.Millisecond || m.Timeout > 30*time.Second ||
		m.Workers < 1 || m.Workers > 32 || m.Batch < 1 || m.Batch > 500 ||
		m.Poll < 20*time.Millisecond || m.Poll > time.Minute || m.Attempts < 1 || m.Attempts > 100 {
		return invalid
	}
	return nil
}
