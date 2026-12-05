package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/mail"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ai-devops/control-plane/internal/database"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

func runBootstrapAdmin(args []string, input io.Reader, output io.Writer) error {
	flags := flag.NewFlagSet("bootstrap-admin", flag.ContinueOnError)
	flags.SetOutput(output)
	tenant := flags.String("tenant", "00000000-0000-0000-0000-000000000001", "Tenant UUID")
	username := flags.String("username", "", "Administrator username")
	email := flags.String("email", "", "Administrator email")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	tenantID, err := uuid.Parse(*tenant)
	if err != nil {
		return errors.New("tenant must be a UUID")
	}
	name := strings.TrimSpace(*username)
	address, err := mail.ParseAddress(*email)
	if name == "" || strings.ContainsAny(name, "\r\n") || utf8.RuneCountInString(name) > 255 ||
		err != nil || address.Address != *email || utf8.RuneCountInString(*email) > 255 || flags.NArg() != 0 {
		return errors.New("set a valid -username and -email, and supply the password on standard input")
	}
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		return errors.New("DATABASE_URL is required for bootstrap-admin")
	}
	password, err := readBootstrapPassword(input)
	if err != nil {
		return err
	}
	hash, err := bcrypt.GenerateFromPassword(password, bcrypt.DefaultCost)
	clear(password)
	if err != nil {
		return errors.New("could not hash administrator password")
	}

	db, err := database.NewDatabase(databaseURL)
	if err != nil {
		return errors.New("could not connect to the bootstrap database")
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := db.BootstrapAdmin(ctx, tenantID.String(), name, address.Address, string(hash)); err != nil {
		return fmt.Errorf("administrator bootstrap failed: %w", err)
	}
	_, err = fmt.Fprintln(output, "Administrator created")
	return err
}

func readBootstrapPassword(input io.Reader) ([]byte, error) {
	password, err := io.ReadAll(io.LimitReader(input, 75))
	if err != nil {
		return nil, errors.New("could not read administrator password")
	}
	password = bytes.TrimSuffix(bytes.TrimSuffix(password, []byte("\n")), []byte("\r"))
	if len(password) < 16 || len(password) > 72 || bytes.ContainsAny(password, "\r\n") {
		clear(password)
		return nil, errors.New("provide a single password of 16 to 72 bytes on standard input")
	}
	return password, nil
}
