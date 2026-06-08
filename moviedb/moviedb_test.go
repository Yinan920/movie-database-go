package moviedb

import (
	"database/sql"
	"testing"

	_ "github.com/duckdb/duckdb-go/v2"
)

// newTestStore spins up an in-memory DuckDB, builds the four tables, and fills
// them with a tiny, hand-checked synthetic dataset. Because the numbers are
// known, every expected query result can be reasoned about by hand.
func newTestStore(t *testing.T) *Store {
	t.Helper()

	db, err := sql.Open("duckdb", "") // empty path => in-memory database
	if err != nil {
		t.Fatalf("open in-memory duckdb: %v", err)
	}
	t.Cleanup(func() { db.Close() })

	schema := []string{
		`CREATE TABLE movies (movie_id BIGINT, name VARCHAR, year INTEGER, rank DOUBLE)`,
		`CREATE TABLE genres (movie_id BIGINT, genre VARCHAR)`,
		`CREATE TABLE actors (actor_id BIGINT, first_name VARCHAR, last_name VARCHAR, gender VARCHAR)`,
		`CREATE TABLE roles  (actor_id BIGINT, movie_id BIGINT, role VARCHAR)`,
	}
	for _, ddl := range schema {
		if _, err := db.Exec(ddl); err != nil {
			t.Fatalf("create table: %v", err)
		}
	}

	// Three movies. Drama averages (8.0+6.0)/2 = 7.0; Comedy is a single 4.0.
	seed := []string{
		`INSERT INTO movies VALUES
			(1, 'Alpha', 2001, 8.0),
			(2, 'Beta',  2002, 6.0),
			(3, 'Gamma', 2003, 4.0)`,
		`INSERT INTO genres VALUES
			(1, 'Drama'), (2, 'Drama'), (3, 'Comedy')`,
		`INSERT INTO actors VALUES
			(10, 'Ada', 'Lovelace', 'F'),
			(20, 'Alan', 'Turing', 'M')`,
		// Ada appears in 2 films, Alan in 1.
		`INSERT INTO roles VALUES
			(10, 1, 'Lead'), (10, 2, 'Support'), (20, 1, 'Cameo')`,
	}
	for _, stmt := range seed {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatalf("seed data: %v", err)
		}
	}
	return OpenDB(db)
}

func TestGenreRatings(t *testing.T) {
	store := newTestStore(t)

	// minMovies = 1 keeps both genres; Drama (7.0) must rank above Comedy (4.0).
	stats, err := store.GenreRatings(1)
	if err != nil {
		t.Fatalf("GenreRatings: %v", err)
	}
	if len(stats) != 2 {
		t.Fatalf("want 2 genres, got %d", len(stats))
	}
	if stats[0].Genre != "Drama" || stats[0].AvgRank != 7.0 {
		t.Errorf("top genre = %+v, want Drama @ 7.0", stats[0])
	}
	if stats[0].MovieCount != 2 {
		t.Errorf("Drama movie count = %d, want 2", stats[0].MovieCount)
	}

	// minMovies = 2 should drop the single-movie Comedy genre entirely.
	stats, err = store.GenreRatings(2)
	if err != nil {
		t.Fatalf("GenreRatings(2): %v", err)
	}
	if len(stats) != 1 || stats[0].Genre != "Drama" {
		t.Errorf("with minMovies=2 want only Drama, got %+v", stats)
	}
}

func TestTopMoviesByGenre(t *testing.T) {
	store := newTestStore(t)

	movies, err := store.TopMoviesByGenre("Drama", 10)
	if err != nil {
		t.Fatalf("TopMoviesByGenre: %v", err)
	}
	if len(movies) != 2 {
		t.Fatalf("want 2 Drama movies, got %d", len(movies))
	}
	if movies[0].Name != "Alpha" || movies[0].Rank != 8.0 {
		t.Errorf("best Drama = %+v, want Alpha @ 8.0", movies[0])
	}

	if none, _ := store.TopMoviesByGenre("Western", 10); len(none) != 0 {
		t.Errorf("absent genre should return no rows, got %d", len(none))
	}
}

func TestTopActorsByFilmCount(t *testing.T) {
	store := newTestStore(t)

	actors, err := store.TopActorsByFilmCount(10)
	if err != nil {
		t.Fatalf("TopActorsByFilmCount: %v", err)
	}
	if len(actors) != 2 {
		t.Fatalf("want 2 actors, got %d", len(actors))
	}
	if actors[0].LastName != "Lovelace" || actors[0].FilmCount != 2 {
		t.Errorf("most prolific = %+v, want Lovelace with 2 films", actors[0])
	}
}

func TestSearchAndGenres(t *testing.T) {
	store := newTestStore(t)

	// Case-insensitive substring match.
	hits, err := store.SearchMoviesByTitle("alph", 10)
	if err != nil {
		t.Fatalf("SearchMoviesByTitle: %v", err)
	}
	if len(hits) != 1 || hits[0].Name != "Alpha" {
		t.Errorf("search 'alph' = %+v, want single Alpha", hits)
	}

	genres, err := store.Genres()
	if err != nil {
		t.Fatalf("Genres: %v", err)
	}
	// DISTINCT + ORDER BY: Comedy then Drama.
	if len(genres) != 2 || genres[0] != "Comedy" || genres[1] != "Drama" {
		t.Errorf("genres = %v, want [Comedy Drama]", genres)
	}
}

// BenchmarkGenreRatings measures the headline JOIN against the synthetic data.
// Run with:  go test -bench . -benchmem ./moviedb
func BenchmarkGenreRatings(b *testing.B) {
	db, err := sql.Open("duckdb", "")
	if err != nil {
		b.Fatalf("open: %v", err)
	}
	defer db.Close()
	for _, ddl := range []string{
		`CREATE TABLE movies (movie_id BIGINT, name VARCHAR, year INTEGER, rank DOUBLE)`,
		`CREATE TABLE genres (movie_id BIGINT, genre VARCHAR)`,
	} {
		if _, err := db.Exec(ddl); err != nil {
			b.Fatal(err)
		}
	}
	db.Exec(`INSERT INTO movies VALUES (1,'A',2001,8.0),(2,'B',2002,6.0),(3,'C',2003,4.0)`)
	db.Exec(`INSERT INTO genres VALUES (1,'Drama'),(2,'Drama'),(3,'Comedy')`)
	store := OpenDB(db)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := store.GenreRatings(1); err != nil {
			b.Fatal(err)
		}
	}
}
