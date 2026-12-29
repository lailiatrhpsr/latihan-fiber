package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/hibiken/asynq"

	"latihan-fiber/pert4/app/model"
	"latihan-fiber/pert4/app/repository"
)

// TaskEnqueuer adalah kemampuan melakukan enqueue task.
// *asynq.Client memenuhi interface ini.
type TaskEnqueuer interface {
	EnqueueContext(ctx context.Context, task *asynq.Task, opts ...asynq.Option) (*asynq.TaskInfo, error)
}

// OutboxRelay memindahkan event dari tabel outbox ke queue Redis. API tidak
// pernah berbicara dengan Redis; hanya relay.
type OutboxRelay struct {
	outbox   repository.OutboxRepository
	tx       *repository.TxManager
	queue    TaskEnqueuer
	logger   *slog.Logger
	interval time.Duration
	batch    int
}

func NewOutboxRelay(
	outbox repository.OutboxRepository,
	tx *repository.TxManager,
	queue TaskEnqueuer,
	logger *slog.Logger,
	interval time.Duration,
	batch int,
) *OutboxRelay {
	return &OutboxRelay{outbox: outbox, tx: tx, queue: queue, logger: logger,
		interval: interval, batch: batch}
}

// Run berjalan terus sampai ctx dibatalkan.
func (r *OutboxRelay) Run(ctx context.Context) {
	ticker := time.NewTicker(r.interval)
	defer ticker.Stop()

	for {
		n, err := r.RelayOnce(ctx)
		if err != nil {
			r.logger.Warn("relay_delayed",
				slog.Int("published", n), slog.String("error", err.Error()))
		} else if n > 0 {
			r.logger.Info("relay_done", slog.Int("published", n))
		}

		// Satu batch penuh berarti kemungkinan masih ada sisa.
		if err == nil && n == r.batch && ctx.Err() == nil {
			continue
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// RelayOnce mem-publish paling banyak satu batch.
func (r *OutboxRelay) RelayOnce(ctx context.Context) (int, error) {
	var published int
	var enqueueErr error

	err := r.tx.WithTxOnce(ctx, func(tx repository.DBTX) error {
		repo := r.outbox.WithTx(tx)

		events, err := repo.FetchUnpublished(ctx, r.batch)
		if err != nil {
			return err
		}

		ids := make([]int64, 0, len(events))
		for _, e := range events {
			// Berhenti pada kegagalan pertama. Bila Redis mati, event
			// berikutnya pun pasti gagal. Yang belum di-publish tetap NULL.
			if err := r.publish(ctx, e); err != nil {
				enqueueErr = err
				break
			}
			// Ditambahkan SETELAH enqueue berhasil, bukan sebelumnya.
			ids = append(ids, e.ID)
		}

		// Hanya event yang SUDAH berhasil di-enqueue yang ditandai.
		if err := repo.MarkPublished(ctx, ids); err != nil {
			return err
		}
		published = len(ids)
		return nil
	})
	if err != nil {
		return 0, err
	}
	return published, enqueueErr
}

// publish menyerahkan satu event ke queue. Event berpenerima tunggal menjadi
// satu task; course.quota_changed (D.2) di-fan-out menjadi SATU TASK PER
// PESERTA, masing-masing ber-TaskID sendiri. Akibatnya setiap email punya
// siklus retry sendiri: email ke-7 yang gagal tidak mengulang email ke-1..6,
// dan satu alamat yang salah tidak menahan penerima lainnya.
//
// Bila relay mati di tengah fan-out, baris outbox tetap NULL; putaran
// berikutnya mengulang SELURUH event, dan task yang sudah ada ditolak
// ErrTaskIDConflict (dianggap berhasil) — tidak ada task ganda.
func (r *OutboxRelay) publish(ctx context.Context, e model.OutboxEvent) error {
	if e.EventType == model.EventCourseQuotaChanged {
		var ev model.QuotaChangedEvent
		if err := json.Unmarshal(e.Payload, &ev); err != nil {
			return fmt.Errorf("membaca event kuota outbox %d: %w", e.ID, err)
		}
		for _, uid := range ev.UserIDs {
			if err := r.enqueue(ctx, e, uid, fmt.Sprintf("outbox-%d-u%d", e.ID, uid)); err != nil {
				return err
			}
		}
		return nil
	}
	return r.enqueue(ctx, e, 0, fmt.Sprintf("outbox-%d", e.ID))
}

func (r *OutboxRelay) enqueue(ctx context.Context, e model.OutboxEvent, recipientID int, taskID string) error {
	job := model.NotificationJob{
		OutboxID: e.ID, EventType: e.EventType, Payload: e.Payload,
		RecipientID: recipientID,
	}

	// asynq.NewTask menerima payload []byte, bukan struct: serialisasi dulu.
	payload, err := json.Marshal(job)
	if err != nil {
		return fmt.Errorf("menyusun payload task outbox %d: %w", e.ID, err)
	}

	task := asynq.NewTask(model.TaskSendNotification, payload,
		// TaskID yang diturunkan dari id outbox (dan penerima): enqueue
		// ulang yang sama ditolak Redis.
		asynq.TaskID(taskID),
		asynq.Queue(model.QueueNotifications),
		asynq.MaxRetry(5),
		asynq.Timeout(30*time.Second),
		// Task yang selesai disimpan 24 jam agar TaskID-nya tetap tercatat.
		asynq.Retention(24*time.Hour),
	)

	_, err = r.queue.EnqueueContext(ctx, task)
	if errors.Is(err, asynq.ErrTaskIDConflict) {
		// Sudah pernah di-enqueue: bagi relay itu sama dengan berhasil.
		return nil
	}
	if err != nil {
		return fmt.Errorf("enqueue outbox %d: %w", e.ID, err)
	}
	return nil
}
