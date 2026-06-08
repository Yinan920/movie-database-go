"""Build the movie DuckDB database from the IMDb CSV extracts.

Pipeline
--------
1. Read the four comma-delimited IMDb files into Polars DataFrames, applying
   an explicit schema so the column types match our relational design.
2. Clean the one cosmetic quirk in the source data: actor last names arrive
   wrapped in single quotes (e.g. 'Chincheta').
3. Write each DataFrame into DuckDB as a typed table with primary/foreign keys.

The resulting movies.duckdb file is what the Go application reads from.
"""

from __future__ import annotations

import argparse
import logging
import time
from pathlib import Path

import duckdb
import polars as pl

# --- Logging ----------------------------------------------------------------
logging.basicConfig(
    level=logging.INFO,
    format="%(asctime)s  %(levelname)-7s  %(message)s",
    datefmt="%H:%M:%S",
)
log = logging.getLogger("build_database")

# --- Explicit schemas (mirror the relational design) ------------------------
# Using Int64 for ids keeps room for the full IMDb id space; rank is the IMDb
# rating, a float between 0 and 10.
MOVIE_SCHEMA = {"movie_id": pl.Int64, "name": pl.Utf8, "year": pl.Int32, "rank": pl.Float64}
GENRE_SCHEMA = {"movie_id": pl.Int64, "genre": pl.Utf8}
ACTOR_SCHEMA = {
    "actor_id": pl.Int64,
    "first_name": pl.Utf8,
    "last_name": pl.Utf8,
    "gender": pl.Utf8,
}
ROLE_SCHEMA = {"actor_id": pl.Int64, "movie_id": pl.Int64, "role": pl.Utf8}

# DDL run once before loading. Keys document the relational design and let
# DuckDB reject malformed data instead of silently accepting it.
DDL = """
CREATE TABLE movies (
    movie_id BIGINT PRIMARY KEY,
    name     VARCHAR NOT NULL,
    year     INTEGER,
    rank     DOUBLE
);
CREATE TABLE genres (
    movie_id BIGINT,
    genre    VARCHAR NOT NULL
);
CREATE TABLE actors (
    actor_id   BIGINT PRIMARY KEY,
    first_name VARCHAR,
    last_name  VARCHAR,
    gender     VARCHAR
);
CREATE TABLE roles (
    actor_id BIGINT,
    movie_id BIGINT,
    role     VARCHAR
);
"""


def read_movies(data_dir: Path) -> pl.DataFrame:
    return pl.read_csv(data_dir / "aan520_w5a_movies2000After.csv", schema_overrides=MOVIE_SCHEMA)


def read_genres(data_dir: Path) -> pl.DataFrame:
    return pl.read_csv(data_dir / "aan520_w5a_genres2000After.csv", schema_overrides=GENRE_SCHEMA)


def read_actors(data_dir: Path) -> pl.DataFrame:
    actors = pl.read_csv(data_dir / "aan520_w5a_actors2000After.csv", schema_overrides=ACTOR_SCHEMA)
    # Source stores last names wrapped in single quotes: 'Chincheta' -> Chincheta.
    return actors.with_columns(pl.col("last_name").str.strip_chars("'").alias("last_name"))


def read_roles(data_dir: Path) -> pl.DataFrame:
    return pl.read_csv(data_dir / "aan520_w5a_roles2000After.csv", schema_overrides=ROLE_SCHEMA)


def build(data_dir: Path, db_path: Path) -> None:
    """Read every CSV and write the four tables into a fresh DuckDB file."""
    if db_path.exists():
        log.info("Removing existing database %s", db_path)
        db_path.unlink()

    frames = {
        "movies": read_movies(data_dir),
        "genres": read_genres(data_dir),
        "actors": read_actors(data_dir),
        "roles": read_roles(data_dir),
    }
    for name, frame in frames.items():
        log.info("Loaded %-7s %8d rows", name, frame.height)

    con = duckdb.connect(str(db_path))
    try:
        con.execute(DDL)
        for name, frame in frames.items():
            # Polars frames are visible to DuckDB by variable name; register
            # then INSERT so the typed table (not an inferred one) is filled.
            con.register(f"{name}_df", frame)
            con.execute(f"INSERT INTO {name} SELECT * FROM {name}_df")
            con.unregister(f"{name}_df")
        # Indexes on the join keys keep the Go-side queries fast.
        con.execute("CREATE INDEX idx_genres_movie ON genres(movie_id)")
        con.execute("CREATE INDEX idx_roles_movie  ON roles(movie_id)")
        con.execute("CREATE INDEX idx_roles_actor  ON roles(actor_id)")
    finally:
        con.close()

    log.info("Database written to %s", db_path.resolve())


def main() -> None:
    # Resolve defaults relative to the repository root so the script works no
    # matter which folder it is launched from.
    repo_root = Path(__file__).resolve().parent.parent
    parser = argparse.ArgumentParser(description="Build the movie DuckDB database.")
    parser.add_argument("--data", default=repo_root / "data", help="folder holding the four CSV files")
    parser.add_argument("--db", default=repo_root / "movies.duckdb", help="output DuckDB file path")
    args = parser.parse_args()

    started = time.perf_counter()
    build(Path(args.data), Path(args.db))
    log.info("Done in %.2f s", time.perf_counter() - started)


if __name__ == "__main__":
    main()
