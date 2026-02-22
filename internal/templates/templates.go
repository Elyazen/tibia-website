package templates

import (
	"html/template"
	"io"
	"log"
	"net/http"
	"strconv"
	"tibia-web/internal/db"
	"tibia-web/internal/utils"
)

type CommonData struct {
	Title     string
	AccountID int
}

type GenericData struct {
	Common CommonData
}

type AccountData struct {
	Common  CommonData
	Account *db.AccountSummary
}

type CharacterData struct {
	Common    CommonData
	Character *db.CharacterProfile
}

type KillStatisticsData struct {
	Common         CommonData
	World          *db.World
	KillStatistics []db.KillStatistics
}

type WorldData struct {
	Common           CommonData
	World            *db.World
	OnlineCharacters []db.OnlineCharacter
}

type WorldListData struct {
	Common CommonData
	Worlds []db.World
}

type MessageData struct {
	Common  CommonData
	Heading string
	Message string
}

type Renderer struct {
	templates *template.Template
}

func NewRenderer(pattern string) (*Renderer, error) {
	funcs := template.FuncMap{
		"FormatTimestamp":     utils.FormatTimestamp,
		"FormatDurationSince": utils.FormatDurationSince,
	}

	tmpl, err := template.New("").Funcs(funcs).ParseGlob(pattern)
	if err != nil {
		return nil, err
	}

	return &Renderer{templates: tmpl}, nil
}

func (r *Renderer) Render(w io.Writer, name string, data any) {
	err := r.templates.ExecuteTemplate(w, name, data)
	if err != nil {
		log.Printf("ERR: Failed to execute template \"%v\": %v", name, err)
	}
}

func (r *Renderer) RenderError(w http.ResponseWriter, accountID int, status int) {
	statusText := http.StatusText(status)
	r.Render(w, "message.tmpl", MessageData{
		Common: CommonData{
			Title:     statusText,
			AccountID: accountID,
		},
		Heading: strconv.Itoa(status),
		Message: statusText,
	})
}

func (r *Renderer) RenderMessage(w io.Writer, accountID int, heading, message string) {
	r.Render(w, "message.tmpl", MessageData{
		Common: CommonData{
			Title:     heading,
			AccountID: accountID,
		},
		Heading: heading,
		Message: message,
	})
}
