package discover

import (
	"encoding/base64"
	"fmt"
	"net/http"

	"server/internal/api/helpers"
	"server/internal/errors"
	"server/internal/user"

	"github.com/gin-gonic/gin"
	"rsc.io/qr"
)

// withProfiles calls fn with the user, if accounts can be connected.
func (h *Handler) withProfiles(c *gin.Context, fn func(userID uint) error) {
	helpers.WithUser(c, func(user *user.User) error {
		if h.profiles == nil {
			return fmt.Errorf("%w: Telegram profiles are not set up", errors.ErrUnavailable)
		}
		return fn(user.ID)
	})
}

func (h *Handler) respondProfile(c *gin.Context, userID uint) error {
	response := TelegramProfileResponse{Available: h.profiles != nil}
	if h.profiles != nil {
		// Read first, because it ends when the profile is stored.
		login := h.profiles.Login(userID)
		connected, err := h.profiles.Get(c, userID)
		if err != nil {
			return err
		}
		if connected != nil {
			response.Connected, response.Name, response.Username = true, connected.Name, connected.Username
		} else if login != nil {
			response.Login = &TelegramLoginResponse{Status: login.Status, WrongPassword: login.WrongPassword, Error: login.Error}
			if login.URL != "" {
				code, err := qr.Encode(login.URL, qr.M)
				if err != nil {
					return err
				}
				response.Login.QRCode = "data:image/png;base64," + base64.StdEncoding.EncodeToString(code.PNG())
			}
		}
	}
	c.Header("Cache-Control", "no-store") // The code signs in.
	helpers.RespondJSON(c, http.StatusOK, response)
	return nil
}

// GetTelegramProfile godoc
// @Summary Get the user's Telegram account and the state of signing in to it
// @Tags discover
// @Security BearerAuth
// @Produce json
// @Success 200 {object} TelegramProfileResponse
// @Failure 401 {object} errors.ErrorResponse
// @Router /discover/telegram/profile [get]
// @ID GetDiscoverTelegramProfile
func (h *Handler) GetTelegramProfile(c *gin.Context) {
	helpers.WithUser(c, func(user *user.User) error { return h.respondProfile(c, user.ID) })
}

// DeleteTelegramProfile godoc
// @Summary Sign out of the user's Telegram account
// @Description Also removes its chats from the feed. Saved images stay.
// @Tags discover
// @Security BearerAuth
// @Success 204
// @Failure 401 {object} errors.ErrorResponse
// @Failure 503 {object} errors.ErrorResponse
// @Router /discover/telegram/profile [delete]
// @ID DeleteDiscoverTelegramProfile
func (h *Handler) DeleteTelegramProfile(c *gin.Context) {
	h.withProfiles(c, func(userID uint) error {
		if err := h.profiles.Disconnect(c, userID); err != nil {
			return err
		}
		c.Status(http.StatusNoContent)
		return nil
	})
}

// PostTelegramLogin godoc
// @Summary Start to sign in to a Telegram account with a QR code
// @Description The code and what is needed next are in the profile. It has to be read again until the account is connected.
// @Tags discover
// @Security BearerAuth
// @Produce json
// @Success 200 {object} TelegramProfileResponse
// @Failure 400 {object} errors.ErrorResponse
// @Failure 401 {object} errors.ErrorResponse
// @Failure 503 {object} errors.ErrorResponse
// @Router /discover/telegram/profile/login [post]
// @ID PostDiscoverTelegramLogin
func (h *Handler) PostTelegramLogin(c *gin.Context) {
	h.withProfiles(c, func(userID uint) error {
		if err := h.profiles.StartLogin(c, userID); err != nil {
			return err
		}
		return h.respondProfile(c, userID)
	})
}

// DeleteTelegramLogin godoc
// @Summary Stop signing in to a Telegram account
// @Tags discover
// @Security BearerAuth
// @Success 204
// @Failure 401 {object} errors.ErrorResponse
// @Failure 503 {object} errors.ErrorResponse
// @Router /discover/telegram/profile/login [delete]
// @ID DeleteDiscoverTelegramLogin
func (h *Handler) DeleteTelegramLogin(c *gin.Context) {
	h.withProfiles(c, func(userID uint) error {
		h.profiles.CancelLogin(userID)
		c.Status(http.StatusNoContent)
		return nil
	})
}

// PostTelegramPassword godoc
// @Summary Enter the password of an account with two-step verification
// @Description It is only passed on to Telegram.
// @Tags discover
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param password body TelegramPasswordRequest true "Password"
// @Success 200 {object} TelegramProfileResponse
// @Failure 400 {object} errors.ErrorResponse
// @Failure 401 {object} errors.ErrorResponse
// @Failure 503 {object} errors.ErrorResponse
// @Router /discover/telegram/profile/password [post]
// @ID PostDiscoverTelegramPassword
func (h *Handler) PostTelegramPassword(c *gin.Context) {
	h.withProfiles(c, func(userID uint) error {
		var request TelegramPasswordRequest
		if err := helpers.GetJSON(c, &request, "Password"); err != nil {
			return err
		}
		if err := h.profiles.EnterPassword(c, userID, request.Password); err != nil {
			return err
		}
		return h.respondProfile(c, userID)
	})
}

// ListTelegramChats godoc
// @Summary List chats of the user's Telegram account
// @Description Also tells which ones are in the feed.
// @Tags discover
// @Security BearerAuth
// @Produce json
// @Param provider query string true "Kind of chats" Enums(telegram_dm, telegram_my_group, telegram_my_channel)
// @Success 200 {array} TelegramChatResponse
// @Failure 401 {object} errors.ErrorResponse
// @Failure 403 {object} errors.ErrorResponse
// @Failure 503 {object} errors.ErrorResponse
// @Router /discover/telegram/chats [get]
// @ID ListDiscoverTelegramChats
func (h *Handler) ListTelegramChats(c *gin.Context) {
	h.withProfiles(c, func(userID uint) error {
		chats, err := h.profiles.Chats(c, userID, c.Query("provider"))
		if err != nil {
			return err
		}
		added, err := h.service.SourcesByKey(c, userID)
		if err != nil {
			return err
		}
		response := make([]TelegramChatResponse, len(chats))
		for i, chat := range chats {
			response[i] = TelegramChatResponse{Ref: chat.Ref, Title: chat.Title, SourceID: added[chat.Key]}
		}
		helpers.RespondJSON(c, http.StatusOK, response)
		return nil
	})
}
