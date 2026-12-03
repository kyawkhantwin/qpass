package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
	"qpass/internal/platform/config"
	"qpass/internal/platform/security"
)

var usernamePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_.-]{2,63}$`)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) != 1 || (args[0] != "hash-device" && !usernamePattern.MatchString(args[0])) {
		return errors.New("usage: seed <normalized-username|hash-device>; provide the secret on stdin")
	}
	if os.Getenv("APP_ENV") != "production" {
		if err := godotenv.Load(); err != nil && !errors.Is(err, os.ErrNotExist) {
			return errors.New("could not load .env")
		}
	}
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	reader := bufio.NewReader(io.LimitReader(os.Stdin, 515))
	password, err := reader.ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return errors.New("could not read secret")
	}
	password = strings.TrimSuffix(strings.TrimSuffix(password, "\n"), "\r")
	if !security.ValidPassword(password) {
		return errors.New("secret must contain 12 to 128 characters")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	hasher := security.NewPasswords(cfg.ArgonMemory, cfg.ArgonIterations, cfg.ArgonParallelism, 1)
	hash, err := hasher.Hash(ctx, password)
	if err != nil {
		return err
	}
	if args[0] == "hash-device" {
		fmt.Println(hash)
		return nil
	}
	poolCfg, err := cfg.PoolConfig()
	if err != nil {
		return err
	}
	pool, err := pgxpool.NewWithConfig(ctx, poolCfg)
	if err != nil {
		return errors.New("database initialization failed")
	}
	defer pool.Close()
	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "LOCK TABLE users IN SHARE ROW EXCLUSIVE MODE"); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `INSERT INTO users(username,display_name,password_hash,role)
			SELECT $1,$1,$2,'SUPER_ADMIN' WHERE NOT EXISTS (SELECT 1 FROM users WHERE role='SUPER_ADMIN')`, args[0], hash)
		if err == nil && tag.RowsAffected() == 0 {
			return errAdminExists
		}
		return err
	})
	if errors.Is(err, errAdminExists) {
		return err
	}
	if err != nil {
		return errors.New("could not seed super administrator")
	}
	fmt.Println("Super administrator created.")
	return nil
}

var errAdminExists = errors.New("a super administrator already exists")
