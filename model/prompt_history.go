package model

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// PromptSession groups requests belonging to one client-side logical session.
// SessionKey is either an explicitly supplied client id or a generated id for
// requests where the client did not provide one; generated sessions are kept
// separate instead of guessing from shared prompts.
type PromptSession struct {
	ID              int64  `json:"id" gorm:"primaryKey"`
	SessionKey      string `json:"session_id" gorm:"type:varchar(191);uniqueIndex"`
	ClientSessionID string `json:"client_session_id,omitempty" gorm:"type:varchar(191);index"`
	UserID          int    `json:"user_id" gorm:"index"`
	TokenID         int    `json:"token_id" gorm:"index"`
	Username        string `json:"username" gorm:"index"`
	ModelName       string `json:"model_name" gorm:"index"`
	Source          string `json:"source" gorm:"type:varchar(32);index"`
	Title           string `json:"title" gorm:"type:varchar(512)"`
	RequestCount    int    `json:"request_count"`
	UserTurnCount   int    `json:"user_turn_count"`
	InputTokens     int64  `json:"input_tokens"`
	OutputTokens    int64  `json:"output_tokens"`
	Status          string `json:"status" gorm:"type:varchar(32);index"`
	StartedAt       int64  `json:"started_at" gorm:"index"`
	EndedAt         int64  `json:"ended_at" gorm:"index"`
	CreatedAt       int64  `json:"created_at" gorm:"index"`
	UpdatedAt       int64  `json:"updated_at" gorm:"index"`
}

type PromptRequest struct {
	ID               int64  `json:"id" gorm:"primaryKey"`
	SessionID        int64  `json:"session_id" gorm:"index"`
	RequestID        string `json:"request_id" gorm:"type:varchar(128);index"`
	UserID           int    `json:"user_id" gorm:"index"`
	TokenID          int    `json:"token_id" gorm:"index"`
	Username         string `json:"username" gorm:"index"`
	Endpoint         string `json:"endpoint" gorm:"type:varchar(191);index"`
	ModelName        string `json:"model_name" gorm:"index"`
	Method           string `json:"method" gorm:"type:varchar(16)"`
	RawBody          string `json:"raw_body" gorm:"type:text"`
	RawBodyTruncated bool   `json:"raw_body_truncated"`
	PromptSummary    string `json:"prompt_summary" gorm:"type:varchar(512)"`
	NewPromptSummary string `json:"new_prompt_summary" gorm:"type:varchar(512)"`
	UserTurnCount    int    `json:"user_turn_count"`
	NewUserTurnCount int    `json:"new_user_turn_count"`
	InputTokens      int64  `json:"input_tokens"`
	OutputTokens     int64  `json:"output_tokens"`
	Status           string `json:"status" gorm:"type:varchar(32);index"`
	CreatedAt        int64  `json:"created_at" gorm:"index"`
}

type PromptBlock struct {
	ID        int64  `json:"id" gorm:"primaryKey"`
	Hash      string `json:"hash" gorm:"type:char(64);uniqueIndex"`
	Role      string `json:"role" gorm:"type:varchar(32);index"`
	Kind      string `json:"kind" gorm:"type:varchar(32)"`
	Content   string `json:"content" gorm:"type:text"`
	CreatedAt int64  `json:"created_at" gorm:"index"`
}

type PromptRequestBlock struct {
	ID        int64  `json:"id" gorm:"primaryKey"`
	RequestID int64  `json:"request_id" gorm:"index:idx_prompt_request_blocks_request,priority:1"`
	BlockID   int64  `json:"block_id" gorm:"index:idx_prompt_request_blocks_block,priority:1"`
	Position  int    `json:"position"`
	Role      string `json:"role" gorm:"type:varchar(32)"`
	Kind      string `json:"kind" gorm:"type:varchar(32)"`
	UserInput bool   `json:"user_input"`
}

type PromptCapture struct {
	SessionKey       string
	ClientSessionID  string
	Source           string
	UserID           int
	TokenID          int
	Username         string
	RequestID        string
	Endpoint         string
	ModelName        string
	Method           string
	RawBody          string
	RawBodyTruncated bool
	PromptSummary    string
	UserTurnCount    int
	InputTokens      int64
	OutputTokens     int64
	Status           string
	Blocks           []PromptBlockInput
}

type PromptBlockInput struct {
	Role      string
	Kind      string
	Content   string
	UserInput bool
}

type PromptSessionQuery struct {
	ModelName string
	Username  string
	TokenID   int
	Search    string
	SessionID string
	StartAt   int64
	EndAt     int64
}

// IsPromptHistoryLLMEndpoint limits prompt history to text model protocols.
// Media generation, task polling, uploads, audio and embeddings are separate
// products and must never appear in this view.
func IsPromptHistoryLLMEndpoint(path string) bool {
	switch path {
	case "/v1/chat/completions", "/v1/completions", "/v1/messages", "/v1/responses", "/v1/responses/compact":
		return true
	default:
		return strings.HasPrefix(path, "/v1beta/models/") && (strings.HasSuffix(path, ":generateContent") || strings.HasSuffix(path, ":streamGenerateContent"))
	}
}

func promptHistoryLLMQuery(db *gorm.DB) *gorm.DB {
	endpoints := []string{"/v1/chat/completions", "/v1/completions", "/v1/messages", "/v1/responses", "/v1/responses/compact"}
	return db.Where("endpoint IN ? OR endpoint LIKE ? OR endpoint LIKE ?", endpoints, "/v1beta/models/%:generateContent", "/v1beta/models/%:streamGenerateContent")
}

func newPromptSessionKey(c PromptCapture) string {
	if strings.TrimSpace(c.SessionKey) != "" {
		clientID := strings.TrimSpace(c.SessionKey)
		if len(clientID) > 128 {
			digest := sha256.Sum256([]byte(clientID))
			clientID = hex.EncodeToString(digest[:])
		}
		return fmt.Sprintf("user:%d/token:%d/client:%s", c.UserID, c.TokenID, clientID)
	}
	modelName := strings.TrimSpace(c.ModelName)
	if modelName == "" {
		modelName = "unknown"
	}
	endpoint := strings.TrimSpace(c.Endpoint)
	if endpoint == "" {
		endpoint = "unknown"
	}
	// Without a client id, group nearby calls from the same user/token/model
	// into a clearly marked inferred session. The short bucket avoids merging
	// unrelated conversations indefinitely while keeping agent/tool loops
	// together.
	return fmt.Sprintf("inferred:user:%d/token:%d/model:%s/endpoint:%s/bucket:%d", c.UserID, c.TokenID, modelName, endpoint, time.Now().Unix()/1800)
}

func (c PromptCapture) normalized() PromptCapture {
	c.SessionKey = newPromptSessionKey(c)
	if c.Status == "" {
		c.Status = "completed"
	}
	if c.Method == "" {
		c.Method = "POST"
	}
	if c.Source == "" {
		c.Source = "inferred"
	}
	return c
}

func truncatePromptSummary(value string) string {
	value = strings.Join(strings.Fields(value), " ")
	if len(value) <= 512 {
		return value
	}
	return value[:512] + "…"
}

// CapturePromptRequest persists one inbound request. The enabled check is
// repeated at the final write boundary so disabling capture drops in-flight
// work rather than allowing a queued request to land later.
func CapturePromptRequest(c PromptCapture) error {
	if !common.PromptHistoryEnabled || DB == nil {
		return nil
	}
	c = c.normalized()
	now := common.GetTimestamp()
	if c.RawBody == "" {
		c.RawBody = "{}"
	}
	err := DB.Transaction(func(tx *gorm.DB) error {
		var session PromptSession
		result := tx.Where("session_key = ?", c.SessionKey).First(&session)
		if result.Error != nil && !errors.Is(result.Error, gorm.ErrRecordNotFound) {
			return result.Error
		}
		if errors.Is(result.Error, gorm.ErrRecordNotFound) {
			session = PromptSession{SessionKey: c.SessionKey, ClientSessionID: c.ClientSessionID, UserID: c.UserID, TokenID: c.TokenID, Username: c.Username, ModelName: c.ModelName, Source: c.Source, Title: c.PromptSummary, Status: c.Status, StartedAt: now, CreatedAt: now}
			if err := tx.Create(&session).Error; err != nil {
				return err
			}
		} else if session.Title == "" && c.PromptSummary != "" {
			session.Title = c.PromptSummary
		}
		request := PromptRequest{SessionID: session.ID, RequestID: c.RequestID, UserID: c.UserID, TokenID: c.TokenID, Username: c.Username, Endpoint: c.Endpoint, ModelName: c.ModelName, Method: c.Method, RawBody: c.RawBody, RawBodyTruncated: c.RawBodyTruncated, PromptSummary: c.PromptSummary, UserTurnCount: c.UserTurnCount, InputTokens: c.InputTokens, OutputTokens: c.OutputTokens, Status: c.Status, CreatedAt: now}
		newSummary, newTurns := c.PromptSummary, c.UserTurnCount
		var previous PromptRequest
		previousErr := tx.Where("session_id = ?", session.ID).Order("created_at desc, id desc").First(&previous).Error
		if previousErr != nil && !errors.Is(previousErr, gorm.ErrRecordNotFound) {
			return previousErr
		}
		if previousErr == nil {
			var previousRefs []PromptRequestBlock
			if err := tx.Where("request_id = ?", previous.ID).Order("position asc, id asc").Find(&previousRefs).Error; err != nil {
				return err
			}
			blockIDs := make([]int64, 0, len(previousRefs))
			for _, ref := range previousRefs {
				blockIDs = append(blockIDs, ref.BlockID)
			}
			var previousBlocks []PromptBlock
			if len(blockIDs) > 0 {
				if err := tx.Where("id IN ?", blockIDs).Find(&previousBlocks).Error; err != nil {
					return err
				}
			}
			previousByID := make(map[int64]PromptBlock, len(previousBlocks))
			for _, block := range previousBlocks {
				previousByID[block.ID] = block
			}
			previousUsers := make([]PromptBlock, 0)
			for _, ref := range previousRefs {
				if !ref.UserInput {
					continue
				}
				if block, ok := previousByID[ref.BlockID]; ok {
					previousUsers = append(previousUsers, block)
				}
			}
			currentUsers := make([]PromptBlockInput, 0)
			for _, block := range c.Blocks {
				if block.UserInput && strings.TrimSpace(block.Content) != "" {
					currentUsers = append(currentUsers, block)
				}
			}
			commonPrefix := 0
			for commonPrefix < len(previousUsers) && commonPrefix < len(currentUsers) {
				previousBlock := previousUsers[commonPrefix]
				currentBlock := currentUsers[commonPrefix]
				if previousBlock.Role != currentBlock.Role || previousBlock.Kind != currentBlock.Kind || previousBlock.Content != currentBlock.Content {
					break
				}
				commonPrefix++
			}
			if commonPrefix == len(currentUsers) {
				newTurns, newSummary = 0, ""
			} else if commonPrefix > 0 {
				newTurns = len(currentUsers) - commonPrefix
				newSummary = truncatePromptSummary(currentUsers[commonPrefix].Content)
			}
		}
		request.NewPromptSummary, request.NewUserTurnCount = newSummary, newTurns
		if err := tx.Create(&request).Error; err != nil {
			return err
		}
		for position, blockInput := range c.Blocks {
			if strings.TrimSpace(blockInput.Content) == "" {
				continue
			}
			hashBytes := sha256.Sum256([]byte(blockInput.Role + "\x00" + blockInput.Kind + "\x00" + blockInput.Content))
			hash := hex.EncodeToString(hashBytes[:])
			var block PromptBlock
			if err := tx.Where("hash = ?", hash).First(&block).Error; err != nil {
				if !errors.Is(err, gorm.ErrRecordNotFound) {
					return err
				}
				block = PromptBlock{Hash: hash, Role: blockInput.Role, Kind: blockInput.Kind, Content: blockInput.Content, CreatedAt: now}
				if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&block).Error; err != nil {
					return err
				}
				if block.ID == 0 {
					if err := tx.Where("hash = ?", hash).First(&block).Error; err != nil {
						return err
					}
				}
			}
			if err := tx.Create(&PromptRequestBlock{RequestID: request.ID, BlockID: block.ID, Position: position, Role: blockInput.Role, Kind: blockInput.Kind, UserInput: blockInput.UserInput}).Error; err != nil {
				return err
			}
		}
		updates := map[string]any{"request_count": gorm.Expr("request_count + ?", 1), "user_turn_count": gorm.Expr("user_turn_count + ?", request.NewUserTurnCount), "input_tokens": gorm.Expr("input_tokens + ?", c.InputTokens), "output_tokens": gorm.Expr("output_tokens + ?", c.OutputTokens), "model_name": c.ModelName, "ended_at": now, "updated_at": now, "status": c.Status}
		return tx.Model(&PromptSession{}).Where("id = ?", session.ID).Updates(updates).Error
	})
	return err
}

func ListPromptSessions(query PromptSessionQuery, offset, limit int) ([]PromptSession, int64, error) {
	db := DB.Model(&PromptSession{})
	db = db.Where("id IN (?)", promptHistoryLLMQuery(DB.Model(&PromptRequest{})).Select("session_id"))
	if query.ModelName != "" {
		db = db.Where("model_name = ?", query.ModelName)
	}
	if query.Username != "" {
		db = db.Where("username = ?", query.Username)
	}
	if query.TokenID != 0 {
		db = db.Where("token_id = ?", query.TokenID)
	}
	if query.SessionID != "" {
		db = db.Where("session_key = ? OR client_session_id = ?", query.SessionID, query.SessionID)
	}
	if query.Search != "" {
		escaped := strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(query.Search)
		pattern := "%" + escaped + "%"
		db = db.Where("(title LIKE ? OR session_key LIKE ? OR id IN (?)) ESCAPE '!'", pattern, pattern, DB.Model(&PromptRequest{}).Select("session_id").Where("(prompt_summary LIKE ? OR raw_body LIKE ?) ESCAPE '!'", pattern, pattern))
	}
	if query.StartAt != 0 {
		db = db.Where("started_at >= ?", query.StartAt)
	}
	if query.EndAt != 0 {
		db = db.Where("started_at <= ?", query.EndAt)
	}
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var sessions []PromptSession
	if err := db.Order("started_at desc, id desc").Offset(offset).Limit(limit).Find(&sessions).Error; err != nil {
		return nil, 0, err
	}
	return sessions, total, nil
}

func GetPromptSession(id int64) (*PromptSession, []PromptRequest, error) {
	var session PromptSession
	if err := DB.Where("id = ?", id).Where("id IN (?)", promptHistoryLLMQuery(DB.Model(&PromptRequest{})).Select("session_id")).First(&session).Error; err != nil {
		return nil, nil, err
	}
	var requests []PromptRequest
	if err := promptHistoryLLMQuery(DB.Where("session_id = ?", id)).Order("created_at asc, id asc").Find(&requests).Error; err != nil {
		return nil, nil, err
	}
	return &session, requests, nil
}

func GetPromptRequest(id int64) (*PromptRequest, error) {
	var request PromptRequest
	if err := promptHistoryLLMQuery(DB.Where("id = ?", id)).First(&request).Error; err != nil {
		return nil, err
	}
	return &request, nil
}

func DeletePromptRequest(id int64) error {
	return DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("request_id = ?", id).Delete(&PromptRequestBlock{}).Error; err != nil {
			return err
		}
		if err := tx.Delete(&PromptRequest{}, id).Error; err != nil {
			return err
		}
		return tx.Exec("DELETE FROM prompt_blocks WHERE id NOT IN (SELECT block_id FROM prompt_request_blocks)").Error
	})
}

func GetPromptRequestBlocks(requestID int64) ([]PromptRequestBlock, []PromptBlock, error) {
	var refs []PromptRequestBlock
	if err := DB.Where("request_id = ?", requestID).Order("position asc, id asc").Find(&refs).Error; err != nil {
		return nil, nil, err
	}
	ids := make([]int64, 0, len(refs))
	for _, ref := range refs {
		ids = append(ids, ref.BlockID)
	}
	if len(ids) == 0 {
		return refs, []PromptBlock{}, nil
	}
	var blocks []PromptBlock
	if err := DB.Where("id IN ?", ids).Find(&blocks).Error; err != nil {
		return nil, nil, err
	}
	return refs, blocks, nil
}

func DeletePromptSessions(ids []int64, before int64) error {
	return DB.Transaction(func(tx *gorm.DB) error {
		query := tx.Model(&PromptSession{})
		if len(ids) > 0 {
			query = query.Where("id IN ?", ids)
		}
		if before != 0 {
			query = query.Where("started_at < ?", before)
		}
		var sessions []PromptSession
		if err := query.Find(&sessions).Error; err != nil {
			return err
		}
		for _, session := range sessions {
			var requests []PromptRequest
			if err := tx.Where("session_id = ?", session.ID).Find(&requests).Error; err != nil {
				return err
			}
			for _, request := range requests {
				if err := tx.Where("request_id = ?", request.ID).Delete(&PromptRequestBlock{}).Error; err != nil {
					return err
				}
			}
			if err := tx.Where("session_id = ?", session.ID).Delete(&PromptRequest{}).Error; err != nil {
				return err
			}
			if err := tx.Delete(&session).Error; err != nil {
				return err
			}
		}
		return tx.Exec("DELETE FROM prompt_blocks WHERE id NOT IN (SELECT block_id FROM prompt_request_blocks)").Error
	})
}
