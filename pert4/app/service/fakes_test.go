package service_test

import (
	"context"
	"strconv"
	"sync"
	"time"

	"latihan-fiber/pert4/app/model"
	"latihan-fiber/pert4/app/repository"
)

// Pastikan di waktu compile bahwa fake memenuhi interface yang ditiru.
// Bila suatu hari interface berubah, baris ini yang pertama kali gagal,
// bukan test yang memakainya.
var (
	_ repository.PortfolioRepository = (*fakePortfolioRepo)(nil)
	_ repository.StudentRepository   = (*fakeStudentRepo)(nil)
)

// fakePortfolioRepo menyimpan portofolio di memory, menggantikan MongoDB.
//
// Mutex diperlukan karena Fiber melayani request di goroutine yang berbeda.
type fakePortfolioRepo struct {
	repository.PortfolioRepository // method lain (mis. TopTechnologies): panic bila terpanggil

	mu         sync.Mutex
	portfolios map[int]model.Portfolio // kunci: student_id
	nextID     int
}

func newFakePortfolioRepo() *fakePortfolioRepo {
	return &fakePortfolioRepo{portfolios: map[int]model.Portfolio{}}
}

func (f *fakePortfolioRepo) newID() string {
	f.nextID++
	return strconv.Itoa(f.nextID)
}

func (f *fakePortfolioRepo) FindByStudent(_ context.Context, studentID int) (model.Portfolio, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	p, ok := f.portfolios[studentID]
	if !ok {
		return model.Portfolio{}, repository.ErrNotFound
	}
	return p, nil
}

// Replace meniru upsert MongoDB: membuat bila belum ada, mengganti bila
// sudah ada. Nilai kedua true bila dokumennya baru dibuat.
func (f *fakePortfolioRepo) Replace(_ context.Context, p model.Portfolio) (model.Portfolio, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	now := time.Now()
	existing, found := f.portfolios[p.StudentID]

	p.ID = existing.ID
	p.CreatedAt = existing.CreatedAt
	if !found {
		p.ID = f.newID()
		p.CreatedAt = now
	}
	p.UpdatedAt = now

	// Proyek lama dibuang dan proyek baru mendapat id baru, seperti di MongoDB.
	projects := make([]model.Project, 0, len(p.Projects))
	for _, pr := range p.Projects {
		pr.ID = f.newID()
		if pr.Technologies == nil {
			pr.Technologies = []string{}
		}
		projects = append(projects, pr)
	}
	p.Projects = projects
	if p.Certificates == nil {
		p.Certificates = []model.Certificate{}
	}

	f.portfolios[p.StudentID] = p
	return p, !found, nil
}

// AddProject meniru batas jumlah proyek di repository sungguhan.
func (f *fakePortfolioRepo) AddProject(_ context.Context, studentID int, pr model.Project) (model.Portfolio, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	p, ok := f.portfolios[studentID]
	if !ok {
		return model.Portfolio{}, repository.ErrNotFound
	}
	if len(p.Projects) >= repository.MaxProjectsPerPortfolio {
		return model.Portfolio{}, repository.ErrProjectLimit
	}
	pr.ID = f.newID()
	if pr.Technologies == nil {
		pr.Technologies = []string{}
	}
	p.Projects = append(p.Projects, pr)
	p.UpdatedAt = time.Now()
	f.portfolios[studentID] = p
	return p, nil
}

func (f *fakePortfolioRepo) RemoveProject(_ context.Context, studentID int, projectID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	p, ok := f.portfolios[studentID]
	if !ok {
		return repository.ErrNotFound
	}
	for i, pr := range p.Projects {
		if pr.ID == projectID {
			p.Projects = append(p.Projects[:i:i], p.Projects[i+1:]...)
			f.portfolios[studentID] = p
			return nil
		}
	}
	return repository.ErrProjectNotFound
}

// fakeStudentRepo hanya mengisi satu method yang dipakai PortfolioService.
type fakeStudentRepo struct {
	repository.StudentRepository

	students map[int]model.Student
}

func (f *fakeStudentRepo) FindByID(_ context.Context, id int) (model.Student, error) {
	s, ok := f.students[id]
	if !ok {
		return model.Student{}, repository.ErrNotFound
	}
	return s, nil
}
