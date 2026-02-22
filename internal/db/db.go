package db

import (
	"context"
)

type World struct {
	Name                string
	Type                string
	NumPlayers          int
	MaxPlayers          int
	OnlinePeak          int
	OnlinePeakTimestamp int
	LastStartup         int
	LastShutdown        int
}

type AccountSummary struct {
	AccountID          int
	Email              string
	PremiumDays        int
	PendingPremiumDays int
	Deleted            bool
	Characters         []CharacterSummary
}

type CharacterSummary struct {
	Name       string
	World      string
	Level      int
	Profession string
	Online     bool
	Deleted    bool
}

type CharacterProfile struct {
	Name        string
	World       string
	Sex         int
	Guild       string
	Rank        string
	Title       string
	Level       int
	Profession  string
	Residence   string
	LastLogin   int
	PremiumDays int
	Online      bool
	Deleted     bool
}

type KillStatistics struct {
	RaceName      string
	TimesKilled   int
	PlayersKilled int
}

type OnlineCharacter struct {
	Name       string
	Level      int
	Profession string
}

type Store interface {
	CheckAccountPassword(ctx context.Context, accountID int, password, ipAddress string) (int, error)
	CreateAccount(ctx context.Context, accountID int, email, password string) (int, error)
	CreateCharacter(ctx context.Context, world string, accountID int, name string, sex int) (int, error)
	GetAccountSummary(ctx context.Context, accountID int) (int, AccountSummary, error)
	GetCharacterProfile(ctx context.Context, characterName string) (int, CharacterProfile, error)
	GetWorlds(ctx context.Context) ([]World, error)
	GetOnlineCharacters(ctx context.Context, world string) ([]OnlineCharacter, error)
	GetKillStatistics(ctx context.Context, world string) ([]KillStatistics, error)

	// New features
	ChangePassword(ctx context.Context, accountID int, newPassword string) error
	DeleteCharacter(ctx context.Context, accountID int, characterName string) error
}
