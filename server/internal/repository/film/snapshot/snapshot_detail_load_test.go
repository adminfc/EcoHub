package snapshot

import (
	"errors"
	"fmt"
	"testing"

	"server/internal/infra/db"
	"server/internal/model"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func openDetailLoadTestDB(t *testing.T, migrate bool) {
	t.Helper()
	gdb, err := gorm.Open(sqlite.Open(fmt.Sprintf("file:%s?mode=memory&cache=shared", t.Name())), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if migrate {
		if err := gdb.AutoMigrate(&model.MovieDetailInfo{}); err != nil {
			t.Fatalf("migrate: %v", err)
		}
	}
	orig := db.Mdb
	db.Mdb = gdb
	t.Cleanup(func() { db.Mdb = orig })
}

func TestLoadMovieDetailBySnapshot_MissingVsError(t *testing.T) {
	t.Run("missing record", func(t *testing.T) {
		openDetailLoadTestDB(t, true)
		_, _, err := LoadMovieDetailBySnapshot(model.FilmListSnapshot{Mid: 42})
		if !errors.Is(err, ErrMovieDetailMissing) {
			t.Fatalf("expected ErrMovieDetailMissing, got %v", err)
		}
		if exists, err := CheckMovieDetailExists(42); err != nil || exists {
			t.Fatalf("expected (false, nil), got (%v, %v)", exists, err)
		}
	})

	t.Run("query failure is not missing", func(t *testing.T) {
		openDetailLoadTestDB(t, false) // 无表，模拟数据库查询失败
		_, _, err := LoadMovieDetailBySnapshot(model.FilmListSnapshot{Mid: 42})
		if err == nil || errors.Is(err, ErrMovieDetailMissing) {
			t.Fatalf("query failure must not be reported as missing, got %v", err)
		}
		if _, err := CheckMovieDetailExists(42); err == nil {
			t.Fatalf("expected error from CheckMovieDetailExists")
		}
		if !HasMovieDetail(42) {
			t.Fatalf("HasMovieDetail must not report missing on query failure")
		}
	})

	t.Run("corrupt content is not missing", func(t *testing.T) {
		openDetailLoadTestDB(t, true)
		db.Mdb.Create(&model.MovieDetailInfo{Mid: 7, Content: "{bad"})
		_, _, err := LoadMovieDetailBySnapshot(model.FilmListSnapshot{Mid: 7})
		if err == nil || errors.Is(err, ErrMovieDetailMissing) {
			t.Fatalf("corrupt content must not be reported as missing, got %v", err)
		}
	})
}
