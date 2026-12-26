package application

import (
	"context"
	"encoding/json"
	"log/slog"
	"qpass/internal/platform/observability"
	"strings"
	"time"

	"github.com/google/uuid"
	"qpass/internal/modules/queue/domain"
	"qpass/internal/shared/apperror"
	"qpass/internal/shared/identity"
)

type Service struct {
	Repo      Repository
	Publisher EventPublisher
	Logger    *slog.Logger
	Now       func() time.Time
}

type GenerateResult struct {
	Ticket  domain.Ticket `json:"ticket"`
	Created bool          `json:"created"`
}

type CallNextResult struct {
	Ticket *domain.Ticket `json:"ticket"`
	Result string         `json:"result"`
}

func (s Service) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

func (s Service) publish(ctx context.Context, note QueueNotification) {
	if note.EventID == "" {
		return
	}
	fields := []slog.Attr{
		slog.String("audit_event_id", note.EventID),
		slog.Int64("branch_revision", note.BranchRevision),
		slog.String("request_id", note.RequestID),
		slog.String("counter_id", note.Data.CounterID),
		slog.String("resource_id", note.Data.TicketID),
		slog.String("resource_branch_id", note.BranchID),
		slog.String("resource_type", "ticket"),
		slog.String("operation", note.Type),
		slog.String("transaction_state", "COMMITTED"),
	}
	observability.Log(ctx, s.Logger, slog.LevelInfo, "queue.change.committed", "Queue change and audit event committed",
		append(fields, slog.String("outcome", "SUCCESS"))...)
	if s.Publisher == nil {
		return
	}
	if err := s.Publisher.Publish(ctx, note); err != nil {
		observability.Log(ctx, s.Logger, slog.LevelError, "queue.notification.failed", "Committed queue change could not be published",
			append(fields, slog.String("outcome", "PARTIAL_SUCCESS"), slog.String("stage", "REALTIME_PUBLISH"),
				slog.Attr{Key: "diagnostic", Value: slog.GroupValue(observability.ErrorFields(err)...)})...)
		return
	}
	observability.Log(ctx, s.Logger, slog.LevelDebug, "queue.notification.published", "Queue event published", fields...)
}

func (s Service) GenerateTicket(ctx context.Context, actor identity.Principal, requestedBranch, serviceID, requestID string, priority int) (GenerateResult, error) {
	branchID, err := resolveBranch(actor, requestedBranch)
	if err != nil {
		return GenerateResult{}, err
	}
	if priority < 0 || priority > 100 {
		return GenerateResult{}, apperror.Validation("priority must be between 0 and 100.")
	}

	var result GenerateResult
	var event domain.Event
	var note QueueNotification
	var svcState ServiceState

	err = s.Repo.WithinTransaction(ctx, func(tx TxRepository) error {
		if existing, found, err := tx.FindByRequestID(ctx, requestID); err != nil {
			return err
		} else if found {
			if existing.CreatorType != actor.ActorType || existing.CreatorSubject != actor.Subject ||
				existing.BranchID != branchID || existing.OriginalServiceID != serviceID {
				return apperror.Conflict("IDEMPOTENCY_CONFLICT", "request_id was already used with different request parameters.")
			}
			result = GenerateResult{Ticket: existing, Created: false}
			return nil
		}

		branch, err := tx.LockBranch(ctx, branchID)
		if err != nil {
			return err
		}
		if !branch.Active {
			return apperror.Conflict("BRANCH_INACTIVE", "Branch is inactive.")
		}
		svcState, err = tx.LockService(ctx, branchID, serviceID)
		if err != nil {
			return err
		}
		if !svcState.Active {
			return apperror.Conflict("SERVICE_INACTIVE", "Service is currently inactive.")
		}

		if existing, found, err := tx.FindByRequestID(ctx, requestID); err != nil {
			return err
		} else if found {
			if existing.CreatorType != actor.ActorType || existing.CreatorSubject != actor.Subject ||
				existing.BranchID != branchID || existing.OriginalServiceID != serviceID {
				return apperror.Conflict("IDEMPOTENCY_CONFLICT", "request_id was already used with different request parameters.")
			}
			result = GenerateResult{Ticket: existing, Created: false}
			return nil
		}

		bDate, err := domain.BusinessDate(s.now(), branch.Timezone)
		if err != nil {
			return apperror.Conflict("INVALID_BRANCH_TIMEZONE", "Branch timezone configuration is invalid.")
		}
		prefix, seq, err := tx.NextServiceSequence(ctx, branchID, serviceID, bDate)
		if err != nil {
			return err
		}
		ticketNumber := domain.FormatTicketNumber(prefix, seq)
		ticket, err := tx.InsertTicket(ctx, InsertTicketParams{
			BranchID:       branchID,
			ServiceID:      serviceID,
			RequestID:      requestID,
			CreatorType:    actor.ActorType,
			CreatorSubject: actor.Subject,
			TicketNumber:   ticketNumber,
			SequenceNumber: seq,
			BusinessDate:   bDate,
			Priority:       priority,
		})
		if err != nil {
			return err
		}
		userID, deviceID := actorFields(actor)
		meta, _ := json.Marshal(map[string]any{
			"to_status":     ticket.Status,
			"service_id":    serviceID,
			"ticket_number": ticketNumber,
			"priority":      priority,
		})
		event, err = tx.InsertEvent(ctx, InsertEventParams{
			BranchID:  branchID,
			TicketID:  ticket.ID,
			UserID:    userID,
			DeviceID:  deviceID,
			RequestID: requestID,
			EventType: domain.EventCreated,
			Metadata:  meta,
		})
		if err != nil {
			return err
		}
		ticket.BranchTimezone = branch.Timezone
		ticket.ServiceName = svcState.Name
		ticket.ServiceNameMM = svcState.NameMM
		ticket.ServicePrefix = svcState.Prefix
		result = GenerateResult{Ticket: ticket, Created: true}
		note = QueueNotification{
			EventID:        event.ID,
			BranchRevision: event.BranchRevision,
			RequestID:      event.RequestID,
			Type:           "queue.ticket.created",
			BranchID:       branchID,
			OccurredAt:     event.CreatedAt,
			DisplayPublic:  true,
			Data: NotificationData{
				TicketID:       result.Ticket.ID,
				BusinessDate:   result.Ticket.BusinessDate,
				QueuedAt:       &result.Ticket.QueuedAt,
				Priority:       result.Ticket.Priority,
				PreviousStatus: "",
				TicketNumber:   result.Ticket.TicketNumber,
				Status:         result.Ticket.Status,
				ServiceID:      result.Ticket.ServiceID,
				ServiceName:    result.Ticket.ServiceName,
				ServiceNameMM:  result.Ticket.ServiceNameMM,
			},
		}
		return tx.Enqueue(ctx, note)
	})
	if err != nil {
		return GenerateResult{}, err
	}

	if !result.Created {
		if branch, lookupErr := s.Repo.BranchInfo(ctx, branchID); lookupErr == nil {
			result.Ticket.BranchTimezone = branch.Timezone
		}
		observability.Log(ctx, s.Logger, slog.LevelInfo, "queue.issue.replayed", "Existing ticket returned for a repeated issuance request",
			slog.String("outcome", "DUPLICATE"), slog.String("resource_id", result.Ticket.ID),
			slog.String("issue_request_id", requestID))
	}
	if result.Created {
		s.publish(ctx, note)
	}
	return result, nil
}

func (s Service) CallNext(ctx context.Context, actor identity.Principal, requestID string) (CallNextResult, error) {
	if actor.Role != identity.Operator {
		return CallNextResult{}, apperror.Forbidden("Only operators can call tickets.")
	}
	branchID, err := resolveBranch(actor, "")
	if err != nil {
		return CallNextResult{}, err
	}
	reqID := ensureRequestID(requestID)

	var out CallNextResult
	var event domain.Event
	var note QueueNotification
	var counter CounterState
	var svc ServiceState

	err = s.command(ctx, actor, branchID, requestID, []string{"call-next"}, &out, &note, func(tx TxRepository) error {
		branch, err := tx.LockBranch(ctx, branchID)
		if err != nil {
			return err
		}
		if !branch.Active {
			return apperror.Conflict("BRANCH_INACTIVE", "Branch is inactive.")
		}
		counter, err = tx.LockCounterByOperator(ctx, branchID, actor.Subject)
		if err != nil {
			return err
		}
		if !counter.Active || counter.Status != "OPEN" {
			return apperror.Conflict("COUNTER_CLOSED", "Counter must be open to call the next ticket.")
		}
		busy, err := tx.HasCounterActiveTicket(ctx, branchID, counter.ID)
		if err != nil {
			return err
		}
		if busy {
			return apperror.Conflict("COUNTER_BUSY", "Complete or skip the current ticket before calling the next customer.")
		}
		bDate, err := domain.BusinessDate(s.now(), branch.Timezone)
		if err != nil {
			return apperror.Conflict("INVALID_BRANCH_TIMEZONE", "Branch timezone configuration is invalid.")
		}
		waiting, found, err := tx.SelectNextWaitingTicket(ctx, branchID, bDate, counter.ID)
		if err != nil {
			return err
		}
		if !found {
			out = CallNextResult{Ticket: nil, Result: "QUEUE_EMPTY"}
			return nil
		}
		nextStatus, ok := domain.NextStatus(waiting.Status, domain.ActionCall)
		if !ok {
			return apperror.Conflict("INVALID_TICKET_TRANSITION", "Ticket cannot be called in its current state.")
		}
		updated, err := tx.TransitionTicket(ctx, TransitionTicketParams{
			BranchID:   branchID,
			TicketID:   waiting.ID,
			NextStatus: nextStatus,
			Action:     domain.ActionCall,
			CounterID:  &counter.ID,
			ServedBy:   &actor.Subject,
		})
		if err != nil {
			return err
		}
		svc, err = tx.ServiceSummary(ctx, branchID, updated.ServiceID)
		if err != nil {
			return err
		}
		updated.ServiceName = svc.Name
		updated.ServiceNameMM = svc.NameMM
		updated.ServicePrefix = svc.Prefix
		updated.CounterCode = counter.Code
		updated.CounterName = counter.Name
		meta, _ := json.Marshal(map[string]string{"from_status": string(waiting.Status), "to_status": string(updated.Status)})

		event, err = tx.InsertEvent(ctx, InsertEventParams{
			BranchID:  branchID,
			TicketID:  updated.ID,
			CounterID: &counter.ID,
			UserID:    &actor.Subject,
			RequestID: reqID,
			EventType: domain.EventCalled,
			Metadata:  meta,
		})
		if err != nil {
			return err
		}
		out = CallNextResult{Ticket: &updated, Result: "CALLED"}
		note = QueueNotification{
			EventID:        event.ID,
			BranchRevision: event.BranchRevision,
			RequestID:      event.RequestID,
			Type:           "queue.ticket.called",
			BranchID:       branchID,
			OccurredAt:     event.CreatedAt,
			DisplayPublic:  true,
			Data: NotificationData{
				TicketID:       out.Ticket.ID,
				BusinessDate:   out.Ticket.BusinessDate,
				QueuedAt:       &out.Ticket.QueuedAt,
				Priority:       out.Ticket.Priority,
				PreviousStatus: domain.StatusWaiting,
				TicketNumber:   out.Ticket.TicketNumber,
				Status:         out.Ticket.Status,
				ServiceID:      out.Ticket.ServiceID,
				ServiceName:    out.Ticket.ServiceName,
				ServiceNameMM:  out.Ticket.ServiceNameMM,
				CounterID:      counter.ID,
				CounterCode:    counter.Code,
				CounterName:    counter.Name,
			},
		}
		return tx.Enqueue(ctx, note)
	})
	if err != nil {
		return CallNextResult{}, err
	}

	if out.Ticket != nil {
		s.publish(ctx, note)
	}
	return out, nil
}

func (s Service) Recall(ctx context.Context, actor identity.Principal, ticketID, requestID string) (domain.Ticket, error) {
	return s.operateCounterTicket(ctx, actor, ticketID, requestID, domain.ActionRecall, domain.EventRecalled, "queue.ticket.recalled", true, true)
}

func (s Service) Start(ctx context.Context, actor identity.Principal, ticketID, requestID string) (domain.Ticket, error) {
	return s.operateCounterTicket(ctx, actor, ticketID, requestID, domain.ActionStart, domain.EventStarted, "queue.ticket.started", true, true)
}

func (s Service) Complete(ctx context.Context, actor identity.Principal, ticketID, requestID string) (domain.Ticket, error) {
	return s.operateCounterTicket(ctx, actor, ticketID, requestID, domain.ActionComplete, domain.EventCompleted, "queue.ticket.completed", true, true)
}

func (s Service) Skip(ctx context.Context, actor identity.Principal, ticketID, requestID string) (domain.Ticket, error) {
	return s.operateCounterTicket(ctx, actor, ticketID, requestID, domain.ActionSkip, domain.EventSkipped, "queue.ticket.skipped", true, true)
}

func (s Service) Requeue(ctx context.Context, actor identity.Principal, ticketID, requestID string) (domain.Ticket, error) {
	return s.operateCounterTicket(ctx, actor, ticketID, requestID, domain.ActionRequeue, domain.EventRequeued, "queue.ticket.requeued", false, true)
}

func (s Service) operateCounterTicket(
	ctx context.Context,
	actor identity.Principal,
	ticketID, requestID string,
	action domain.Action,
	eventType domain.EventType,
	notificationType string,
	requireOwnCounter bool,
	displayPublic bool,
) (domain.Ticket, error) {
	if actor.Role != identity.Operator {
		return domain.Ticket{}, apperror.Forbidden("Only operators can perform counter ticket operations.")
	}
	branchID, err := resolveBranch(actor, "")
	if err != nil {
		return domain.Ticket{}, err
	}
	reqID := ensureRequestID(requestID)

	var updated domain.Ticket
	var previousStatus domain.TicketStatus
	var event domain.Event
	var note QueueNotification
	var counter CounterState

	err = s.command(ctx, actor, branchID, requestID, []string{notificationType, ticketID}, &updated, &note, func(tx TxRepository) error {
		counter, err = tx.LockCounterByOperator(ctx, branchID, actor.Subject)
		if err != nil {
			return err
		}
		if !counter.Active || counter.Status != "OPEN" {
			return apperror.Conflict("COUNTER_CLOSED", "Counter must be open for ticket operations.")
		}
		ticket, err := tx.LockTicket(ctx, branchID, ticketID)
		if err != nil {
			return err
		}
		if requireOwnCounter && (ticket.CounterID == nil || *ticket.CounterID != counter.ID) {
			return apperror.Forbidden("Ticket is not assigned to your counter.")
		}
		previousStatus = ticket.Status
		nextStatus, ok := domain.NextStatus(ticket.Status, action)
		if !ok {
			return apperror.Conflict("INVALID_TICKET_TRANSITION", "Invalid ticket state transition.")
		}
		clearCounter := nextStatus == domain.StatusWaiting
		var counterRef *string
		var servedBy *string
		if !clearCounter {
			counterRef = &counter.ID
			servedBy = &actor.Subject
		}
		updated, err = tx.TransitionTicket(ctx, TransitionTicketParams{
			BranchID:     branchID,
			TicketID:     ticketID,
			NextStatus:   nextStatus,
			Action:       action,
			CounterID:    counterRef,
			ServedBy:     servedBy,
			ClearCounter: clearCounter,
		})
		if err != nil {
			return err
		}
		svc, err := tx.ServiceSummary(ctx, branchID, updated.ServiceID)
		if err != nil {
			return err
		}
		updated.ServiceName = svc.Name
		updated.ServiceNameMM = svc.NameMM
		updated.ServicePrefix = svc.Prefix
		if !clearCounter {
			updated.CounterCode = counter.Code
			updated.CounterName = counter.Name
		}

		meta, _ := json.Marshal(map[string]string{"from_status": string(ticket.Status), "to_status": string(updated.Status)})
		event, err = tx.InsertEvent(ctx, InsertEventParams{
			BranchID:  branchID,
			TicketID:  updated.ID,
			CounterID: &counter.ID,
			UserID:    &actor.Subject,
			RequestID: reqID,
			EventType: eventType,
			Metadata:  meta,
		})
		if err != nil {
			return err
		}
		note = QueueNotification{
			EventID:        event.ID,
			BranchRevision: event.BranchRevision,
			RequestID:      event.RequestID,
			Type:           notificationType,
			BranchID:       branchID,
			OccurredAt:     event.CreatedAt,
			DisplayPublic:  displayPublic,
			Data: NotificationData{
				TicketID:       updated.ID,
				BusinessDate:   updated.BusinessDate,
				QueuedAt:       &updated.QueuedAt,
				Priority:       updated.Priority,
				PreviousStatus: previousStatus,
				TicketNumber:   updated.TicketNumber,
				Status:         updated.Status,
				ServiceID:      updated.ServiceID,
				ServiceName:    updated.ServiceName,
				ServiceNameMM:  updated.ServiceNameMM,
				CounterID:      counter.ID,
				CounterCode:    counter.Code,
				CounterName:    counter.Name,
			},
		}
		return tx.Enqueue(ctx, note)
	})
	if err != nil {
		return domain.Ticket{}, err
	}

	s.publish(ctx, note)
	return updated, nil
}

func (s Service) Transfer(ctx context.Context, actor identity.Principal, ticketID, targetServiceID, reason, requestID string) (domain.Ticket, error) {
	if actor.Role != identity.Operator {
		return domain.Ticket{}, apperror.Forbidden("Only operators can transfer tickets.")
	}
	branchID, err := resolveBranch(actor, "")
	if err != nil {
		return domain.Ticket{}, err
	}
	reqID := ensureRequestID(requestID)

	var updated domain.Ticket
	var previousStatus domain.TicketStatus
	var event domain.Event
	var note QueueNotification
	var fromServiceID string
	var counter CounterState

	err = s.command(ctx, actor, branchID, requestID, []string{"transfer", ticketID, targetServiceID, reason}, &updated, &note, func(tx TxRepository) error {
		counter, err = tx.LockCounterByOperator(ctx, branchID, actor.Subject)
		if err != nil {
			return err
		}
		if !counter.Active || counter.Status != "OPEN" {
			return apperror.Conflict("COUNTER_CLOSED", "Counter must be open to transfer tickets.")
		}
		ticket, err := tx.LockTicket(ctx, branchID, ticketID)
		if err != nil {
			return err
		}
		if (ticket.Status == domain.StatusCalled || ticket.Status == domain.StatusServing) &&
			(ticket.CounterID == nil || *ticket.CounterID != counter.ID) {
			return apperror.Forbidden("Active ticket is assigned to another counter.")
		}
		previousStatus = ticket.Status
		nextStatus, ok := domain.NextStatus(ticket.Status, domain.ActionTransfer)
		if !ok {
			return apperror.Conflict("INVALID_TICKET_TRANSITION", "Ticket cannot be transferred in its current state.")
		}
		if targetServiceID == ticket.ServiceID {
			return apperror.Validation("Target service must differ from the ticket's current service.", apperror.FieldError{
				Field: "target_service_id", Code: "SAME_SERVICE", Message: "target_service_id must be different from current service_id.",
			})
		}
		targetSvc, err := tx.TransferTarget(ctx, branchID, targetServiceID)
		if err != nil {
			return err
		}
		if !targetSvc.Active {
			return apperror.Conflict("SERVICE_INACTIVE", "Target service is inactive.")
		}

		fromServiceID = ticket.ServiceID
		updated, err = tx.TransitionTicket(ctx, TransitionTicketParams{
			BranchID:       branchID,
			TicketID:       ticketID,
			NextStatus:     nextStatus,
			Action:         domain.ActionTransfer,
			TargetService:  &targetServiceID,
			ClearCounter:   true,
			ResetQueueTime: true,
		})
		if err != nil {
			return err
		}
		updated.ServiceName = targetSvc.Name
		updated.ServiceNameMM = targetSvc.NameMM
		updated.ServicePrefix = targetSvc.Prefix

		metaMap := map[string]any{
			"from_status":     ticket.Status,
			"to_status":       updated.Status,
			"from_service_id": fromServiceID,
			"to_service_id":   targetServiceID,
		}
		if reason != "" {
			metaMap["reason"] = reason
		}
		meta, _ := json.Marshal(metaMap)
		event, err = tx.InsertEvent(ctx, InsertEventParams{
			BranchID:  branchID,
			TicketID:  updated.ID,
			CounterID: &counter.ID,
			UserID:    &actor.Subject,
			RequestID: reqID,
			EventType: domain.EventTransferred,
			Metadata:  meta,
		})
		if err != nil {
			return err
		}
		note = QueueNotification{
			EventID:        event.ID,
			BranchRevision: event.BranchRevision,
			RequestID:      event.RequestID,
			Type:           "queue.ticket.transferred",
			BranchID:       branchID,
			OccurredAt:     event.CreatedAt,
			DisplayPublic:  true,
			Data: NotificationData{
				TicketID:       updated.ID,
				BusinessDate:   updated.BusinessDate,
				QueuedAt:       &updated.QueuedAt,
				Priority:       updated.Priority,
				PreviousStatus: previousStatus,
				TicketNumber:   updated.TicketNumber,
				Status:         updated.Status,
				ServiceID:      updated.ServiceID,
				ServiceName:    updated.ServiceName,
				ServiceNameMM:  updated.ServiceNameMM,
				CounterID:      counter.ID,
				CounterCode:    counter.Code,
				CounterName:    counter.Name,
				FromServiceID:  fromServiceID,
				ToServiceID:    targetServiceID,
			},
		}
		return tx.Enqueue(ctx, note)
	})
	if err != nil {
		return domain.Ticket{}, err
	}

	s.publish(ctx, note)
	return updated, nil
}

func (s Service) Cancel(ctx context.Context, actor identity.Principal, requestedBranch, ticketID, reason, requestID string) (domain.Ticket, error) {
	branchID, err := resolveBranch(actor, requestedBranch)
	if err != nil {
		return domain.Ticket{}, err
	}
	reqID := ensureRequestID(requestID)

	var updated domain.Ticket
	var previousStatus domain.TicketStatus
	var event domain.Event
	var note QueueNotification

	err = s.command(ctx, actor, branchID, requestID, []string{"cancel", ticketID, reason}, &updated, &note, func(tx TxRepository) error {
		ticket, err := tx.LockTicket(ctx, branchID, ticketID)
		if err != nil {
			return err
		}
		previousStatus = ticket.Status
		nextStatus, ok := domain.NextStatus(ticket.Status, domain.ActionCancel)
		if !ok {
			return apperror.Conflict("INVALID_TICKET_TRANSITION", "Ticket cannot be cancelled in its current state.")
		}
		updated, err = tx.TransitionTicket(ctx, TransitionTicketParams{
			BranchID:   branchID,
			TicketID:   ticketID,
			NextStatus: nextStatus,
			Action:     domain.ActionCancel,
		})
		if err != nil {
			return err
		}
		svc, err := tx.ServiceSummary(ctx, branchID, updated.ServiceID)
		if err != nil {
			return err
		}
		updated.ServiceName = svc.Name
		updated.ServiceNameMM = svc.NameMM
		updated.ServicePrefix = svc.Prefix

		metaFields := map[string]string{"from_status": string(ticket.Status), "to_status": string(updated.Status)}
		if reason != "" {
			metaFields["reason"] = reason
		}
		meta, _ := json.Marshal(metaFields)
		userID, deviceID := actorFields(actor)
		event, err = tx.InsertEvent(ctx, InsertEventParams{
			BranchID:  branchID,
			TicketID:  updated.ID,
			CounterID: ticket.CounterID,
			UserID:    userID,
			DeviceID:  deviceID,
			RequestID: reqID,
			EventType: domain.EventCancelled,
			Metadata:  meta,
		})
		if err != nil {
			return err
		}
		note = QueueNotification{
			EventID:        event.ID,
			BranchRevision: event.BranchRevision,
			RequestID:      event.RequestID,
			Type:           "queue.ticket.cancelled",
			BranchID:       branchID,
			OccurredAt:     event.CreatedAt,
			DisplayPublic:  true,
			Data: NotificationData{
				TicketID:       updated.ID,
				BusinessDate:   updated.BusinessDate,
				QueuedAt:       &updated.QueuedAt,
				Priority:       updated.Priority,
				PreviousStatus: previousStatus,
				TicketNumber:   updated.TicketNumber,
				Status:         updated.Status,
				ServiceID:      updated.ServiceID,
				ServiceName:    updated.ServiceName,
				ServiceNameMM:  updated.ServiceNameMM,
			},
		}
		return tx.Enqueue(ctx, note)
	})
	if err != nil {
		return domain.Ticket{}, err
	}

	s.publish(ctx, note)
	return updated, nil
}

func (s Service) GetKioskTicket(ctx context.Context, actor identity.Principal, requestedBranch, ticketID string) (domain.Ticket, error) {
	branchID, err := resolveBranch(actor, requestedBranch)
	if err != nil {
		return domain.Ticket{}, err
	}
	ticket, err := s.Repo.GetTicket(ctx, branchID, ticketID)
	if err != nil {
		return domain.Ticket{}, err
	}
	if actor.ActorType == "DEVICE" && actor.DeviceType == identity.Kiosk {
		if ticket.CreatorType != "DEVICE" || ticket.CreatorSubject != actor.Subject {
			return domain.Ticket{}, apperror.Forbidden("Kiosk can only retrieve tickets it created.")
		}
	}
	return ticket, nil
}

func (s Service) CounterQueue(ctx context.Context, actor identity.Principal, status, ticketNumber string, limit, offset int) ([]domain.Ticket, int, error) {
	if status == "" {
		status = string(domain.StatusWaiting)
	}
	if status != string(domain.StatusWaiting) && status != string(domain.StatusSkipped) {
		return nil, 0, apperror.Validation("Queue status must be WAITING or SKIPPED.")
	}
	ticketNumber = strings.ToUpper(strings.TrimSpace(ticketNumber))
	if len(ticketNumber) > 20 {
		return nil, 0, apperror.Validation("The ticket number is too long.")
	}
	branchID, err := resolveBranch(actor, "")
	if err != nil {
		return nil, 0, err
	}
	branch, err := s.Repo.BranchInfo(ctx, branchID)
	if err != nil {
		return nil, 0, err
	}
	bDate, err := domain.BusinessDate(s.now(), branch.Timezone)
	if err != nil {
		return nil, 0, apperror.Conflict("INVALID_BRANCH_TIMEZONE", "Branch timezone configuration is invalid.")
	}
	return s.Repo.CounterQueue(ctx, branchID, actor.Subject, bDate, domain.TicketStatus(status), ticketNumber, limit, offset)
}

func (s Service) CounterCurrentTicket(ctx context.Context, actor identity.Principal) (*domain.Ticket, error) {
	branchID, err := resolveBranch(actor, "")
	if err != nil {
		return nil, err
	}
	return s.Repo.CounterCurrentTicket(ctx, branchID, actor.Subject)
}

func (s Service) ListTickets(ctx context.Context, actor identity.Principal, requestedBranch, serviceID, status, businessDate string, limit, offset int) ([]domain.Ticket, int, error) {
	branchID, err := resolveBranch(actor, requestedBranch)
	if err != nil {
		return nil, 0, err
	}
	if status != "" && !domain.ValidStatus(domain.TicketStatus(status)) {
		return nil, 0, apperror.Validation("Invalid ticket status filter.")
	}
	if businessDate != "" {
		if _, err := time.Parse(time.DateOnly, businessDate); err != nil {
			return nil, 0, apperror.Validation("business_date must use YYYY-MM-DD format.")
		}
	}
	if serviceID != "" {
		if parsed, err := uuid.Parse(serviceID); err != nil || parsed == uuid.Nil || len(serviceID) != 36 {
			return nil, 0, apperror.Validation("service_id must be a valid UUID.")
		}
	}
	return s.Repo.ListTickets(ctx, ListFilter{
		BranchID:     branchID,
		ServiceID:    serviceID,
		Status:       status,
		BusinessDate: businessDate,
		Limit:        limit,
		Offset:       offset,
	})
}

func (s Service) ListTicketEvents(ctx context.Context, actor identity.Principal, requestedBranch, ticketID string, limit, offset int) ([]domain.Event, int, error) {
	branchID, err := resolveBranch(actor, requestedBranch)
	if err != nil {
		return nil, 0, err
	}
	return s.Repo.ListTicketEvents(ctx, branchID, ticketID, limit, offset)
}

func (s Service) DisplayState(ctx context.Context, actor identity.Principal, requestedBranch string, waitingLimits ...int) (DisplayState, error) {
	waitingLimit := 200
	if len(waitingLimits) > 0 {
		waitingLimit = waitingLimits[0]
	}
	return s.DisplaySnapshot(ctx, actor, requestedBranch, waitingLimit, DisplayAll)
}

func (s Service) DisplaySnapshot(ctx context.Context, actor identity.Principal, requestedBranch string, waitingLimit int, view DisplayView) (DisplayState, error) {
	branchID, err := resolveBranch(actor, requestedBranch)
	if err != nil {
		return DisplayState{}, err
	}
	branch, err := s.Repo.BranchInfo(ctx, branchID)
	if err != nil {
		return DisplayState{}, err
	}
	if !branch.Active {
		return DisplayState{}, apperror.Conflict("BRANCH_INACTIVE", "Branch is inactive.")
	}
	bDate, err := domain.BusinessDate(s.now(), branch.Timezone)
	if err != nil {
		return DisplayState{}, apperror.Conflict("INVALID_BRANCH_TIMEZONE", "Branch timezone configuration is invalid.")
	}
	state, err := s.Repo.DisplayState(ctx, branch, bDate, max(0, min(200, waitingLimit)), view)
	if err != nil {
		return DisplayState{}, err
	}
	state.GeneratedAt = s.now()
	return state, nil
}

func (s Service) ResetServiceSequence(ctx context.Context, actor identity.Principal, requestedBranch, serviceID string) (int, error) {
	branchID, err := resolveBranch(actor, requestedBranch)
	if err != nil {
		return 0, err
	}
	if id, err := uuid.Parse(serviceID); err != nil || id == uuid.Nil {
		return 0, apperror.Validation("A valid service ID is required.")
	}
	var batch int
	err = s.Repo.WithinTransaction(ctx, func(tx TxRepository) error {
		branch, err := tx.LockBranch(ctx, branchID)
		if err != nil {
			return err
		}
		if !branch.Active {
			return apperror.Conflict("BRANCH_INACTIVE", "Branch is inactive.")
		}
		svc, err := tx.LockService(ctx, branchID, serviceID)
		if err != nil {
			return err
		}
		if !svc.Active {
			return apperror.Conflict("SERVICE_INACTIVE", "Service is currently inactive.")
		}
		date, err := domain.BusinessDate(s.now(), branch.Timezone)
		if err != nil {
			return apperror.Conflict("INVALID_BRANCH_TIMEZONE", "Branch timezone configuration is invalid.")
		}
		batch, err = tx.ResetServiceSequence(ctx, branchID, serviceID, date)
		return err
	})
	return batch, err
}

func resolveBranch(actor identity.Principal, requested string) (string, error) {
	branchID, err := actor.ResolveBranch(requested)
	if err == nil {
		return branchID, nil
	}
	if err == identity.ErrBranchAccess {
		return "", apperror.BranchDenied("Branch access denied.")
	}
	return "", apperror.Validation("A valid branch_id is required.", apperror.FieldError{
		Field: "branch_id", Code: "REQUIRED", Message: "branch_id is required.",
	})
}

func ensureRequestID(raw string) string {
	if raw != "" {
		if id, err := uuid.Parse(raw); err == nil && id != uuid.Nil {
			return id.String()
		}
	}
	return uuid.NewString()
}

func actorFields(actor identity.Principal) (userID *string, deviceID *string) {
	if actor.ActorType == "USER" {
		u := actor.Subject
		return &u, nil
	}
	d := actor.Subject
	return nil, &d
}
