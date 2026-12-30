-- Migration 010: idempotency key notifikasi menjadi (outbox_id, user_id) — D.2 Modul 11
--   psql -U postgres -d praktikum_backend -f migrations/010_notification_recipient_key.sql
--
-- Sebelumnya UNIQUE (outbox_id): satu event = satu notifikasi. Event
-- course.quota_changed menghasilkan BANYAK notifikasi (satu per peserta),
-- sehingga kunci lama menolak penerima ke-2 dan seterusnya.
--
-- Kunci baru (outbox_id, user_id) berarti "event ini, untuk penerima ini,
-- hanya boleh tercatat sekali". Event lama (satu penerima per event) tetap
-- terlindungi persis seperti sebelumnya, karena pasangannya tetap unik.
--
-- Urutan deploy: jalankan migration ini SEBELUM menyalakan kode baru. Kode lama
-- memakai ON CONFLICT (outbox_id) yang tidak punya constraint pasangan lagi.
BEGIN;

ALTER TABLE notifications DROP CONSTRAINT IF EXISTS notifications_outbox_unique;
ALTER TABLE notifications DROP CONSTRAINT IF EXISTS notifications_outbox_user_unique;
ALTER TABLE notifications
    ADD CONSTRAINT notifications_outbox_user_unique UNIQUE (outbox_id, user_id);

COMMIT;
