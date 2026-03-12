package handlers

import (
	"net/http"
	"time"

	"deflearn/middleware"
	"deflearn/models"

	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

// CreateTeam godoc
// POST /api/v1/teams  [leader only]
// Body: { name }
//
// Creates a new team owned by the calling leader.
// A leader can only own one team.
func (h *Handler) CreateTeam(c *gin.Context) {
	claims := middleware.GetClaims(c)

	var req models.CreateTeamRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	leaderID, _ := primitive.ObjectIDFromHex(claims.UserID)

	ctx, cancel := dbCtx()
	defer cancel()

	// A leader cannot own more than one team
	if claims.TeamID != "" {
		c.JSON(http.StatusConflict, gin.H{"error": "You already have a team"})
		return
	}

	team := models.Team{
		ID:        primitive.NewObjectID(),
		Name:      req.Name,
		LeaderID:  leaderID,
		MemberIDs: []primitive.ObjectID{},
		CreatedAt: time.Now(),
	}

	if _, err := h.DB.Collection("teams").InsertOne(ctx, team); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create team"})
		return
	}

	// Stamp team_id onto the leader's user document
	_, err := h.DB.Collection("users").UpdateOne(ctx,
		bson.M{"_id": leaderID},
		bson.M{"$set": bson.M{"team_id": team.ID}},
	)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Team created but failed to update leader record"})
		return
	}

	// Issue a fresh JWT so the leader's client immediately has team_id in the token
	var updatedLeader models.User
	if err := h.DB.Collection("users").FindOne(ctx, bson.M{"_id": leaderID}).Decode(&updatedLeader); err == nil {
		if freshToken, tokenErr := h.generateJWT(updatedLeader); tokenErr == nil {
			c.JSON(http.StatusCreated, gin.H{"team": team, "token": freshToken})
			return
		}
	}
	c.JSON(http.StatusCreated, gin.H{"team": team})
}

// GetMyTeam godoc
// GET /api/v1/teams/my  [any authenticated user]
//
// Returns the team the caller belongs to, together with full member objects.
func (h *Handler) GetMyTeam(c *gin.Context) {
	claims := middleware.GetClaims(c)

	if claims.TeamID == "" {
		c.JSON(http.StatusNotFound, gin.H{"error": "You are not part of any team yet"})
		return
	}

	teamID, err := primitive.ObjectIDFromHex(claims.TeamID)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid team ID in token"})
		return
	}

	ctx, cancel := dbCtx()
	defer cancel()

	var team models.Team
	if err := h.DB.Collection("teams").FindOne(ctx, bson.M{"_id": teamID}).Decode(&team); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Team not found"})
		return
	}

	// Fetch member details
	var members []models.User
	if len(team.MemberIDs) > 0 {
		cursor, err := h.DB.Collection("users").Find(ctx, bson.M{"_id": bson.M{"$in": team.MemberIDs}})
		if err == nil {
			cursor.All(ctx, &members)
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"team":    team,
		"members": members,
	})
}

// AddMember godoc
// POST /api/v1/teams/members  [leader only]
// Body: { member_email }
//
// Looks up a registered member by email and adds them to the leader's team.
// The member's user document is also updated with the team_id.
func (h *Handler) AddMember(c *gin.Context) {
	claims := middleware.GetClaims(c)

	if claims.TeamID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Create a team first before adding members"})
		return
	}

	var req models.AddMemberRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	ctx, cancel := dbCtx()
	defer cancel()

	// Find the member by email
	var member models.User
	err := h.DB.Collection("users").FindOne(ctx, bson.M{"email": req.MemberEmail}).Decode(&member)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "No user found with that email"})
		return
	}

	if member.Role != models.RoleMember {
		c.JSON(http.StatusBadRequest, gin.H{"error": "User is not registered as a member"})
		return
	}

	if member.TeamID != nil {
		c.JSON(http.StatusConflict, gin.H{"error": "Member is already part of a team"})
		return
	}

	teamID, _ := primitive.ObjectIDFromHex(claims.TeamID)

	// Add member to team's MemberIDs array (idempotent via $addToSet)
	_, err = h.DB.Collection("teams").UpdateOne(ctx,
		bson.M{"_id": teamID},
		bson.M{"$addToSet": bson.M{"member_ids": member.ID}},
	)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to add member to team"})
		return
	}

	// Stamp team_id on the member's user document
	_, err = h.DB.Collection("users").UpdateOne(ctx,
		bson.M{"_id": member.ID},
		bson.M{"$set": bson.M{"team_id": teamID}},
	)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Member added to team but failed to update member record"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Member added successfully", "member_id": member.ID.Hex()})
}

// RemoveMember godoc
// DELETE /api/v1/teams/members/:memberId  [leader only]
//
// Removes the member from the team and clears their team_id.
func (h *Handler) RemoveMember(c *gin.Context) {
	claims := middleware.GetClaims(c)

	memberID, err := primitive.ObjectIDFromHex(c.Param("memberId"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid member ID"})
		return
	}

	if claims.TeamID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "You don't have a team"})
		return
	}

	teamID, _ := primitive.ObjectIDFromHex(claims.TeamID)
	ctx, cancel := dbCtx()
	defer cancel()

	_, err = h.DB.Collection("teams").UpdateOne(ctx,
		bson.M{"_id": teamID},
		bson.M{"$pull": bson.M{"member_ids": memberID}},
	)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to remove member"})
		return
	}

	_, _ = h.DB.Collection("users").UpdateOne(ctx,
		bson.M{"_id": memberID},
		bson.M{"$unset": bson.M{"team_id": ""}},
	)

	c.JSON(http.StatusOK, gin.H{"message": "Member removed from team"})
}
