// Alat uji Modul 11 — BUKAN bagian aplikasi, tidak ikut di-deploy.
//
//	go run ./tools/redeliver -outbox <id> -copies 5
//
// Mengirim N salinan task untuk SATU event outbox langsung ke Redis,
// meniru "task yang sama datang berkali-kali" (at-least-once). Salinan
// sengaja dibuat TANPA TaskID: dengan TaskID "outbox-<id>" Redis akan
// menolak salinan kedua dan seterusnya, dan idempotency worker tidak teruji.
//
// Relay tetap akan menambahkan satu task lagi (ber-TaskID) saat worker
// menyala, sehingga total yang dikerjakan = copies + 1.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/hibiken/asynq"

	"latihan-fiber/pert4/app/model"
	"latihan-fiber/pert4/config"
	"latihan-fiber/pert4/database"
)

func main() {
	outboxID := flag.Int64("outbox", 0, "id baris tabel outbox")
	copies := flag.Int("copies", 5, "jumlah salinan task")
	flag.Parse()
	if *outboxID <= 0 || *copies <= 0 {
		fmt.Fprintln(os.Stderr, "pemakaian: go run ./tools/redeliver -outbox <id> -copies <n>")
		os.Exit(2)
	}

	config.LoadEnv()
	pool := database.NewPostgresPool()
	defer pool.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	var ev model.OutboxEvent
	err := pool.QueryRow(ctx,
		`SELECT id, event_type, payload FROM outbox WHERE id = $1`, *outboxID,
	).Scan(&ev.ID, &ev.EventType, &ev.Payload)
	if err != nil {
		fmt.Fprintln(os.Stderr, "outbox tidak ditemukan:", err)
		os.Exit(1)
	}

	// Event berpenerima banyak (course.quota_changed) dikirim ulang untuk
	// SETIAP penerima, meniru fan-out relay tetapi tanpa TaskID.
	recipients := []int{0}
	if ev.EventType == model.EventCourseQuotaChanged {
		var qe model.QuotaChangedEvent
		if err := json.Unmarshal(ev.Payload, &qe); err != nil {
			fmt.Fprintln(os.Stderr, "payload event kuota rusak:", err)
			os.Exit(1)
		}
		recipients = qe.UserIDs
	}

	client := asynq.NewClient(config.RedisOpt())
	defer client.Close()

	total := 0
	for _, uid := range recipients {
		payload, err := json.Marshal(model.NotificationJob{
			OutboxID: ev.ID, EventType: ev.EventType, Payload: ev.Payload,
			RecipientID: uid,
		})
		if err != nil {
			fmt.Fprintln(os.Stderr, "gagal menyusun payload:", err)
			os.Exit(1)
		}
		for i := 1; i <= *copies; i++ {
			task := asynq.NewTask(model.TaskSendNotification, payload,
				asynq.Queue(model.QueueNotifications),
				asynq.MaxRetry(5),
				asynq.Timeout(30*time.Second),
				asynq.Retention(24*time.Hour),
			)
			if _, err := client.EnqueueContext(ctx, task); err != nil {
				fmt.Fprintf(os.Stderr, "salinan %d gagal: %v\n", i, err)
				os.Exit(1)
			}
			total++
		}
	}
	fmt.Printf("%d task (%d salinan x %d penerima) untuk outbox %d (%s) masuk ke queue %q\n",
		total, *copies, len(recipients), ev.ID, ev.EventType, model.QueueNotifications)
}
