package config

import (
	"bufio"
	"log"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode"
)

type Config struct {
	HttpPort      int
	HttpsPort     int
	HttpsCertFile string
	HttpsKeyFile  string

	SmtpHost     string
	SmtpPort     int
	SmtpUser     string
	SmtpPassword string
	SmtpSender   string

	QueryManagerHost     string
	QueryManagerPort     int
	QueryManagerPassword string

	MaxCachedAccounts        int
	MaxCachedCharacters      int
	CharacterRefreshInterval time.Duration
	WorldRefreshInterval     time.Duration

	DatabaseType string // "querymanager" or "mysql"
	MysqlDSN     string
}

func DefaultConfig() *Config {
	return &Config{
		HttpPort:      80,
		HttpsPort:     443,
		SmtpHost:      "smtp.domain.com",
		SmtpPort:      587,
		SmtpUser:      "username",
		SmtpSender:    "support@domain.com",
		QueryManagerHost: "localhost",
		QueryManagerPort: 7174,
		MaxCachedAccounts: 4096,
		MaxCachedCharacters: 4096,
		CharacterRefreshInterval: 15 * time.Minute,
		WorldRefreshInterval: 15 * time.Minute,
		DatabaseType: "querymanager",
	}
}

func (c *Config) Load(fileName string) bool {
	file, err := os.Open(fileName)
	if err != nil {
		log.Printf("ERR: %v", err)
		return false
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	for lineNumber := 1; scanner.Scan(); lineNumber += 1 {
		line := strings.TrimSpace(scanner.Text())
		if len(line) == 0 || line[0] == '#' {
			continue
		}

		key, value, ok := strings.Cut(scanner.Text(), "=")
		if !ok {
			log.Printf("ERR: %v:%v: No assignment found on non empty line", fileName, lineNumber)
			continue
		}

		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)

		c.apply(key, value)
	}
	return true
}

func (c *Config) apply(key, value string) {
	switch strings.ToLower(key) {
	case "httpport": c.HttpPort = parseInteger(value)
	case "httpsport": c.HttpsPort = parseInteger(value)
	case "httpscertfile": c.HttpsCertFile = parseString(value)
	case "httpskeyfile": c.HttpsKeyFile = parseString(value)
	case "smtphost": c.SmtpHost = parseString(value)
	case "smtpport": c.SmtpPort = parseInteger(value)
	case "smtpuser": c.SmtpUser = parseString(value)
	case "smtppassword": c.SmtpPassword = parseString(value)
	case "smtpsender": c.SmtpSender = parseString(value)
	case "querymanagerhost": c.QueryManagerHost = parseString(value)
	case "querymanagerport": c.QueryManagerPort = parseInteger(value)
	case "querymanagerpassword": c.QueryManagerPassword = parseString(value)
	case "maxcachedaccounts": c.MaxCachedAccounts = parseInteger(value)
	case "maxcachedcharacters": c.MaxCachedCharacters = parseInteger(value)
	case "characterrefreshinterval": c.CharacterRefreshInterval = parseDuration(value)
	case "worldrefreshinterval": c.WorldRefreshInterval = parseDuration(value)
	case "databasetype": c.DatabaseType = parseString(value)
	case "mysqldsn": c.MysqlDSN = parseString(value)
	default:
		log.Printf("WARN: Unknown config \"%v\"", key)
	}
}

func parseInteger(s string) int {
	res, err := strconv.Atoi(s)
	if err != nil {
		log.Printf("ERR: Failed to parse integer \"%v\": %v", s, err)
	}
	return res
}

func parseString(s string) string {
	if len(s) > 2 {
		if s[0] == '"' && s[len(s)-1] == '"' ||
			s[0] == '\'' && s[len(s)-1] == '\'' ||
			s[0] == '`' && s[len(s)-1] == '`' {
			s = s[1 : len(s)-1]
		}
	}
	return s
}

func parseDuration(s string) time.Duration {
	value, suffix := parseIntegerSuffix(s)
	result := time.Duration(value) * time.Millisecond
	if len(suffix) > 0 {
		switch suffix[0] {
		case 'S', 's':
			result = time.Duration(value) * time.Second
		case 'M', 'm':
			result = time.Duration(value) * time.Minute
		case 'H', 'h':
			result = time.Duration(value) * time.Hour
		}
	}
	return result
}

func parseIntegerSuffix(s string) (int, string) {
	suffixStart := -1
	for index, rune := range s {
		if !unicode.IsDigit(rune) {
			suffixStart = index
			break
		}
	}

	var value, suffix string
	if suffixStart != -1 {
		value = strings.TrimSpace(s[:suffixStart])
		suffix = strings.TrimSpace(s[suffixStart:])
	} else {
		value = s
		suffix = ""
	}

	result, err := strconv.Atoi(value)
	if err != nil {
		log.Printf("ERR: Failed to parse value \"%v\": %v", s, err)
	}

	return result, suffix
}
