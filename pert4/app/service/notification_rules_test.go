package service

import (
	"errors"
	"testing"

	"latihan-fiber/pert4/app/model"
)

func TestBuildMessage(t *testing.T) {
	user := model.User{Username: "mhsuji", Email: "mhsuji@student.unair.ac.id"}
	ev := model.EnrollmentEvent{
		CourseCode: "IF102", CourseName: "Basis Data Lanjut",
		FromCourseCode: "IF101", FromCourseName: "Pemrograman Backend Lanjut",
	}
	cases := []struct{ event, subject string }{
		{model.EventEnrollmentCreated, "KRS: berhasil terdaftar di IF102 Basis Data Lanjut"},
		{model.EventEnrollmentDropped, "KRS: keluar dari IF102 Basis Data Lanjut"},
		{model.EventEnrollmentSwapped, "KRS: pindah dari IF101 Pemrograman Backend Lanjut ke IF102 Basis Data Lanjut"},
	}
	for _, c := range cases {
		msg, err := BuildMessage(c.event, ev, user)
		if err != nil {
			t.Fatalf("%s: error tak terduga: %v", c.event, err)
		}
		if msg.Subject != c.subject {
			t.Errorf("%s: subject = %q, harap %q", c.event, msg.Subject, c.subject)
		}
		if msg.To != user.Email {
			t.Errorf("%s: To = %q", c.event, msg.To)
		}
	}
}

func TestBuildMessageUnknownEvent(t *testing.T) {
	_, err := BuildMessage("enrollment.exploded", model.EnrollmentEvent{}, model.User{})
	if !errors.Is(err, errUnknownEvent) {
		t.Fatalf("harap errUnknownEvent, dapat %v", err)
	}
}

func TestBuildQuotaMessage(t *testing.T) {
	msg := BuildQuotaMessage(
		model.QuotaChangedEvent{CourseCode: "IF308", CourseName: "Visi Komputer", Quota: 50},
		model.User{Username: "mhs001", Email: "mhs001@student.unair.ac.id"})
	want := "KRS: kuota IF308 Visi Komputer berubah menjadi 50"
	if msg.Subject != want {
		t.Errorf("subject = %q, harap %q", msg.Subject, want)
	}
}
