package repository

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"latihan-fiber/pert4/app/model"
)

var (
	ErrInvalidID       = errors.New("format id tidak valid")
	ErrProjectLimit    = errors.New("jumlah proyek sudah mencapai batas")
	ErrProjectNotFound = errors.New("proyek tidak ditemukan")
)

// MaxProjectsPerPortfolio membatasi pertumbuhan array projects. Satu dokumen
// MongoDB maksimal 16 MB, sehingga batas ini mencegah mahasiswa menaruh ratusan proyek di portofolio.
const MaxProjectsPerPortfolio = 20

type PortfolioRepository interface {
	EnsureIndexes(ctx context.Context) error
	FindByStudent(ctx context.Context, studentID int) (model.Portfolio, error)
	// Replace membuat atau mengganti portofolio. Nilai kedua true bila
	// dokumennya baru dibuat.
	Replace(ctx context.Context, p model.Portfolio) (model.Portfolio, bool, error)
	AddProject(ctx context.Context, studentID int, p model.Project) (model.Portfolio, error)
	RemoveProject(ctx context.Context, studentID int, projectID string) error
	TopTechnologies(ctx context.Context, limit int) ([]model.TechnologyStat, error)
}

// ---------- bentuk dokumen di MongoDB ----------

type portfolioDocument struct {
	ID           bson.ObjectID         `bson:"_id,omitempty"`
	StudentID    int                   `bson:"student_id"`
	Headline     string                `bson:"headline"`
	Bio          string                `bson:"bio"`
	Projects     []projectDocument     `bson:"projects"`
	Certificates []certificateDocument `bson:"certificates"`
	CreatedAt    time.Time             `bson:"created_at"`
	UpdatedAt    time.Time             `bson:"updated_at"`
}

type projectDocument struct {
	ID           bson.ObjectID `bson:"_id"`
	Title        string        `bson:"title"`
	Technologies []string      `bson:"technologies"`
	URL          string        `bson:"url"`
	Year         int           `bson:"year"`
}

type certificateDocument struct {
	Name     string    `bson:"name"`
	Issuer   string    `bson:"issuer"`
	IssuedAt time.Time `bson:"issued_at"`
}

func newProjectDocument(p model.Project) projectDocument {
	techs := p.Technologies
	if techs == nil {
		techs = []string{}
	}
	return projectDocument{
		ID: bson.NewObjectID(), Title: p.Title, Technologies: techs, URL: p.URL, Year: p.Year,
	}
}

func (d portfolioDocument) toModel() model.Portfolio {
	projects := make([]model.Project, 0, len(d.Projects))
	for _, p := range d.Projects {
		techs := p.Technologies
		if techs == nil {
			techs = []string{}
		}
		projects = append(projects, model.Project{
			ID: p.ID.Hex(), Title: p.Title, Technologies: techs, URL: p.URL, Year: p.Year,
		})
	}
	certs := make([]model.Certificate, 0, len(d.Certificates))
	for _, c := range d.Certificates {
		certs = append(certs, model.Certificate{Name: c.Name, Issuer: c.Issuer, IssuedAt: c.IssuedAt})
	}
	return model.Portfolio{
		ID: d.ID.Hex(), StudentID: d.StudentID, Headline: d.Headline, Bio: d.Bio,
		Projects: projects, Certificates: certs, CreatedAt: d.CreatedAt, UpdatedAt: d.UpdatedAt,
	}
}

type portfolioMongoRepository struct{ coll *mongo.Collection }

func NewPortfolioRepository(db *mongo.Database) PortfolioRepository {
	return &portfolioMongoRepository{coll: db.Collection("student_portfolios")}
}

// now membulatkan waktu ke milidetik. Tipe date pada BSON hanya menyimpan
// sampai milidetik, sedangkan time.Time di Go menyimpan sampai nanodetik.
// Tanpa pembulatan, nilai pada response POST/PUT berbeda dari nilai yang
// dibaca kembali dari database.
func now() time.Time { return time.Now().UTC().Truncate(time.Millisecond) }

func parseID(id string) (bson.ObjectID, error) {
	oid, err := bson.ObjectIDFromHex(id)
	if err != nil {
		return bson.ObjectID{}, ErrInvalidID
	}
	return oid, nil
}

// EnsureIndexes dijalankan sekali saat aplikasi menyala; aman dipanggil
// berulang kali.
//
// Hanya satu index yang dibutuhkan:
//   - student_id UNIK: menjaga "satu mahasiswa satu portofolio" di tingkat
//     database (bukan hanya di kode), sekaligus melayani SEMUA endpoint per
//     mahasiswa (GET/PUT/POST/DELETE selalu mencari lewat student_id).
//
// Endpoint statistik teknologi memindai seluruh collection secara sengaja
// (ia memang menghitung semua portofolio), sehingga index tambahan tidak
// membantunya.
func (r *portfolioMongoRepository) EnsureIndexes(ctx context.Context) error {
	_, err := r.coll.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys:    bson.D{{Key: "student_id", Value: 1}},
		Options: options.Index().SetUnique(true).SetName("student_unique"),
	})
	if err != nil {
		return fmt.Errorf("membuat index student_portfolios: %w", err)
	}
	return nil
}

func (r *portfolioMongoRepository) FindByStudent(ctx context.Context, studentID int) (model.Portfolio, error) {
	var doc portfolioDocument
	if err := r.coll.FindOne(ctx, bson.M{"student_id": studentID}).Decode(&doc); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return model.Portfolio{}, ErrNotFound
		}
		return model.Portfolio{}, fmt.Errorf("mengambil portofolio: %w", err)
	}
	return doc.toModel(), nil
}

// Replace membuat portofolio bila belum ada, atau menggantikan isinya bila
// sudah ada, dalam SATU operasi upsert.
//
// $setOnInsert hanya berlaku saat dokumen dibuat, sehingga created_at tidak
// ikut berubah ketika portofolio diganti. student_id tidak perlu ditulis di
// $setOnInsert: pada upsert, field yang dipakai sebagai syarat kesamaan di
// filter otomatis ikut masuk ke dokumen baru.
//
// Proyek lama dibuang seluruhnya dan proyek baru mendapat _id baru — itulah
// arti "mengganti" pada PUT.
func (r *portfolioMongoRepository) Replace(ctx context.Context, p model.Portfolio) (model.Portfolio, bool, error) {
	t := now()

	projects := make([]projectDocument, 0, len(p.Projects))
	for _, pr := range p.Projects {
		projects = append(projects, newProjectDocument(pr))
	}
	certs := make([]certificateDocument, 0, len(p.Certificates))
	for _, c := range p.Certificates {
		certs = append(certs, certificateDocument{Name: c.Name, Issuer: c.Issuer, IssuedAt: c.IssuedAt.UTC()})
	}

	update := bson.M{
		"$set": bson.M{
			"headline": p.Headline, "bio": p.Bio,
			"projects": projects, "certificates": certs,
			"updated_at": t,
		},
		"$setOnInsert": bson.M{"created_at": t},
	}
	filter := bson.M{"student_id": p.StudentID}

	// Dua upsert serentak pada dokumen yang belum ada dapat berakhir dengan
	// duplicate key pada salah satunya (perilaku yang didokumentasikan
	// MongoDB). Mengulang SEKALI cukup: pada percobaan kedua dokumennya sudah
	// ada, sehingga yang terjadi adalah update biasa.
	var res *mongo.UpdateResult
	var err error
	for attempt := 0; attempt < 2; attempt++ {
		res, err = r.coll.UpdateOne(ctx, filter, update, options.UpdateOne().SetUpsert(true))
		if err == nil || !mongo.IsDuplicateKeyError(err) {
			break
		}
	}
	if err != nil {
		return model.Portfolio{}, false, fmt.Errorf("menyimpan portofolio: %w", err)
	}

	saved, err := r.FindByStudent(ctx, p.StudentID)
	if err != nil {
		return model.Portfolio{}, false, err
	}
	return saved, res.UpsertedCount > 0, nil
}

// AddProject menambahkan satu proyek ke dalam array projects.
//
// Syarat "projects.19 tidak ada" berarti array belum berisi 20 elemen
// (indeks 0 sampai 19). Pemeriksaan batas dan penambahan terjadi dalam satu
// operasi atomik, sehingga dua permintaan serentak tidak dapat sama-sama
// lolos ketika tinggal satu tempat tersisa.
func (r *portfolioMongoRepository) AddProject(ctx context.Context, studentID int, p model.Project) (model.Portfolio, error) {
	limitField := "projects." + strconv.Itoa(MaxProjectsPerPortfolio-1)

	var updated portfolioDocument
	err := r.coll.FindOneAndUpdate(ctx,
		bson.M{"student_id": studentID, limitField: bson.M{"$exists": false}},
		bson.M{
			"$push": bson.M{"projects": newProjectDocument(p)},
			"$set":  bson.M{"updated_at": now()},
		},
		options.FindOneAndUpdate().SetReturnDocument(options.After),
	).Decode(&updated)
	if err == nil {
		return updated.toModel(), nil
	}
	if !errors.Is(err, mongo.ErrNoDocuments) {
		return model.Portfolio{}, fmt.Errorf("menambah proyek: %w", err)
	}

	// Tidak ada dokumen yang cocok: portofolionya tidak ada, atau penuh.
	count, err := r.coll.CountDocuments(ctx, bson.M{"student_id": studentID})
	if err != nil {
		return model.Portfolio{}, fmt.Errorf("memeriksa portofolio: %w", err)
	}
	if count == 0 {
		return model.Portfolio{}, ErrNotFound
	}
	return model.Portfolio{}, ErrProjectLimit
}

// RemoveProject menghapus satu proyek dengan $pull.
//
// Filter memuat "projects._id", sehingga dokumen hanya cocok bila proyeknya
// memang ada. Dengan begitu MatchedCount == 0 berarti "portofolio atau
// proyeknya tidak ada" — tidak ada pura-pura sukses (pelajaran Modul 9).
func (r *portfolioMongoRepository) RemoveProject(ctx context.Context, studentID int, projectID string) error {
	pid, err := parseID(projectID)
	if err != nil {
		return err
	}

	res, err := r.coll.UpdateOne(ctx,
		bson.M{"student_id": studentID, "projects._id": pid},
		bson.M{
			"$pull": bson.M{"projects": bson.M{"_id": pid}},
			"$set":  bson.M{"updated_at": now()},
		},
	)
	if err != nil {
		return fmt.Errorf("menghapus proyek: %w", err)
	}
	if res.MatchedCount > 0 {
		return nil
	}

	count, err := r.coll.CountDocuments(ctx, bson.M{"student_id": studentID})
	if err != nil {
		return fmt.Errorf("memeriksa portofolio: %w", err)
	}
	if count == 0 {
		return ErrNotFound
	}
	return ErrProjectNotFound
}

// TopTechnologies menghitung teknologi yang paling banyak dipakai di seluruh
// portofolio.
//
// Dua kali $unwind: yang pertama memecah array projects (satu dokumen
// per proyek), yang kedua memecah array technologies di dalam proyek itu
// (satu dokumen per pasangan proyek-teknologi). Barulah $group dapat
// menghitung. Teknologi sudah dinormalisasi (huruf kecil, tanpa duplikat
// dalam satu proyek) oleh service, sehingga "Go" dan "go" tidak terhitung
// terpisah dan satu proyek tidak menghitung teknologi yang sama dua kali.
func (r *portfolioMongoRepository) TopTechnologies(ctx context.Context, limit int) ([]model.TechnologyStat, error) {
	pipeline := mongo.Pipeline{
		{{Key: "$unwind", Value: "$projects"}},
		{{Key: "$unwind", Value: "$projects.technologies"}},
		{{Key: "$group", Value: bson.M{
			"_id":      "$projects.technologies",
			"projects": bson.M{"$sum": 1},
			// Satu mahasiswa yang memakai teknologi sama di banyak proyek
			// tetap terhitung SATU mahasiswa.
			"students": bson.M{"$addToSet": "$student_id"},
		}}},
		{{Key: "$project", Value: bson.M{
			"projects": 1,
			"students": bson.M{"$size": "$students"},
		}}},
		// _id ikut diurutkan agar hasil deterministik saat jumlahnya sama.
		{{Key: "$sort", Value: bson.D{{Key: "projects", Value: -1}, {Key: "_id", Value: 1}}}},
		{{Key: "$limit", Value: limit}},
	}

	cursor, err := r.coll.Aggregate(ctx, pipeline)
	if err != nil {
		return nil, fmt.Errorf("menghitung teknologi: %w", err)
	}
	defer cursor.Close(ctx)

	var rows []struct {
		Technology string `bson:"_id"`
		Projects   int    `bson:"projects"`
		Students   int    `bson:"students"`
	}
	if err := cursor.All(ctx, &rows); err != nil {
		return nil, fmt.Errorf("membaca statistik teknologi: %w", err)
	}

	result := make([]model.TechnologyStat, 0, len(rows))
	for _, row := range rows {
		result = append(result, model.TechnologyStat{
			Technology: row.Technology, ProjectCount: row.Projects, StudentCount: row.Students,
		})
	}
	return result, nil
}
