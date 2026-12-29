package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"

	"github.com/hibiken/asynq"

	"latihan-fiber/pert4/app/model"
	"latihan-fiber/pert4/app/repository"
	"latihan-fiber/pert4/helper"
)

// NotificationWorker mengerjakan task "notification:send".
type NotificationWorker struct {
	users         repository.UserRepository
	notifications repository.NotificationRepository
	tx            *repository.TxManager
	mailer        helper.Mailer
	logger        *slog.Logger
}

func NewNotificationWorker(
	users repository.UserRepository,
	notifications repository.NotificationRepository,
	tx *repository.TxManager,
	mailer helper.Mailer,
	logger *slog.Logger,
) *NotificationWorker {
	return &NotificationWorker{users: users, notifications: notifications,
		tx: tx, mailer: mailer, logger: logger}
}

// HandleSend mengembalikan error untuk meminta Asynq melakukan retry nanti,
// atau error yang membungkus asynq.SkipRetry untuk menyatakan "jangan di-retry".
// Handler harus idempoten: task yang sama bisa datang dua kali.
func (w *NotificationWorker) HandleSend(ctx context.Context, t *asynq.Task) error {
	var job model.NotificationJob
	if err := json.Unmarshal(t.Payload(), &job); err != nil {
		return fmt.Errorf("%w: payload task rusak: %v", asynq.SkipRetry, err)
	}
	// Menentukan penerima dan isi pesan menurut jenis event.
	var userID int
	var buildMsg func(user model.User) (model.Message, error)
	switch job.EventType {
	case model.EventCourseQuotaChanged: // D.2: satu task per penerima
		var qe model.QuotaChangedEvent
		if err := json.Unmarshal(job.Payload, &qe); err != nil {
			return fmt.Errorf("%w: payload event %d rusak: %v", asynq.SkipRetry, job.OutboxID, err)
		}
		if job.RecipientID <= 0 {
			return fmt.Errorf("%w: event %d tanpa penerima", asynq.SkipRetry, job.OutboxID)
		}
		userID = job.RecipientID
		buildMsg = func(user model.User) (model.Message, error) {
			return BuildQuotaMessage(qe, user), nil
		}
	default:
		var event model.EnrollmentEvent
		if err := json.Unmarshal(job.Payload, &event); err != nil {
			return fmt.Errorf("%w: payload event %d rusak: %v", asynq.SkipRetry, job.OutboxID, err)
		}
		userID = event.UserID
		buildMsg = func(user model.User) (model.Message, error) {
			return BuildMessage(job.EventType, event, user)
		}
	}

	user, err := w.users.FindByID(ctx, userID)
	if errors.Is(err, repository.ErrNotFound) {
		// Akunnya sudah dihapus. Retry tidak akan memunculkannya.
		return fmt.Errorf("%w: user %d tidak ditemukan", asynq.SkipRetry, userID)
	}
	if err != nil {
		return err // database sedang bermasalah: layak di-retry
	}

	msg, err := buildMsg(user)
	if err != nil {
		return fmt.Errorf("%w: %v", asynq.SkipRetry, err)
	}

	alreadySent := false
	err = w.tx.WithTxOnce(ctx, func(tx repository.DBTX) error {
		// Claim dan pengiriman dalam SATU transaction.
		claimed, err := w.notifications.WithTx(tx).Claim(ctx, model.Notification{
			OutboxID: job.OutboxID, UserID: user.ID, Channel: "email",
			Subject: msg.Subject, Body: msg.Body,
		})
		if err != nil {
			return err
		}
		if !claimed {
			alreadySent = true
			return nil
		}
		return w.mailer.Send(ctx, msg)
	})

	if errors.Is(err, helper.ErrPermanentDelivery) {
		return fmt.Errorf("%w: %v", asynq.SkipRetry, err)
	}
	if err != nil {
		return err
	}

	retry, _ := asynq.GetRetryCount(ctx)
	w.logger.Info("notification_processed",
		slog.Int64("outbox_id", job.OutboxID),
		slog.Int("user_id", user.ID),
		slog.String("event", job.EventType),
		slog.Int("retry", retry),
		slog.Bool("already_sent", alreadySent))
	return nil
}
