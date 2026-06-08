// Command movieapp is an interactive command-line front end to the personal
// movie database. It opens the DuckDB file that the Python loader produced and
// lets the user explore it through a small menu of JOIN-backed queries.
package main

import (
	"bufio"
	"flag"
	"fmt"
	"log"
	"os"
	"strings"

	"github.com/Yinan920/movie-database-go/moviedb"
)

const defaultLimit = 10

func main() {
	dbPath := flag.String("db", "movies.duckdb", "path to the DuckDB database file")
	flag.Parse()

	// Logs go to stderr so they never mix with the menu the user reads on stdout.
	logger := log.New(os.Stderr, "movieapp ", log.Ltime)

	store, err := moviedb.Open(*dbPath)
	if err != nil {
		logger.Fatalf("could not open database: %v\n"+
			"Did you build it first?  Run:  python3 python/build_database.py", err)
	}
	defer store.Close()

	genres, err := store.Genres()
	if err != nil {
		logger.Fatalf("could not read genre list: %v", err)
	}

	logger.Printf("connected to %s", *dbPath)
	runMenu(store, genres)
}

// runMenu drives the read–evaluate–print loop until the user chooses to quit.
func runMenu(store *moviedb.Store, genres []string) {
	reader := bufio.NewScanner(os.Stdin)
	fmt.Println("\n🎬  Personal Movie Database  (IMDb extract, movies from 2000–2004)")

	for {
		printMenu()
		choice, ok := prompt(reader, "Choose 1–5: ")
		if !ok {
			return // stdin closed (e.g. piped input ended)
		}

		switch choice {
		case "1":
			showGenreRatings(store)
		case "2":
			showTopMoviesByGenre(store, genres, reader)
		case "3":
			showTopActors(store)
		case "4":
			showTitleSearch(store, reader)
		case "5", "q", "quit", "exit":
			fmt.Println("Goodbye! 👋")
			return
		default:
			fmt.Printf("\n  %q is not a valid choice — please enter a number from 1 to 5.\n", choice)
		}
	}
}

func printMenu() {
	fmt.Println(strings.Repeat("─", 56))
	fmt.Println("  1) Average rating by genre (highest first)")
	fmt.Println("  2) Top movies in a chosen genre")
	fmt.Println("  3) Most prolific actors")
	fmt.Println("  4) Search movies by title keyword")
	fmt.Println("  5) Quit")
	fmt.Println(strings.Repeat("─", 56))
}

func showGenreRatings(store *moviedb.Store) {
	// Require at least 30 movies so a one-film genre cannot top the chart.
	stats, err := store.GenreRatings(30)
	if err != nil {
		fmt.Println("  Query failed:", err)
		return
	}
	fmt.Printf("\n  %-14s %8s %10s\n", "Genre", "Movies", "Avg rank")
	for _, s := range stats {
		fmt.Printf("  %-14s %8d %10.2f\n", s.Genre, s.MovieCount, s.AvgRank)
	}
}

func showTopMoviesByGenre(store *moviedb.Store, genres []string, reader *bufio.Scanner) {
	fmt.Println("\n  Available genres:")
	fmt.Println("   ", strings.Join(genres, ", "))

	genre, ok := prompt(reader, "Enter a genre: ")
	if !ok {
		return
	}
	canonical, valid := matchGenre(genre, genres)
	if !valid {
		fmt.Printf("  %q is not one of the listed genres. Check the spelling and try again.\n", genre)
		return
	}

	movies, err := store.TopMoviesByGenre(canonical, defaultLimit)
	if err != nil {
		fmt.Println("  Query failed:", err)
		return
	}
	fmt.Printf("\n  Top %d %s movies by rating:\n", len(movies), canonical)
	printMovies(movies)
}

func showTopActors(store *moviedb.Store) {
	actors, err := store.TopActorsByFilmCount(defaultLimit)
	if err != nil {
		fmt.Println("  Query failed:", err)
		return
	}
	fmt.Printf("\n  %-28s %6s\n", "Actor", "Films")
	for _, a := range actors {
		name := strings.TrimSpace(a.FirstName + " " + a.LastName)
		fmt.Printf("  %-28s %6d\n", name, a.FilmCount)
	}
}

func showTitleSearch(store *moviedb.Store, reader *bufio.Scanner) {
	keyword, ok := prompt(reader, "Enter a title keyword: ")
	if !ok {
		return
	}
	if keyword == "" {
		fmt.Println("  Please type at least one character to search for.")
		return
	}

	movies, err := store.SearchMoviesByTitle(keyword, defaultLimit)
	if err != nil {
		fmt.Println("  Query failed:", err)
		return
	}
	if len(movies) == 0 {
		fmt.Printf("  No movies found with %q in the title.\n", keyword)
		return
	}
	fmt.Printf("\n  Movies matching %q:\n", keyword)
	printMovies(movies)
}

// --- small shared helpers ---------------------------------------------------

// prompt prints a prompt and returns the trimmed line. ok is false when stdin
// has been closed, which lets callers stop cleanly.
func prompt(reader *bufio.Scanner, label string) (text string, ok bool) {
	fmt.Print("\n" + label)
	if !reader.Scan() {
		return "", false
	}
	return strings.TrimSpace(reader.Text()), true
}

// matchGenre validates user input against the known genres, accepting any
// capitalisation (e.g. "drama" → "Drama").
func matchGenre(input string, genres []string) (canonical string, valid bool) {
	for _, g := range genres {
		if strings.EqualFold(input, g) {
			return g, true
		}
	}
	return "", false
}

func printMovies(movies []moviedb.Movie) {
	fmt.Printf("  %-42s %6s %8s\n", "Title", "Year", "Rank")
	for _, m := range movies {
		title := m.Name
		// Truncate by runes, not bytes, so accented titles never get cut mid-character.
		if runes := []rune(title); len(runes) > 42 {
			title = string(runes[:39]) + "..."
		}
		fmt.Printf("  %-42s %6d %8.1f\n", title, m.Year, m.Rank)
	}
}
