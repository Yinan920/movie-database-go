// Package moviedb is a small, reusable data-access layer over the movie
// DuckDB database. It hides the SQL behind typed Go functions so callers (the
// CLI, tests, or any future application) work with structs instead of raw rows.
package moviedb

import (
	"database/sql"
	"fmt"

	_ "github.com/duckdb/duckdb-go/v2" // registers the "duckdb" database/sql driver
)

// Store wraps a database/sql handle to the movie database.
type Store struct {
	db *sql.DB
}

// Movie is one row of the movies table. Rank is the IMDb rating (0–10).
type Movie struct {
	ID   int64
	Name string
	Year int
	Rank float64
}

// GenreStat summarises the movies of a single genre.
type GenreStat struct {
	Genre      string
	MovieCount int
	AvgRank    float64
}

// ActorStat reports how many films an actor appears in.
type ActorStat struct {
	FirstName string
	LastName  string
	FilmCount int
}

// Open connects to the DuckDB file in read-only mode. Read-only is correct
// here: the Go application only queries data that Python has already loaded,
// and it lets several readers share the file safely.
func Open(path string) (*Store, error) {
	db, err := sql.Open("duckdb", path+"?access_mode=read_only")
	if err != nil {
		return nil, fmt.Errorf("open duckdb %q: %w", path, err)
	}
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, fmt.Errorf("connect to %q: %w", path, err)
	}
	return &Store{db: db}, nil
}

// OpenDB wraps an existing *sql.DB. Tests use it to inject an in-memory
// database that holds synthetic data.
func OpenDB(db *sql.DB) *Store {
	return &Store{db: db}
}

// Close releases the underlying connection pool.
func (s *Store) Close() error {
	return s.db.Close()
}

// GenreRatings answers the headline question of the assignment — which genres
// receive the highest ratings — by joining movies to genres and averaging the
// rank per genre. minMovies filters out tiny genres whose averages are noisy.
func (s *Store) GenreRatings(minMovies int) ([]GenreStat, error) {
	const query = `
		SELECT g.genre, COUNT(*) AS movie_count, AVG(m.rank) AS avg_rank
		FROM movies m
		JOIN genres g ON m.movie_id = g.movie_id
		GROUP BY g.genre
		HAVING COUNT(*) >= ?
		ORDER BY avg_rank DESC`

	rows, err := s.db.Query(query, minMovies)
	if err != nil {
		return nil, fmt.Errorf("genre ratings query: %w", err)
	}
	defer rows.Close()

	var stats []GenreStat
	for rows.Next() {
		var stat GenreStat
		if err := rows.Scan(&stat.Genre, &stat.MovieCount, &stat.AvgRank); err != nil {
			return nil, fmt.Errorf("scan genre row: %w", err)
		}
		stats = append(stats, stat)
	}
	return stats, rows.Err()
}

// TopMoviesByGenre returns the highest-rated movies within one genre.
func (s *Store) TopMoviesByGenre(genre string, limit int) ([]Movie, error) {
	// genre is user input and is bound as a parameter; limit is a trusted
	// in-code integer, so it is formatted directly (some engines reject a
	// bound parameter in LIMIT).
	query := fmt.Sprintf(`
		SELECT m.movie_id, m.name, m.year, m.rank
		FROM movies m
		JOIN genres g ON m.movie_id = g.movie_id
		WHERE g.genre = ?
		ORDER BY m.rank DESC, m.name
		LIMIT %d`, limit)

	rows, err := s.db.Query(query, genre)
	if err != nil {
		return nil, fmt.Errorf("top movies query: %w", err)
	}
	defer rows.Close()

	return scanMovies(rows)
}

// TopActorsByFilmCount lists the actors appearing in the most films, joining
// actors to roles.
func (s *Store) TopActorsByFilmCount(limit int) ([]ActorStat, error) {
	query := fmt.Sprintf(`
		SELECT a.first_name, a.last_name, COUNT(*) AS film_count
		FROM actors a
		JOIN roles r ON a.actor_id = r.actor_id
		GROUP BY a.actor_id, a.first_name, a.last_name
		ORDER BY film_count DESC, a.last_name
		LIMIT %d`, limit)

	rows, err := s.db.Query(query)
	if err != nil {
		return nil, fmt.Errorf("top actors query: %w", err)
	}
	defer rows.Close()

	var stats []ActorStat
	for rows.Next() {
		var stat ActorStat
		if err := rows.Scan(&stat.FirstName, &stat.LastName, &stat.FilmCount); err != nil {
			return nil, fmt.Errorf("scan actor row: %w", err)
		}
		stats = append(stats, stat)
	}
	return stats, rows.Err()
}

// SearchMoviesByTitle finds movies whose title contains keyword (case-insensitive).
func (s *Store) SearchMoviesByTitle(keyword string, limit int) ([]Movie, error) {
	query := fmt.Sprintf(`
		SELECT movie_id, name, year, rank
		FROM movies
		WHERE name ILIKE '%%' || ? || '%%'
		ORDER BY rank DESC, name
		LIMIT %d`, limit)

	rows, err := s.db.Query(query, keyword)
	if err != nil {
		return nil, fmt.Errorf("search movies query: %w", err)
	}
	defer rows.Close()

	return scanMovies(rows)
}

// Genres returns the distinct genre names, sorted. The CLI uses this both to
// show users their options and to validate the genre they type.
func (s *Store) Genres() ([]string, error) {
	rows, err := s.db.Query(`SELECT DISTINCT genre FROM genres ORDER BY genre`)
	if err != nil {
		return nil, fmt.Errorf("genres query: %w", err)
	}
	defer rows.Close()

	var genres []string
	for rows.Next() {
		var genre string
		if err := rows.Scan(&genre); err != nil {
			return nil, fmt.Errorf("scan genre name: %w", err)
		}
		genres = append(genres, genre)
	}
	return genres, rows.Err()
}

// scanMovies turns a movies-shaped result set into a slice. Both movie queries
// share it so the row-scanning logic lives in exactly one place.
func scanMovies(rows *sql.Rows) ([]Movie, error) {
	var movies []Movie
	for rows.Next() {
		var m Movie
		if err := rows.Scan(&m.ID, &m.Name, &m.Year, &m.Rank); err != nil {
			return nil, fmt.Errorf("scan movie row: %w", err)
		}
		movies = append(movies, m)
	}
	return movies, rows.Err()
}
