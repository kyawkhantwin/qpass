package application

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"
	"qpass/internal/modules/queue/domain"
	"qpass/internal/shared/apperror"
	"qpass/internal/shared/identity"
)

type spyPublisher struct {
	events []QueueNotification
	err    error
}

func (s *spyPublisher) Publish(_ context.Context, event QueueNotification) error {
	s.events = append(s.events, event)
	return s.err
}

type fakeQueueRepo struct {
	branch    BranchInfo
	services  map[string]ServiceState
	sequences map[string]int
	seqDates  map[string]string
	counter   CounterState
	tickets   map[string]domain.Ticket
	events    []domain.Event
}

func newFakeQueueRepo(branchID string) *fakeQueueRepo {
	return &fakeQueueRepo{
		branch:    BranchInfo{ID: branchID, Code: "YGN", Name: "Yangon", Timezone: "Asia/Yangon", Active: true},
		services:  make(map[string]ServiceState),
		sequences: make(map[string]int),
		seqDates:  make(map[string]string),
		tickets:   make(map[string]domain.Ticket),
	}
}

func (f *fakeQueueRepo) WithinTransaction(_ context.Context, fn func(TxRepository) error) error {
	return fn(f)
}
func (f *fakeQueueRepo) GetTicket(_ context.Context, branchID, ticketID string) (domain.Ticket, error) {
	t, ok := f.tickets[ticketID]
	if !ok || t.BranchID != branchID {
		return domain.Ticket{}, apperror.NotFound("Ticket not found.")
	}
	return t, nil
}
func (f *fakeQueueRepo) ListTickets(context.Context, ListFilter) ([]domain.Ticket, int, error) {
	return nil, 0, nil
}
func (f *fakeQueueRepo) ListTicketEvents(context.Context, string, string, int, int) ([]domain.Event, int, error) {
	return nil, 0, nil
}
func (f *fakeQueueRepo) CounterQueue(context.Context, string, string, string, domain.TicketStatus, string, int, int) ([]domain.Ticket, int, error) {
	return nil, 0, nil
}
func (f *fakeQueueRepo) CounterCurrentTicket(context.Context, string, string) (*domain.Ticket, error) {
	return nil, nil
}
func (f *fakeQueueRepo) BranchInfo(_ context.Context, branchID string) (BranchInfo, error) {
	if f.branch.ID != branchID {
		return BranchInfo{}, apperror.NotFound("Branch not found.")
	}
	return f.branch, nil
}
func (f *fakeQueueRepo) DisplayState(_ context.Context, b BranchInfo, date string, _ int, _ DisplayView) (DisplayState, error) {
	return DisplayState{Branch: b, BusinessDate: date}, nil
}

func (f *fakeQueueRepo) FindByRequestID(_ context.Context, reqID string) (domain.Ticket, bool, error) {
	for _, t := range f.tickets {
		if t.RequestID == reqID {
			return t, true, nil
		}
	}
	return domain.Ticket{}, false, nil
}
func (f *fakeQueueRepo) LockBranch(_ context.Context, branchID string) (BranchInfo, error) {
	return f.BranchInfo(context.Background(), branchID)
}
func (f *fakeQueueRepo) LockService(_ context.Context, branchID, serviceID string) (ServiceState, error) {
	s, ok := f.services[serviceID]
	if !ok || s.BranchID != branchID {
		return ServiceState{}, apperror.NotFound("Service not found.")
	}
	return s, nil
}
func (f *fakeQueueRepo) ServiceSummary(ctx context.Context, branchID, serviceID string) (ServiceState, error) {
	return f.LockService(ctx, branchID, serviceID)
}
func (f *fakeQueueRepo) ResetServiceSequence(context.Context, string, string, string) (int, error) {
	panic("unexpected sequence reset")
}

func (f *fakeQueueRepo) NextServiceSequence(_ context.Context, _, serviceID, businessDate string) (string, int, error) {
	s := f.services[serviceID]
	if f.seqDates[serviceID] != businessDate {
		f.sequences[serviceID] = 1
		f.seqDates[serviceID] = businessDate
	} else {
		f.sequences[serviceID]++
	}
	return s.Prefix, f.sequences[serviceID], nil
}
func (f *fakeQueueRepo) InsertTicket(_ context.Context, p InsertTicketParams) (domain.Ticket, error) {
	t := domain.Ticket{
		ID: uuid.NewString(), BranchID: p.BranchID, OriginalServiceID: p.ServiceID, ServiceID: p.ServiceID,
		RequestID: p.RequestID, CreatorType: p.CreatorType, CreatorSubject: p.CreatorSubject,
		TicketNumber: p.TicketNumber, SequenceNumber: p.SequenceNumber, BusinessDate: p.BusinessDate,
		Status: domain.StatusWaiting, Priority: p.Priority, QueuedAt: time.Now(), CreatedAt: time.Now(), UpdatedAt: time.Now(),
	}
	f.tickets[t.ID] = t
	return t, nil
}
func (f *fakeQueueRepo) InsertEvent(_ context.Context, p InsertEventParams) (domain.Event, error) {
	ev := domain.Event{ID: uuid.NewString(), BranchID: p.BranchID, TicketID: p.TicketID, EventType: p.EventType, CreatedAt: time.Now()}
	f.events = append(f.events, ev)
	return ev, nil
}
func (f *fakeQueueRepo) LockCounterByOperator(_ context.Context, branchID, userID string) (CounterState, error) {
	if f.counter.BranchID != branchID || f.counter.UserID == nil || *f.counter.UserID != userID {
		return CounterState{}, apperror.NotFound("Counter not found.")
	}
	return f.counter, nil
}
func (f *fakeQueueRepo) HasCounterActiveTicket(_ context.Context, branchID, counterID string) (bool, error) {
	for _, t := range f.tickets {
		if t.BranchID == branchID && t.CounterID != nil && *t.CounterID == counterID &&
			(t.Status == domain.StatusCalled || t.Status == domain.StatusServing) {
			return true, nil
		}
	}
	return false, nil
}
func (f *fakeQueueRepo) SelectNextWaitingTicket(_ context.Context, branchID, businessDate, _ string) (domain.Ticket, bool, error) {
	for _, t := range f.tickets {
		if t.BranchID == branchID && t.BusinessDate == businessDate && t.Status == domain.StatusWaiting {
			return t, true, nil
		}
	}
	return domain.Ticket{}, false, nil
}
func (f *fakeQueueRepo) LockTicket(_ context.Context, branchID, ticketID string) (domain.Ticket, error) {
	return f.GetTicket(context.Background(), branchID, ticketID)
}
func (f *fakeQueueRepo) TransitionTicket(_ context.Context, p TransitionTicketParams) (domain.Ticket, error) {
	t := f.tickets[p.TicketID]
	t.Status = p.NextStatus
	if p.ResetQueueTime {
		t.QueuedAt = time.Now()
	}
	if p.TargetService != nil {
		t.ServiceID = *p.TargetService
	}
	if p.ClearCounter {
		t.CounterID = nil
		t.ServedBy = nil
	} else {
		if p.CounterID != nil {
			t.CounterID = p.CounterID
		}
		if p.ServedBy != nil {
			t.ServedBy = p.ServedBy
		}
	}
	f.tickets[t.ID] = t
	return t, nil
}

func TestRequeuePreservesOriginalWaitingTime(t *testing.T) {
	branchID, serviceID, operatorID, counterID, ticketID := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	repo := newFakeQueueRepo(branchID)
	repo.services[serviceID] = ServiceState{ID: serviceID, BranchID: branchID, Active: true}
	repo.counter = CounterState{ID: counterID, BranchID: branchID, UserID: &operatorID, Status: "OPEN", Active: true}
	queuedAt := time.Date(2026, 12, 3, 2, 0, 0, 0, time.UTC)
	repo.tickets[ticketID] = domain.Ticket{
		ID: ticketID, BranchID: branchID, ServiceID: serviceID, CounterID: &counterID, ServedBy: &operatorID,
		Status: domain.StatusSkipped, QueuedAt: queuedAt, TicketNumber: "T-0001", Priority: 0,
	}
	publisher := &spyPublisher{}
	service := Service{Repo: repo, Publisher: publisher}
	operator := identity.Principal{Subject: operatorID, BranchID: branchID, Role: identity.Operator}

	ticket, err := service.Requeue(context.Background(), operator, ticketID, uuid.NewString())
	if err != nil {
		t.Fatal(err)
	}
	if ticket.Status != domain.StatusWaiting || !ticket.QueuedAt.Equal(queuedAt) || ticket.TicketNumber != "T-0001" ||
		ticket.Priority != 0 || ticket.CounterID != nil || ticket.ServedBy != nil {
		t.Fatalf("requeued ticket should retain its original place and clear its assignment: %+v", ticket)
	}
	if len(publisher.events) != 1 || publisher.events[0].Type != "queue.ticket.requeued" {
		t.Fatalf("expected one requeue notification, got %+v", publisher.events)
	}
}

func TestQueueApplicationWorkflow(t *testing.T) {
	branchID := uuid.NewString()
	svcA := uuid.NewString()
	svcB := uuid.NewString()
	opID := uuid.NewString()
	ctrID := uuid.NewString()

	repo := newFakeQueueRepo(branchID)
	repo.services[svcA] = ServiceState{ID: svcA, BranchID: branchID, Name: "Registration", Prefix: "A", Active: true}
	repo.services[svcB] = ServiceState{ID: svcB, BranchID: branchID, Name: "Cashier", Prefix: "B", Active: true}
	repo.counter = CounterState{ID: ctrID, BranchID: branchID, UserID: &opID, Code: "C01", Name: "Counter 1", Status: "OPEN", Active: true}

	pub := &spyPublisher{}
	now := time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)
	app := Service{
		Repo:      repo,
		Publisher: pub,
		Logger:    slog.New(slog.NewTextHandler(io.Discard, nil)),
		Now:       func() time.Time { return now },
	}

	kiosk1 := identity.Principal{Subject: "kiosk-1", ActorType: "DEVICE", DeviceType: identity.Kiosk, BranchID: branchID}
	kiosk2 := identity.Principal{Subject: "kiosk-2", ActorType: "DEVICE", DeviceType: identity.Kiosk, BranchID: branchID}
	operator := identity.Principal{Subject: opID, ActorType: "USER", Role: identity.Operator, BranchID: branchID}

	reqID := uuid.NewString()
	res1, err := app.GenerateTicket(context.Background(), kiosk1, "", svcA, reqID, 0)
	if err != nil || !res1.Created || res1.Ticket.TicketNumber != "A-0001" {
		t.Fatalf("generate failed: %+v, err=%v", res1, err)
	}

	// Idempotent replay by same kiosk returns Created=false.
	replay, err := app.GenerateTicket(context.Background(), kiosk1, "", svcA, reqID, 0)
	if err != nil || replay.Created || replay.Ticket.ID != res1.Ticket.ID {
		t.Fatalf("idempotent replay failed: %+v, err=%v", replay, err)
	}

	// Different service or actor with same request_id fails with IDEMPOTENCY_CONFLICT.
	if _, err := app.GenerateTicket(context.Background(), kiosk1, "", svcB, reqID, 0); !errors.Is(err, apperror.Conflict("IDEMPOTENCY_CONFLICT", "")) {
		t.Fatalf("expected IDEMPOTENCY_CONFLICT, got %v", err)
	}

	// Kiosk ownership enforced on GetKioskTicket.
	if _, err := app.GetKioskTicket(context.Background(), kiosk2, "", res1.Ticket.ID); !errors.Is(err, apperror.Forbidden("")) {
		t.Fatalf("expected FORBIDDEN for different kiosk, got %v", err)
	}

	// CallNext claims ticket.
	called, err := app.CallNext(context.Background(), operator, "")
	if err != nil || called.Ticket == nil || called.Ticket.Status != domain.StatusCalled {
		t.Fatalf("call next failed: %+v, err=%v", called, err)
	}

	// Calling again while active ticket exists fails with COUNTER_BUSY.
	if _, err := app.CallNext(context.Background(), operator, ""); !errors.Is(err, apperror.Conflict("COUNTER_BUSY", "")) {
		t.Fatalf("expected COUNTER_BUSY, got %v", err)
	}

	// Transfer keeps OriginalServiceID and resets status to WAITING under svcB.
	transferred, err := app.Transfer(context.Background(), operator, res1.Ticket.ID, svcB, "needs cashier", "")
	if err != nil || transferred.Status != domain.StatusWaiting || transferred.ServiceID != svcB || transferred.OriginalServiceID != svcA {
		t.Fatalf("transfer failed: %+v, err=%v", transferred, err)
	}

	// Empty queue returns QUEUE_EMPTY when no matching tickets remain.
	delete(repo.tickets, res1.Ticket.ID)
	empty, err := app.CallNext(context.Background(), operator, "")
	if err != nil || empty.Ticket != nil || empty.Result != "QUEUE_EMPTY" {
		t.Fatalf("expected QUEUE_EMPTY, got %+v, err=%v", empty, err)
	}

	// Post-commit publish error does NOT fail the committed command.
	pub.err = errors.New("hub error")
	res2, err := app.GenerateTicket(context.Background(), kiosk1, "", svcA, uuid.NewString(), 0)
	if err != nil || !res2.Created || res2.Ticket.TicketNumber != "A-0002" {
		t.Fatalf("publish failure must not fail committed command: %+v, err=%v", res2, err)
	}
}

func (*fakeQueueRepo) Enqueue(context.Context, QueueNotification) error { return nil }

func (*fakeQueueRepo) Reserve(context.Context, Command) ([]byte, error) { return nil, nil }
func (*fakeQueueRepo) Remember(context.Context, Command, []byte) error  { return nil }
func (f *fakeQueueRepo) TransferTarget(ctx context.Context, b, id string) (ServiceState, error) {
	return f.LockService(ctx, b, id)
}
