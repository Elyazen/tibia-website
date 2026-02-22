package app

import (
	"fmt"
	"log"
	"net"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"

	"tibia-web/internal/config"
	"tibia-web/internal/db"
	"tibia-web/internal/mail"
	"tibia-web/internal/session"
	"tibia-web/internal/templates"
	"tibia-web/internal/utils"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

type App struct {
	Config   *config.Config
	Store    db.Store
	Sessions *session.Manager
	Mailer   *mail.Mailer
	Renderer *templates.Renderer
}

func NewApp(cfg *config.Config) (*App, error) {
	var store db.Store
	var err error
	if cfg.DatabaseType == "mysql" {
		store, err = db.NewMysqlStore(cfg.MysqlDSN)
		if err != nil {
			return nil, fmt.Errorf("failed to initialize mysql store: %v", err)
		}
	} else {
		store = db.NewQueryManagerStore(
			cfg.QueryManagerHost,
			cfg.QueryManagerPort,
			cfg.QueryManagerPassword,
			cfg.MaxCachedAccounts,
			cfg.MaxCachedCharacters,
			cfg.CharacterRefreshInterval,
			cfg.WorldRefreshInterval,
		)
		if err := store.(*db.QueryManagerStore).Connect(); err != nil {
			log.Printf("WARN: Could not connect to query manager: %v", err)
		}
	}

	renderer, err := templates.NewRenderer("templates/*.tmpl")
	if err != nil {
		return nil, err
	}

	return &App{
		Config:   cfg,
		Store:    store,
		Sessions: session.NewManager(),
		Mailer:   mail.NewMailer(cfg.SmtpHost, cfg.SmtpPort, cfg.SmtpUser, cfg.SmtpPassword, cfg.SmtpSender),
		Renderer: renderer,
	}, nil
}

func (a *App) Router() http.Handler {
	r := chi.NewRouter()

	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)

	r.Get("/res/*", a.handleResource)
	r.Get("/favicon.ico", a.handleFavicon)
	r.Get("/", a.handleIndex)
	r.Get("/index", a.handleIndex)

	r.Route("/account", func(r chi.Router) {
		r.Get("/", a.handleAccount)
		r.Post("/", a.handleAccount)
		r.Get("/logout", a.handleAccountLogout)
		r.Get("/create", a.handleAccountCreate)
		r.Post("/create", a.handleAccountCreate)
		r.Get("/recover", a.handleAccountRecover)
		r.Post("/recover", a.handleAccountRecover)
		r.Get("/changepassword", a.handleAccountChangePassword)
		r.Post("/changepassword", a.handleAccountChangePassword)
	})

	r.Route("/character", func(r chi.Router) {
		r.Get("/", a.handleCharacterProfile)
		r.Get("/create", a.handleCharacterCreate)
		r.Post("/create", a.handleCharacterCreate)
		r.Post("/delete", a.handleCharacterDelete)
	})

	r.Get("/killstatistics", a.handleKillStatistics)
	r.Get("/world", a.handleWorld)

	r.NotFound(func(w http.ResponseWriter, r *http.Request) {
		ctx := a.getContext(r)
		a.Renderer.RenderError(w, ctx.AccountID, http.StatusNotFound)
	})

	return r
}

type RequestContext struct {
	AccountID int
	IPAddress string
	SessionID []byte
}

func (a *App) getContext(r *http.Request) RequestContext {
	ip, _, _ := net.SplitHostPort(r.RemoteAddr)
	sessionID := session.GetRequestSessionID(r)
	accountID := a.Sessions.Lookup(sessionID, ip)
	return RequestContext{
		AccountID: accountID,
		IPAddress: ip,
		SessionID: sessionID,
	}
}

// Handlers

func (a *App) handleResource(w http.ResponseWriter, r *http.Request) {
	path := chi.URLParam(r, "*")
	fileName := filepath.Join("res", path)

	// Basic security check: ensure the file is within the res directory
	absBase, _ := filepath.Abs("res")
	absFile, err := filepath.Abs(fileName)
	if err != nil || !strings.HasPrefix(absFile, absBase) {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}

	if !utils.FileExists(fileName) {
		http.Error(w, "Not Found", http.StatusNotFound)
		return
	}

	// Set content type
	switch filepath.Ext(fileName) {
	case ".css":
		w.Header().Set("Content-Type", "text/css")
	case ".jpg", ".jpeg":
		w.Header().Set("Content-Type", "image/jpeg")
	case ".js":
		w.Header().Set("Content-Type", "text/javascript")
	case ".png":
		w.Header().Set("Content-Type", "image/png")
	}

	http.ServeFile(w, r, fileName)
}

func (a *App) handleFavicon(w http.ResponseWriter, r *http.Request) {
	http.ServeFile(w, r, "res/favicon.ico")
}

func (a *App) handleIndex(w http.ResponseWriter, r *http.Request) {
	http.Redirect(w, r, "/account", http.StatusTemporaryRedirect)
}

func (a *App) handleAccount(w http.ResponseWriter, r *http.Request) {
	ctx := a.getContext(r)
	if ctx.AccountID > 0 {
		res, summary, _ := a.Store.GetAccountSummary(r.Context(), ctx.AccountID)
		data := templates.AccountData{
			Common: templates.CommonData{
				Title:     "Account Summary",
				AccountID: ctx.AccountID,
			},
		}
		if res == 0 {
			data.Account = &summary
		}
		a.Renderer.Render(w, "account_summary.tmpl", data)
		return
	}

	if r.Method == http.MethodGet {
		a.Renderer.Render(w, "account_login.tmpl", templates.GenericData{
			Common: templates.CommonData{
				Title:     "Login",
				AccountID: ctx.AccountID,
			},
		})
	} else {
		account := r.FormValue("account")
		password := r.FormValue("password")

		if account == "" || password == "" {
			a.Renderer.RenderMessage(w, ctx.AccountID, "Login Error", "Account or password is not correct.")
			return
		}

		accountID, err := strconv.Atoi(account)
		if err != nil {
			a.Renderer.RenderMessage(w, ctx.AccountID, "Login Error", "Account or password is not correct.")
			return
		}

		result, _ := a.Store.CheckAccountPassword(r.Context(), accountID, password, ctx.IPAddress)
		switch result {
		case 0:
			if qm, ok := a.Store.(*db.QueryManagerStore); ok {
				qm.InvalidateAccountCache(accountID)
			}
			a.Sessions.Start(w, accountID, ctx.IPAddress)
			http.Redirect(w, r, "/account", http.StatusSeeOther)
		case 1, 2:
			a.Renderer.RenderMessage(w, ctx.AccountID, "Login Error", "Account or password is not correct.")
		case 3:
			a.Renderer.RenderMessage(w, ctx.AccountID, "Login Error", "Account disabled for five minutes.")
		case 4:
			a.Renderer.RenderMessage(w, ctx.AccountID, "Login Error", "IP address blocked for 30 minutes.")
		case 5:
			a.Renderer.RenderMessage(w, ctx.AccountID, "Login Error", "Your account is banished.")
		case 6:
			a.Renderer.RenderMessage(w, ctx.AccountID, "Login Error", "Your IP address is banished.")
		default:
			a.Renderer.RenderMessage(w, ctx.AccountID, "Login Error", "Internal error.")
		}
	}
}

func (a *App) handleAccountLogout(w http.ResponseWriter, r *http.Request) {
	ctx := a.getContext(r)
	a.Sessions.End(w, ctx.SessionID, ctx.IPAddress)
	http.Redirect(w, r, "/account", http.StatusTemporaryRedirect)
}

func (a *App) handleAccountCreate(w http.ResponseWriter, r *http.Request) {
	ctx := a.getContext(r)
	if ctx.AccountID > 0 {
		http.Redirect(w, r, "/account", http.StatusTemporaryRedirect)
		return
	}

	if r.Method == http.MethodGet {
		a.Renderer.Render(w, "account_create.tmpl", templates.GenericData{
			Common: templates.CommonData{
				Title:     "Create Account",
				AccountID: ctx.AccountID,
			},
		})
	} else {
		account := r.FormValue("account")
		email := r.FormValue("email")
		password := r.FormValue("password")

		if account == "" || email == "" || password == "" {
			a.Renderer.RenderMessage(w, ctx.AccountID, "Create Account Error", "All inputs are REQUIRED.")
			return
		}

		accountID, err := strconv.Atoi(account)
		if err != nil {
			a.Renderer.RenderMessage(w, ctx.AccountID, "Create Account Error", "Invalid account number.")
			return
		}

		if email != r.FormValue("email_confirm") {
			a.Renderer.RenderMessage(w, ctx.AccountID, "Create Account Error", "Emails don't match.")
			return
		}

		if password != r.FormValue("password_confirm") {
			a.Renderer.RenderMessage(w, ctx.AccountID, "Create Account Error", "Passwords don't match.")
			return
		}

		if accountID < 100000 || accountID > 999999999 {
			a.Renderer.RenderMessage(w, ctx.AccountID, "Create Account Error", "Account number must contain 6-9 digits.")
			return
		}

		if len(password) < 8 {
			a.Renderer.RenderMessage(w, ctx.AccountID, "Create Account Error", "Password must contain at least 8 characters.")
			return
		}

		result, _ := a.Store.CreateAccount(r.Context(), accountID, email, password)
		switch result {
		case 0:
			a.Renderer.RenderMessage(w, ctx.AccountID, "Account Created", "Your account has been created. Head back to the login page to access it.")
		case 1:
			a.Renderer.RenderMessage(w, ctx.AccountID, "Create Account Error", "An account with that number already exists.")
		case 2:
			a.Renderer.RenderMessage(w, ctx.AccountID, "Create Account Error", "An account with that email already exists.")
		default:
			a.Renderer.RenderMessage(w, ctx.AccountID, "Create Account Error", "Internal error.")
		}
	}
}

func (a *App) handleAccountRecover(w http.ResponseWriter, r *http.Request) {
	ctx := a.getContext(r)
	if ctx.AccountID > 0 {
		http.Redirect(w, r, "/account", http.StatusTemporaryRedirect)
		return
	}
	a.Renderer.Render(w, "account_recover.tmpl", templates.GenericData{
		Common: templates.CommonData{
			Title:     "Recover Account",
			AccountID: ctx.AccountID,
		},
	})
}

func (a *App) handleAccountChangePassword(w http.ResponseWriter, r *http.Request) {
	ctx := a.getContext(r)
	if ctx.AccountID <= 0 {
		http.Redirect(w, r, "/account", http.StatusTemporaryRedirect)
		return
	}

	if r.Method == http.MethodGet {
		a.Renderer.Render(w, "account_changepassword.tmpl", templates.GenericData{
			Common: templates.CommonData{
				Title:     "Change Password",
				AccountID: ctx.AccountID,
			},
		})
	} else {
		currentPassword := r.FormValue("current_password")
		newPassword := r.FormValue("new_password")
		confirmPassword := r.FormValue("confirm_password")

		if currentPassword == "" || newPassword == "" || confirmPassword == "" {
			a.Renderer.RenderMessage(w, ctx.AccountID, "Change Password Error", "All fields are required.")
			return
		}

		if newPassword != confirmPassword {
			a.Renderer.RenderMessage(w, ctx.AccountID, "Change Password Error", "New passwords do not match.")
			return
		}

		if len(newPassword) < 8 {
			a.Renderer.RenderMessage(w, ctx.AccountID, "Change Password Error", "New password must be at least 8 characters.")
			return
		}

		// Verify current password
		res, _ := a.Store.CheckAccountPassword(r.Context(), ctx.AccountID, currentPassword, ctx.IPAddress)
		if res != 0 {
			a.Renderer.RenderMessage(w, ctx.AccountID, "Change Password Error", "Current password is incorrect.")
			return
		}

		err := a.Store.ChangePassword(r.Context(), ctx.AccountID, newPassword)
		if err != nil {
			a.Renderer.RenderMessage(w, ctx.AccountID, "Change Password Error", fmt.Sprintf("Failed to change password: %v", err))
			return
		}

		a.Renderer.RenderMessage(w, ctx.AccountID, "Password Changed", "Your password has been successfully changed.")
	}
}

func (a *App) handleCharacterDelete(w http.ResponseWriter, r *http.Request) {
	ctx := a.getContext(r)
	if ctx.AccountID <= 0 {
		http.Redirect(w, r, "/account", http.StatusTemporaryRedirect)
		return
	}

	characterName := r.FormValue("name")
	if characterName == "" {
		a.Renderer.RenderMessage(w, ctx.AccountID, "Delete Character Error", "Character name is required.")
		return
	}

	err := a.Store.DeleteCharacter(r.Context(), ctx.AccountID, characterName)
	if err != nil {
		a.Renderer.RenderMessage(w, ctx.AccountID, "Delete Character Error", fmt.Sprintf("Failed to delete character: %v", err))
		return
	}

	if qm, ok := a.Store.(*db.QueryManagerStore); ok {
		qm.InvalidateAccountCache(ctx.AccountID)
	}

	a.Renderer.RenderMessage(w, ctx.AccountID, "Character Deleted", fmt.Sprintf("Character %v has been deleted.", characterName))
}

func (a *App) handleCharacterCreate(w http.ResponseWriter, r *http.Request) {
	ctx := a.getContext(r)
	if ctx.AccountID <= 0 {
		http.Redirect(w, r, "/account", http.StatusTemporaryRedirect)
		return
	}

	if r.Method == http.MethodGet {
		worlds, _ := a.Store.GetWorlds(r.Context())
		a.Renderer.Render(w, "character_create.tmpl", templates.WorldListData{
			Common: templates.CommonData{
				Title:     "Create Character",
				AccountID: ctx.AccountID,
			},
			Worlds: worlds,
		})
	} else {
		world := strings.TrimSpace(r.FormValue("world"))
		name := strings.TrimSpace(r.FormValue("name"))
		sexStr := r.FormValue("sex")

		if world == "" || name == "" || sexStr == "" {
			a.Renderer.RenderMessage(w, ctx.AccountID, "Create Character Error", "All fields are required.")
			return
		}

		sex, err := strconv.Atoi(sexStr)
		if err != nil || (sex != 1 && sex != 2) {
			a.Renderer.RenderMessage(w, ctx.AccountID, "Create Character Error", "Invalid sex.")
			return
		}

		if len(name) < 4 || len(name) > 25 {
			a.Renderer.RenderMessage(w, ctx.AccountID, "Create Character Error", "Name must contain between 4 and 25 characters.")
			return
		}

		result, _ := a.Store.CreateCharacter(r.Context(), world, ctx.AccountID, name, sex)
		switch result {
		case 0:
			if qm, ok := a.Store.(*db.QueryManagerStore); ok {
				qm.InvalidateAccountCache(ctx.AccountID)
			}
			a.Renderer.RenderMessage(w, ctx.AccountID, "Character Created", fmt.Sprintf("And so, %v was brought into this world.", name))
		case 1:
			a.Renderer.RenderMessage(w, ctx.AccountID, "Create Character Error", "Selected world doesn't exist.")
		case 2:
			a.Renderer.RenderMessage(w, ctx.AccountID, "Create Character Error", "Account doesn't exist.")
		case 3:
			a.Renderer.RenderMessage(w, ctx.AccountID, "Create Character Error", "A character with that name already exists.")
		default:
			a.Renderer.RenderMessage(w, ctx.AccountID, "Create Character Error", "Internal error.")
		}
	}
}

func (a *App) handleCharacterProfile(w http.ResponseWriter, r *http.Request) {
	ctx := a.getContext(r)
	name := r.URL.Query().Get("name")
	if name == "" {
		a.Renderer.Render(w, "character_profile.tmpl", templates.CharacterData{
			Common: templates.CommonData{
				Title:     "Search Character",
				AccountID: ctx.AccountID,
			},
		})
		return
	}

	res, profile, _ := a.Store.GetCharacterProfile(r.Context(), name)
	switch res {
	case 0:
		a.Renderer.Render(w, "character_profile.tmpl", templates.CharacterData{
			Common: templates.CommonData{
				Title:     fmt.Sprintf("%v's Profile", profile.Name),
				AccountID: ctx.AccountID,
			},
			Character: &profile,
		})
	case 1:
		a.Renderer.RenderMessage(w, ctx.AccountID, "Search Error", "A character with that name doesn't exist.")
	default:
		a.Renderer.RenderMessage(w, ctx.AccountID, "Search Error", "Internal error.")
	}
}

func (a *App) handleKillStatistics(w http.ResponseWriter, r *http.Request) {
	ctx := a.getContext(r)
	worldName := r.URL.Query().Get("world")
	if worldName == "" {
		http.Redirect(w, r, "/world", http.StatusTemporaryRedirect)
		return
	}

	worlds, _ := a.Store.GetWorlds(r.Context())
	var selectedWorld *db.World
	for i := range worlds {
		if strings.EqualFold(worlds[i].Name, worldName) {
			selectedWorld = &worlds[i]
			break
		}
	}

	if selectedWorld == nil {
		http.Redirect(w, r, "/world", http.StatusTemporaryRedirect)
		return
	}

	stats, _ := a.Store.GetKillStatistics(r.Context(), worldName)
	a.Renderer.Render(w, "killstatistics.tmpl", templates.KillStatisticsData{
		Common: templates.CommonData{
			Title:     fmt.Sprintf("Kill Statistics - %v", worldName),
			AccountID: ctx.AccountID,
		},
		World:          selectedWorld,
		KillStatistics: stats,
	})
}

func (a *App) handleWorld(w http.ResponseWriter, r *http.Request) {
	ctx := a.getContext(r)
	worldName := r.URL.Query().Get("name")
	if worldName == "" {
		worlds, _ := a.Store.GetWorlds(r.Context())
		a.Renderer.Render(w, "world_list.tmpl", templates.WorldListData{
			Common: templates.CommonData{
				Title:     "Worlds",
				AccountID: ctx.AccountID,
			},
			Worlds: worlds,
		})
		return
	}

	worlds, _ := a.Store.GetWorlds(r.Context())
	var selectedWorld *db.World
	for i := range worlds {
		if strings.EqualFold(worlds[i].Name, worldName) {
			selectedWorld = &worlds[i]
			break
		}
	}

	if selectedWorld == nil {
		http.Redirect(w, r, "/world", http.StatusTemporaryRedirect)
		return
	}

	online, _ := a.Store.GetOnlineCharacters(r.Context(), worldName)
	a.Renderer.Render(w, "world_info.tmpl", templates.WorldData{
		Common: templates.CommonData{
			Title:     "Worlds",
			AccountID: ctx.AccountID,
		},
		World:            selectedWorld,
		OnlineCharacters: online,
	})
}

func (a *App) getIPAddress(r *http.Request) string {
	ip, _, _ := net.SplitHostPort(r.RemoteAddr)
	return ip
}
