package realtime

import (
	"context"
	"sync"
	"sync/atomic"

	"github.com/coder/websocket"
	"qpass/internal/shared/identity"
)

type Client struct {
	ID        string
	ActorID   string
	BranchID  string
	Room      string
	Principal identity.Principal
	Send      chan []byte
	Conn      *websocket.Conn
	cancel    context.CancelFunc
	onSlow    func()
	closeOnce sync.Once
}

func (c *Client) closeSend() {
	c.closeOnce.Do(func() {
		close(c.Send)
	})
}

type Hub struct {
	Dropped      atomic.Int64
	mu           sync.RWMutex
	rooms        map[string]map[*Client]struct{}
	branchCounts map[string]int
	clients      map[*Client]struct{}
	maxPerBranch int
	stopped      bool
	wg           sync.WaitGroup
}

func NewHub(maxPerBranch int) *Hub {
	if maxPerBranch <= 0 {
		maxPerBranch = 100
	}
	return &Hub{
		rooms:        make(map[string]map[*Client]struct{}),
		branchCounts: make(map[string]int),
		clients:      make(map[*Client]struct{}),
		maxPerBranch: maxPerBranch,
	}
}

// Register adds client to its branch room unless the hub is stopped or branch capacity is reached.
func (h *Hub) Register(client *Client) bool {
	h.mu.Lock()
	defer h.mu.Unlock()

	if h.stopped || h.branchCounts[client.BranchID] >= h.maxPerBranch {
		return false
	}
	if h.rooms[client.Room] == nil {
		h.rooms[client.Room] = make(map[*Client]struct{})
	}
	h.rooms[client.Room][client] = struct{}{}
	h.clients[client] = struct{}{}
	h.branchCounts[client.BranchID]++
	return true
}

// Unregister removes client from its room and closes its outbound channel exactly once.
func (h *Hub) Unregister(client *Client) {
	h.mu.Lock()
	defer h.mu.Unlock()

	if _, tracked := h.clients[client]; !tracked {
		return
	}
	delete(h.clients, client)
	if room := h.rooms[client.Room]; room != nil {
		delete(room, client)
		if len(room) == 0 {
			delete(h.rooms, client.Room)
		}
	}
	if h.branchCounts[client.BranchID] > 1 {
		h.branchCounts[client.BranchID]--
	} else {
		delete(h.branchCounts, client.BranchID)
	}
	client.closeSend()
}

// Broadcast queues an immutable message to all clients in room and evicts slow consumers.
func (h *Hub) Broadcast(room string, payload []byte) {
	h.mu.RLock()
	var slow []*Client
	for c := range h.rooms[room] {
		select {
		case c.Send <- payload:
		default:
			slow = append(slow, c)
		}
	}
	h.mu.RUnlock()

	for _, c := range slow {
		h.Dropped.Add(1)
		h.Unregister(c)
		if c.onSlow != nil {
			c.onSlow()
		}
		if c.cancel != nil {
			c.cancel()
		}
		if c.Conn != nil {
			_ = c.Conn.CloseNow()
		}
	}
}

// StopAccepting prevents new WebSocket clients from registering during shutdown.
func (h *Hub) StopAccepting() {
	h.mu.Lock()
	h.stopped = true
	h.mu.Unlock()
}

// Shutdown stops new registrations, closes active connections, and waits for worker goroutines.
func (h *Hub) Shutdown(ctx context.Context) {
	h.mu.Lock()
	h.stopped = true
	active := make([]*Client, 0, len(h.clients))
	for c := range h.clients {
		active = append(active, c)
	}
	h.mu.Unlock()

	for _, c := range active {
		h.Unregister(c)
		if c.cancel != nil {
			c.cancel()
		}
		if c.Conn != nil {
			_ = c.Conn.CloseNow()
		}
	}

	done := make(chan struct{})
	go func() {
		h.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-ctx.Done():
	}
}

func (h *Hub) Track(fn func()) bool {
	h.mu.Lock()
	if h.stopped {
		h.mu.Unlock()
		return false
	}
	h.wg.Add(1)
	h.mu.Unlock()
	go func() {
		defer h.wg.Done()
		fn()
	}()
	return true
}

func (h *Hub) RoomSize(room string) int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.rooms[room])
}

func (h *Hub) Active() int { h.mu.RLock(); defer h.mu.RUnlock(); return len(h.clients) }

// Reconcile asks existing sockets to use their normal reconnect + snapshot
// flow after a gateway subscription has been established again.
func (h *Hub) Reconcile() {
	h.mu.RLock()
	defer h.mu.RUnlock()
	for c := range h.clients {
		if c.cancel != nil {
			c.cancel()
		}
	}
}
