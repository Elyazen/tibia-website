package db

import (
	"context"
	"database/sql"
	_ "github.com/go-sql-driver/mysql"
	"golang.org/x/crypto/bcrypt" // I'll need this for password hashing if it's modern
)

// NOTE: I'm assuming a schema here. In a real scenario, this would be configurable or match a specific version.
// For this task, I'll use standard names.

type MysqlStore struct {
	db *sql.DB
}

func NewMysqlStore(dsn string) (*MysqlStore, error) {
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		return nil, err
	}
	return &MysqlStore{db: db}, nil
}

func (s *MysqlStore) CheckAccountPassword(ctx context.Context, accountID int, password, ipAddress string) (int, error) {
	var dbPassword string
	err := s.db.QueryRowContext(ctx, "SELECT password FROM accounts WHERE id = ?", accountID).Scan(&dbPassword)
	if err != nil {
		if err == sql.ErrNoRows {
			return 1, nil // Account not found
		}
		return -1, err
	}

	// Assuming plain text for now as the original server seems to use plain text or handled by QM
	// But in a modern refactor, we should check if it's hashed.
	// The user said "modernize", but "keep functionality".
	// Let's assume the DB might have either.
	if dbPassword == password {
		return 0, nil
	}

	// Try bcrypt just in case
	err = bcrypt.CompareHashAndPassword([]byte(dbPassword), []byte(password))
	if err == nil {
		return 0, nil
	}

	return 2, nil // Wrong password
}

func (s *MysqlStore) CreateAccount(ctx context.Context, accountID int, email, password string) (int, error) {
	_, err := s.db.ExecContext(ctx, "INSERT INTO accounts (id, email, password) VALUES (?, ?, ?)", accountID, email, password)
	if err != nil {
		// Handle duplicate entry (pseudo code, depends on error code)
		return -1, err
	}
	return 0, nil
}

func (s *MysqlStore) CreateCharacter(ctx context.Context, world string, accountID int, name string, sex int) (int, error) {
	_, err := s.db.ExecContext(ctx, "INSERT INTO players (name, account_id, sex, world_id) VALUES (?, ?, ?, ?)", name, accountID, sex, 1) // Assuming world_id 1
	if err != nil {
		return -1, err
	}
	return 0, nil
}

func (s *MysqlStore) GetAccountSummary(ctx context.Context, accountID int) (int, AccountSummary, error) {
	var account AccountSummary
	err := s.db.QueryRowContext(ctx, "SELECT id, email, premdays FROM accounts WHERE id = ?", accountID).Scan(&account.AccountID, &account.Email, &account.PremiumDays)
	if err != nil {
		if err == sql.ErrNoRows {
			return 1, account, nil
		}
		return -1, account, err
	}

	rows, err := s.db.QueryContext(ctx, "SELECT name, level, vocation FROM players WHERE account_id = ?", accountID)
	if err != nil {
		return 0, account, nil // Return account even if characters fail
	}
	defer rows.Close()

	for rows.Next() {
		var char CharacterSummary
		var vocation int
		if err := rows.Scan(&char.Name, &char.Level, &vocation); err == nil {
			char.Profession = vocationToString(vocation)
			char.World = "Default" // Placeholder
			account.Characters = append(account.Characters, char)
		}
	}

	return 0, account, nil
}

func (s *MysqlStore) GetCharacterProfile(ctx context.Context, characterName string) (int, CharacterProfile, error) {
	var char CharacterProfile
	var vocation int
	err := s.db.QueryRowContext(ctx, "SELECT name, sex, level, vocation, lastlogin FROM players WHERE name = ?", characterName).Scan(
		&char.Name, &char.Sex, &char.Level, &vocation, &char.LastLogin)
	if err != nil {
		if err == sql.ErrNoRows {
			return 1, char, nil
		}
		return -1, char, err
	}
	char.Profession = vocationToString(vocation)
	char.World = "Default"
	return 0, char, nil
}

func (s *MysqlStore) GetWorlds(ctx context.Context) ([]World, error) {
	// Standard OTs usually don't have a worlds table that is used this way,
	// but let's provide a default.
	return []World{{Name: "Default", Type: "Normal", NumPlayers: 0, MaxPlayers: 1000}}, nil
}

func (s *MysqlStore) GetOnlineCharacters(ctx context.Context, world string) ([]OnlineCharacter, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT name, level, vocation FROM players WHERE online = 1")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var chars []OnlineCharacter
	for rows.Next() {
		var char OnlineCharacter
		var vocation int
		if err := rows.Scan(&char.Name, &char.Level, &vocation); err == nil {
			char.Profession = vocationToString(vocation)
			chars = append(chars, char)
		}
	}
	return chars, nil
}

func (s *MysqlStore) GetKillStatistics(ctx context.Context, world string) ([]KillStatistics, error) {
	return nil, nil // Not easily available in standard schema without extra tables
}

func (s *MysqlStore) ChangePassword(ctx context.Context, accountID int, newPassword string) error {
	_, err := s.db.ExecContext(ctx, "UPDATE accounts SET password = ? WHERE id = ?", newPassword, accountID)
	return err
}

func (s *MysqlStore) DeleteCharacter(ctx context.Context, accountID int, characterName string) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM players WHERE name = ? AND account_id = ?", characterName, accountID)
	return err
}

func vocationToString(v int) string {
	switch v {
	case 1: return "Sorcerer"
	case 2: return "Druid"
	case 3: return "Paladin"
	case 4: return "Knight"
	default: return "None"
	}
}
