package db

import (
	"context"
	"encoding/binary"
	"fmt"
	"log"
	"net"
	"strings"
	"sync"
	"time"
	"tibia-web/internal/utils"
)

const (
	APPLICATION_TYPE_WEB = 3

	QUERY_STATUS_OK     = 0
	QUERY_STATUS_ERROR  = 1
	QUERY_STATUS_FAILED = 3

	QUERY_LOGIN                  = 0
	QUERY_CHECK_ACCOUNT_PASSWORD = 10
	QUERY_CREATE_ACCOUNT         = 100
	QUERY_CREATE_CHARACTER       = 101
	QUERY_GET_ACCOUNT_SUMMARY    = 102
	QUERY_GET_CHARACTER_PROFILE  = 103
	QUERY_GET_WORLDS             = 150
	QUERY_GET_ONLINE_CHARACTERS  = 151
	QUERY_GET_KILL_STATISTICS    = 152
)

type QueryManagerStore struct {
	host     string
	port     int
	password string

	mu         sync.Mutex
	connection *qmConnection

	accountCache          []accountCacheEntry
	characterCache        []characterCacheEntry
	worldCache            []World
	worldCacheRefreshTime time.Time
	onlineCharactersCache []onlineCharactersCacheEntry
	killStatisticsCache   []killStatisticsCacheEntry

	maxCachedAccounts   int
	maxCachedCharacters int
	refreshInterval     time.Duration
	worldRefreshInterval time.Duration
}

type qmConnection struct {
	handle net.Conn
}

type accountCacheEntry struct {
	accountID  int
	result     int
	data       AccountSummary
	lastAccess time.Time
}

type characterCacheEntry struct {
	characterName string
	result        int
	data          CharacterProfile
	lastAccess    time.Time
}

type killStatisticsCacheEntry struct {
	world       string
	data        []KillStatistics
	refreshTime time.Time
}

type onlineCharactersCacheEntry struct {
	world       string
	data        []OnlineCharacter
	refreshTime time.Time
}

func NewQueryManagerStore(host string, port int, password string, maxAccounts, maxChars int, refreshInterval, worldRefreshInterval time.Duration) *QueryManagerStore {
	return &QueryManagerStore{
		host:                 host,
		port:                 port,
		password:             password,
		maxCachedAccounts:    maxAccounts,
		maxCachedCharacters:  maxChars,
		refreshInterval:      refreshInterval,
		worldRefreshInterval: worldRefreshInterval,
	}
}

func (s *QueryManagerStore) Connect() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.connection != nil {
		return nil
	}

	conn, err := net.Dial("tcp4", utils.JoinHostPort(s.host, s.port))
	if err != nil {
		return err
	}

	s.connection = &qmConnection{handle: conn}

	var loginBuffer [1024]byte
	writeBuffer := s.prepareQuery(QUERY_LOGIN, loginBuffer[:])
	writeBuffer.Write8(APPLICATION_TYPE_WEB)
	writeBuffer.WriteString(s.password)

	status, _ := s.executeQuery(false, &writeBuffer)
	if status != QUERY_STATUS_OK {
		s.disconnect()
		return fmt.Errorf("failed to login to query manager (%v)", status)
	}

	return nil
}

func (s *QueryManagerStore) disconnect() {
	if s.connection != nil {
		s.connection.handle.Close()
		s.connection = nil
	}
}

func (s *QueryManagerStore) prepareQuery(queryType int, buffer []byte) utils.TWriteBuffer {
	writeBuffer := utils.TWriteBuffer{Buffer: buffer, Position: 0}
	writeBuffer.Write16(0) // Request Size
	writeBuffer.Write8(uint8(queryType))
	return writeBuffer
}

func (s *QueryManagerStore) executeQuery(autoReconnect bool, writeBuffer *utils.TWriteBuffer) (status int, readBuffer utils.TReadBuffer) {
	if writeBuffer == nil || writeBuffer.Position <= 2 {
		panic("write buffer is empty")
	}

	requestSize := writeBuffer.Position - 2
	if requestSize < 0xFFFF {
		writeBuffer.Rewrite16(0, uint16(requestSize))
	} else {
		writeBuffer.Rewrite16(0, 0xFFFF)
		writeBuffer.Insert32(2, uint32(requestSize))
	}

	status = QUERY_STATUS_FAILED
	if writeBuffer.Overflowed() {
		log.Print("Write buffer overflowed")
		return
	}

	const maxAttempts = 2
	buffer := writeBuffer.Buffer
	writeSize := writeBuffer.Position
	for attempt := 1; true; attempt += 1 {
		if s.connection == nil {
			if !autoReconnect || s.Connect() != nil {
				return
			}
		}

		if _, err := s.connection.handle.Write(buffer[:writeSize]); err != nil {
			s.disconnect()
			if attempt >= maxAttempts {
				log.Printf("Failed to write request: %v", err)
				return
			}
			continue
		}

		var help [4]byte
		if _, err := s.connection.handle.Read(help[:2]); err != nil {
			s.disconnect()
			if attempt >= maxAttempts {
				log.Printf("Failed to read response size: %v", err)
				return
			}
			continue
		}

		responseSize := int(binary.LittleEndian.Uint16(help[:2]))
		if responseSize == 0xFFFF {
			if _, err := s.connection.handle.Read(help[:]); err != nil {
				s.disconnect()
				log.Printf("Failed to read response extended size: %v", err)
				return
			}

			responseSize = int(binary.LittleEndian.Uint32(help[:]))
		}

		if responseSize <= 0 || responseSize > len(buffer) {
			s.disconnect()
			log.Printf("Invalid response size %v (BufferSize: %v)", responseSize, len(buffer))
			return
		}

		if _, err := s.connection.handle.Read(buffer[:responseSize]); err != nil {
			s.disconnect()
			log.Printf("Failed to read response: %v", err)
			return
		}

		readBuffer = utils.TReadBuffer{
			Buffer:   buffer,
			Position: 0,
		}
		status = int(readBuffer.Read8())
		return
	}
	return
}

func (s *QueryManagerStore) CheckAccountPassword(ctx context.Context, accountID int, password, ipAddress string) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	var buffer [1024]byte
	writeBuffer := s.prepareQuery(QUERY_CHECK_ACCOUNT_PASSWORD, buffer[:])
	writeBuffer.Write32(uint32(accountID))
	writeBuffer.WriteString(password)
	writeBuffer.WriteString(ipAddress)

	status, readBuffer := s.executeQuery(true, &writeBuffer)
	result := -1
	switch status {
	case QUERY_STATUS_OK:
		result = 0
	case QUERY_STATUS_ERROR:
		errorCode := int(readBuffer.Read8())
		if errorCode >= 1 && errorCode <= 4 {
			result = errorCode
		}
	}
	return result, nil
}

func (s *QueryManagerStore) CreateAccount(ctx context.Context, accountID int, email, password string) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	var buffer [1024]byte
	writeBuffer := s.prepareQuery(QUERY_CREATE_ACCOUNT, buffer[:])
	writeBuffer.Write32(uint32(accountID))
	writeBuffer.WriteString(email)
	writeBuffer.WriteString(password)

	status, readBuffer := s.executeQuery(true, &writeBuffer)
	result := -1
	switch status {
	case QUERY_STATUS_OK:
		result = 0
	case QUERY_STATUS_ERROR:
		errorCode := int(readBuffer.Read8())
		if errorCode >= 1 && errorCode <= 2 {
			result = errorCode
		}
	}
	return result, nil
}

func (s *QueryManagerStore) CreateCharacter(ctx context.Context, world string, accountID int, name string, sex int) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	var buffer [1024]byte
	writeBuffer := s.prepareQuery(QUERY_CREATE_CHARACTER, buffer[:])
	writeBuffer.WriteString(world)
	writeBuffer.Write32(uint32(accountID))
	writeBuffer.WriteString(name)
	writeBuffer.Write8(uint8(sex))

	status, readBuffer := s.executeQuery(true, &writeBuffer)
	result := -1
	switch status {
	case QUERY_STATUS_OK:
		result = 0
	case QUERY_STATUS_ERROR:
		errorCode := int(readBuffer.Read8())
		if errorCode >= 1 && errorCode <= 3 {
			result = errorCode
		}
	}
	return result, nil
}

func (s *QueryManagerStore) GetAccountSummary(ctx context.Context, accountID int) (int, AccountSummary, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.accountCache == nil {
		s.accountCache = make([]accountCacheEntry, s.maxCachedAccounts)
	}

	var entry *accountCacheEntry
	lruIndex := 0
	lruTime := s.accountCache[0].lastAccess
	for i := 0; i < len(s.accountCache); i++ {
		curr := &s.accountCache[i]
		if time.Since(curr.lastAccess) >= s.refreshInterval {
			*curr = accountCacheEntry{}
		}
		if curr.lastAccess.Before(lruTime) {
			lruIndex = i
			lruTime = curr.lastAccess
		}
		if curr.accountID == accountID {
			entry = curr
			break
		}
	}

	if entry == nil {
		var buffer [16384]byte
		writeBuffer := s.prepareQuery(QUERY_GET_ACCOUNT_SUMMARY, buffer[:])
		writeBuffer.Write32(uint32(accountID))
		status, readBuffer := s.executeQuery(true, &writeBuffer)

		result := -1
		var account AccountSummary
		switch status {
		case QUERY_STATUS_OK:
			result = 0
			account.AccountID = accountID
			account.Email = readBuffer.ReadString()
			account.PremiumDays = int(readBuffer.Read16())
			account.PendingPremiumDays = int(readBuffer.Read16())
			account.Deleted = readBuffer.ReadFlag()
			numChars := int(readBuffer.Read8())
			if numChars > 0 {
				account.Characters = make([]CharacterSummary, numChars)
				for i := range account.Characters {
					account.Characters[i].Name = readBuffer.ReadString()
					account.Characters[i].World = readBuffer.ReadString()
					account.Characters[i].Level = int(readBuffer.Read16())
					account.Characters[i].Profession = readBuffer.ReadString()
					account.Characters[i].Online = readBuffer.ReadFlag()
					account.Characters[i].Deleted = readBuffer.ReadFlag()
				}
			}

			entry = &s.accountCache[lruIndex]
			entry.accountID = accountID
			entry.data = account
			entry.lastAccess = time.Now()
		case QUERY_STATUS_ERROR:
			errorCode := int(readBuffer.Read8())
			if errorCode >= 1 && errorCode <= 4 {
				result = errorCode
			}
		}
		return result, account, nil
	}

	entry.lastAccess = time.Now()
	return 0, entry.data, nil
}

func (s *QueryManagerStore) GetCharacterProfile(ctx context.Context, characterName string) (int, CharacterProfile, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.characterCache == nil {
		s.characterCache = make([]characterCacheEntry, s.maxCachedCharacters)
	}

	var entry *characterCacheEntry
	lruIndex := 0
	lruTime := s.characterCache[0].lastAccess
	for i := 0; i < len(s.characterCache); i++ {
		curr := &s.characterCache[i]
		if time.Since(curr.lastAccess) >= s.refreshInterval {
			*curr = characterCacheEntry{}
		}
		if curr.lastAccess.Before(lruTime) {
			lruIndex = i
			lruTime = curr.lastAccess
		}
		if strings.EqualFold(curr.characterName, characterName) {
			entry = curr
			break
		}
	}

	if entry == nil {
		var buffer [16384]byte
		writeBuffer := s.prepareQuery(QUERY_GET_CHARACTER_PROFILE, buffer[:])
		writeBuffer.WriteString(characterName)
		status, readBuffer := s.executeQuery(true, &writeBuffer)

		result := -1
		var character CharacterProfile
		switch status {
		case QUERY_STATUS_OK:
			result = 0
			character.Name = readBuffer.ReadString()
			character.World = readBuffer.ReadString()
			character.Sex = int(readBuffer.Read8())
			character.Guild = readBuffer.ReadString()
			character.Rank = readBuffer.ReadString()
			character.Title = readBuffer.ReadString()
			character.Level = int(readBuffer.Read16())
			character.Profession = readBuffer.ReadString()
			character.Residence = readBuffer.ReadString()
			character.LastLogin = int(readBuffer.Read32())
			character.PremiumDays = int(readBuffer.Read16())
			character.Online = readBuffer.ReadFlag()
			character.Deleted = readBuffer.ReadFlag()
		case QUERY_STATUS_ERROR:
			errorCode := int(readBuffer.Read8())
			if errorCode == 1 {
				result = errorCode
			}
		}

		entry = &s.characterCache[lruIndex]
		entry.characterName = characterName
		entry.result = result
		entry.data = character
		entry.lastAccess = time.Now()
		return result, character, nil
	}

	entry.lastAccess = time.Now()
	return entry.result, entry.data, nil
}

func (s *QueryManagerStore) GetWorlds(ctx context.Context) ([]World, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if time.Until(s.worldCacheRefreshTime) <= 0 {
		var buffer [16384]byte
		writeBuffer := s.prepareQuery(QUERY_GET_WORLDS, buffer[:])
		status, readBuffer := s.executeQuery(true, &writeBuffer)
		if status == QUERY_STATUS_OK {
			numWorlds := int(readBuffer.Read8())
			worlds := make([]World, numWorlds)
			for i := range worlds {
				worlds[i].Name = readBuffer.ReadString()
				worlds[i].Type = utils.WorldTypeString(int(readBuffer.Read8()))
				worlds[i].NumPlayers = int(readBuffer.Read16())
				worlds[i].MaxPlayers = int(readBuffer.Read16())
				worlds[i].OnlinePeak = int(readBuffer.Read16())
				worlds[i].OnlinePeakTimestamp = int(readBuffer.Read32())
				worlds[i].LastStartup = int(readBuffer.Read32())
				worlds[i].LastShutdown = int(readBuffer.Read32())
			}
			s.worldCache = worlds
			s.worldCacheRefreshTime = time.Now().Add(s.worldRefreshInterval)
		}
	}
	return s.worldCache, nil
}

func (s *QueryManagerStore) GetOnlineCharacters(ctx context.Context, world string) ([]OnlineCharacter, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	for i := 0; i < len(s.onlineCharactersCache); i++ {
		curr := &s.onlineCharactersCache[i]
		if time.Until(curr.refreshTime) <= 0 {
			s.onlineCharactersCache = utils.SwapAndPop(s.onlineCharactersCache, i)
			i--
			continue
		}
		if strings.EqualFold(curr.world, world) {
			return curr.data, nil
		}
	}

	var buffer [65536]byte
	writeBuffer := s.prepareQuery(QUERY_GET_ONLINE_CHARACTERS, buffer[:])
	writeBuffer.WriteString(world)
	status, readBuffer := s.executeQuery(true, &writeBuffer)
	if status == QUERY_STATUS_OK {
		numChars := int(readBuffer.Read16())
		chars := make([]OnlineCharacter, numChars)
		for i := range chars {
			chars[i].Name = readBuffer.ReadString()
			chars[i].Level = int(readBuffer.Read16())
			chars[i].Profession = readBuffer.ReadString()
		}
		s.onlineCharactersCache = append(s.onlineCharactersCache, onlineCharactersCacheEntry{
			world:       world,
			data:        chars,
			refreshTime: time.Now().Add(s.worldRefreshInterval),
		})
		return chars, nil
	}
	return nil, nil
}

func (s *QueryManagerStore) GetKillStatistics(ctx context.Context, world string) ([]KillStatistics, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	for i := 0; i < len(s.killStatisticsCache); i++ {
		curr := &s.killStatisticsCache[i]
		if time.Until(curr.refreshTime) <= 0 {
			s.killStatisticsCache = utils.SwapAndPop(s.killStatisticsCache, i)
			i--
			continue
		}
		if strings.EqualFold(curr.world, world) {
			return curr.data, nil
		}
	}

	var buffer [65536]byte
	writeBuffer := s.prepareQuery(QUERY_GET_KILL_STATISTICS, buffer[:])
	writeBuffer.WriteString(world)
	status, readBuffer := s.executeQuery(true, &writeBuffer)
	if status == QUERY_STATUS_OK {
		numStats := int(readBuffer.Read16())
		stats := make([]KillStatistics, numStats)
		for i := range stats {
			stats[i].RaceName = readBuffer.ReadString()
			stats[i].PlayersKilled = int(readBuffer.Read32())
			stats[i].TimesKilled = int(readBuffer.Read32())
		}
		s.killStatisticsCache = append(s.killStatisticsCache, killStatisticsCacheEntry{
			world:       world,
			data:        stats,
			refreshTime: time.Now().Add(s.worldRefreshInterval),
		})
		return stats, nil
	}
	return nil, nil
}

func (s *QueryManagerStore) ChangePassword(ctx context.Context, accountID int, newPassword string) error {
	return fmt.Errorf("not implemented for query manager")
}

func (s *QueryManagerStore) DeleteCharacter(ctx context.Context, accountID int, characterName string) error {
	return fmt.Errorf("not implemented for query manager")
}

func (s *QueryManagerStore) InvalidateAccountCache(accountID int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.accountCache {
		if s.accountCache[i].accountID == accountID {
			s.accountCache[i] = accountCacheEntry{}
			break
		}
	}
}
