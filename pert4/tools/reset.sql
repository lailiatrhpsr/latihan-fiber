-- Reset sebelum setiap uji beban (hanya menyentuh akun mhs001-mhs060).
DELETE FROM enrollments WHERE user_id IN (SELECT id FROM users WHERE username LIKE 'mhs%');
UPDATE courses c SET enrolled_count = (SELECT COUNT(*) FROM enrollments e WHERE e.course_id = c.id);

-- Reset D.3: lepas semua penetapan pembimbing milik student uji (nim LIKE 'LT%').
DELETE FROM supervisions WHERE student_id IN (SELECT id FROM students WHERE nim LIKE 'LT%');
UPDATE supervisors s SET supervised_count = (SELECT COUNT(*) FROM supervisions v WHERE v.supervisor_id = s.id);
