package models

import (
	"time"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

// ─── Roles ────────────────────────────────────────────────────────────────────

type Role string

const (
	RoleLeader Role = "leader"
	RoleMember Role = "member"
)

// ─── User ────────────────────────────────────────────────────────────────────
// Stored in "users" collection.

type User struct {
	ID           primitive.ObjectID  `bson:"_id,omitempty"       json:"id"`
	Name         string              `bson:"name"                json:"name"`
	Email        string              `bson:"email"               json:"email"`
	PasswordHash string              `bson:"password_hash"       json:"-"` // never serialised to JSON
	Role         Role                `bson:"role"                json:"role"`
	TeamID       *primitive.ObjectID `bson:"team_id,omitempty"   json:"team_id,omitempty"`
	CreatedAt    time.Time           `bson:"created_at"          json:"created_at"`
}

// ─── Team ────────────────────────────────────────────────────────────────────
// Stored in "teams" collection.

type Team struct {
	ID        primitive.ObjectID   `bson:"_id,omitempty"      json:"id"`
	Name      string               `bson:"name"               json:"name"`
	LeaderID  primitive.ObjectID   `bson:"leader_id"          json:"leader_id"`
	MemberIDs []primitive.ObjectID `bson:"member_ids"         json:"member_ids"`
	ModelID   *primitive.ObjectID  `bson:"model_id,omitempty" json:"model_id,omitempty"`
	CreatedAt time.Time            `bson:"created_at"         json:"created_at"`
}

// ─── ML Model ────────────────────────────────────────────────────────────────
// Stored in "ml_models" collection.
// ModelFileB64 holds the base64-encoded pickle of the sklearn model.
// GlobalWeights holds the current federated weights (updated after every FedAvg round).

type ModelStatus string

const (
	ModelStatusPending ModelStatus = "pending" // uploaded, not yet trained
	ModelStatusActive  ModelStatus = "active"  // has at least one round of training
)

type MLModel struct {
	ID           primitive.ObjectID     `bson:"_id,omitempty"              json:"id"`
	TeamID       primitive.ObjectID     `bson:"team_id"                    json:"team_id"`
	Name         string                 `bson:"name"                       json:"name"`
	ModelType    string                 `bson:"model_type"                 json:"model_type"` // e.g. "LogisticRegression"
	ModelFileB64 string                 `bson:"model_file_b64"             json:"-"`          // raw pickle, base64
	Parameters   map[string]interface{} `bson:"parameters"                 json:"parameters"` // sklearn hyperparams
	GlobalWeights *ModelWeights         `bson:"global_weights,omitempty"   json:"global_weights,omitempty"`
	Round        int                    `bson:"round"                      json:"round"`   // how many FedAvg rounds completed
	Status       ModelStatus            `bson:"status"                     json:"status"`
	CreatedAt    time.Time              `bson:"created_at"                 json:"created_at"`
	UpdatedAt    time.Time              `bson:"updated_at"                 json:"updated_at"`
}

// ModelWeights is the serialisable form of sklearn linear model coefficients.
// Works for: LogisticRegression, LinearRegression, Ridge, Lasso, SGDClassifier, etc.
type ModelWeights struct {
	Coef      [][]float64 `bson:"coef"               json:"coef"`
	Intercept []float64   `bson:"intercept"          json:"intercept"`
	Classes   []float64   `bson:"classes,omitempty"  json:"classes,omitempty"` // for classifiers
}

// ─── Training Run ─────────────────────────────────────────────────────────────
// Stored in "training_runs" collection.
// One document per member training session.

type TrainingStatus string

const (
	TrainingStatusPending    TrainingStatus = "pending"
	TrainingStatusInProgress TrainingStatus = "in_progress"
	TrainingStatusCompleted  TrainingStatus = "completed"
	TrainingStatusFailed     TrainingStatus = "failed"
)

type TrainingRun struct {
	ID           primitive.ObjectID     `bson:"_id,omitempty"             json:"id"`
	ModelID      primitive.ObjectID     `bson:"model_id"                  json:"model_id"`
	TeamID       primitive.ObjectID     `bson:"team_id"                   json:"team_id"`
	MemberID     primitive.ObjectID     `bson:"member_id"                 json:"member_id"`
	Round        int                    `bson:"round"                     json:"round"`
	Status       TrainingStatus         `bson:"status"                    json:"status"`
	LocalWeights *ModelWeights          `bson:"local_weights,omitempty"   json:"local_weights,omitempty"`
	DataSize     int                    `bson:"data_size"                 json:"data_size"`
	Metrics      map[string]interface{} `bson:"metrics,omitempty"         json:"metrics,omitempty"`
	ErrorMsg     string                 `bson:"error_msg,omitempty"       json:"error_msg,omitempty"`
	CreatedAt    time.Time              `bson:"created_at"                json:"created_at"`
	UpdatedAt    time.Time              `bson:"updated_at"                json:"updated_at"`
}

// ─── HTTP Request / Response types ───────────────────────────────────────────

type RegisterRequest struct {
	Name     string `json:"name"     binding:"required"`
	Email    string `json:"email"    binding:"required,email"`
	Password string `json:"password" binding:"required,min=6"`
	Role     Role   `json:"role"     binding:"required"` // "leader" or "member"
}

type LoginRequest struct {
	Email    string `json:"email"    binding:"required,email"`
	Password string `json:"password" binding:"required"`
}

type AuthResponse struct {
	Token string `json:"token"`
	User  User   `json:"user"`
}

type CreateTeamRequest struct {
	Name string `json:"name" binding:"required"`
}

type AddMemberRequest struct {
	MemberEmail string `json:"member_email" binding:"required,email"`
}

type SetParametersRequest struct {
	Parameters map[string]interface{} `json:"parameters" binding:"required"`
}

type StartTrainingRequest struct {
	TargetColumn string `form:"target_column" binding:"required"` // CSV column to predict
}

// ─── Python Server payloads ───────────────────────────────────────────────────
// These are what Go sends to / receives from the Python ML server.

type PyValidateRequest struct {
	ModelB64 string `json:"model_b64"`
}

type PyValidateResponse struct {
	Valid      bool   `json:"valid"`
	ModelType  string `json:"model_type"`
	Supported  bool   `json:"supported"` // true if FedAvg is supported (has coef_)
	Message    string `json:"message"`
}

type PyTrainRequest struct {
	ModelB64      string                 `json:"model_b64"`
	GlobalWeights *ModelWeights          `json:"global_weights"` // nil on first run
	CSVData       string                 `json:"csv_data"`
	TargetColumn  string                 `json:"target_column"`
	Parameters    map[string]interface{} `json:"parameters"`
}

type PyTrainResponse struct {
	Weights  ModelWeights           `json:"weights"`
	Metrics  map[string]interface{} `json:"metrics"`
	DataSize int                    `json:"data_size"`
}

type PyAggregateRequest struct {
	WeightsList []ModelWeights `json:"weights_list"`
	DataSizes   []int          `json:"data_sizes"`
}

type PyAggregateResponse struct {
	GlobalWeights ModelWeights `json:"global_weights"`
}

// ─── JWT Claims ───────────────────────────────────────────────────────────────

type JWTClaims struct {
	UserID string `json:"user_id"`
	Email  string `json:"email"`
	Role   Role   `json:"role"`
	TeamID string `json:"team_id,omitempty"`
}