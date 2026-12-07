package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/atRestaurant/line-money-manager/backend/config"
	"github.com/atRestaurant/line-money-manager/backend/internal/dto"
	"github.com/atRestaurant/line-money-manager/backend/internal/middleware"
	"github.com/atRestaurant/line-money-manager/backend/internal/repository"
	"github.com/golang-jwt/jwt/v5"
	"gorm.io/gorm"
)

var (
	ErrInvalidLiffToken = errors.New("invalid LINE ID token")
	ErrUserNotEnrolled  = errors.New("user not registered via LINE bot")
)

type lineVerifyResponse struct {
	Sub     string `json:"sub"`
	Name    string `json:"name"`
	Picture string `json:"picture"`
	Error   string `json:"error"`
}

type CategoryCacheInvalidator interface {
	InvalidateUserCategories(ctx context.Context, userID uint64)
}

type AuthService struct {
	cfg            *config.Config
	userRepo       *repository.UserRepository
	searchSvc      *SearchService
	catInvalidator CategoryCacheInvalidator
	unlinkRichMenu func(lineUserID string) error
	httpClient     *http.Client
}

func NewAuthService(cfg *config.Config, userRepo *repository.UserRepository) *AuthService {
	return &AuthService{
		cfg:        cfg,
		userRepo:   userRepo,
		httpClient: &http.Client{Timeout: 10 * time.Second},
	}
}

func (s *AuthService) SetSearchService(searchSvc *SearchService) {
	s.searchSvc = searchSvc
}

func (s *AuthService) SetCategoryCacheInvalidator(inv CategoryCacheInvalidator) {
	s.catInvalidator = inv
}

func (s *AuthService) SetRichMenuUnlinker(fn func(lineUserID string) error) {
	s.unlinkRichMenu = fn
}

func (s *AuthService) DeleteAccount(ctx context.Context, userID uint64) error {
	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		return err
	}
	if err := s.userRepo.DeleteByLineID(ctx, user.LineUserID); err != nil {
		return err
	}
	if s.catInvalidator != nil {
		s.catInvalidator.InvalidateUserCategories(ctx, userID)
	}
	if s.searchSvc != nil {
		s.searchSvc.DeleteUserTransactionsAsync(userID)
	}
	if s.unlinkRichMenu != nil {
		_ = s.unlinkRichMenu(user.LineUserID)
	}
	return nil
}

func (s *AuthService) AuthenticateLiff(ctx context.Context, idToken string) (*dto.LiffAuthResponse, error) {
	verified, err := s.verifyLineIDToken(ctx, idToken)
	if err != nil {
		return nil, err
	}

	user, err := s.userRepo.FindByLineID(ctx, verified.Sub)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrUserNotEnrolled
		}
		return nil, err
	}

	// Keep display name & picture fresh
	if verified.Name != "" || verified.Picture != "" {
		_ = s.userRepo.UpdateFields(ctx, user.LineUserID, map[string]any{
			"display_name": verified.Name,
			"picture_url":  verified.Picture,
		})
		user.DisplayName = verified.Name
		user.PictureURL = verified.Picture
	}

	now := time.Now()
	claims := middleware.JWTClaims{
		UserID:     user.ID,
		LineUserID: user.LineUserID,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    middleware.JWTIssuer,
			Subject:   strconv.FormatUint(user.ID, 10),
			IssuedAt:  jwt.NewNumericDate(now),
			NotBefore: jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(s.cfg.JWTTTL)),
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := token.SignedString([]byte(s.cfg.JWTSecret))
	if err != nil {
		return nil, fmt.Errorf("sign jwt: %w", err)
	}

	return &dto.LiffAuthResponse{
		AccessToken: signed,
		User: dto.AuthUserResponse{
			ID:               user.ID,
			LineUserID:       user.LineUserID,
			DisplayName:      user.DisplayName,
			PictureURL:       user.PictureURL,
			CurrencyCode:     user.CurrencyCode(),
			CurrencySymbol:   user.CurrencySymbol(),
			CurrencyDecimals: user.CurrencyDecimals(),
			LanguageCode:     user.LanguageCode(),
			Timezone:         user.Timezone,
			CarrierCode:      user.CarrierCode,
		},
	}, nil
}

func (s *AuthService) verifyLineIDToken(ctx context.Context, idToken string) (*lineVerifyResponse, error) {
	form := url.Values{}
	form.Set("id_token", idToken)
	form.Set("client_id", s.cfg.LineChannelID)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.line.me/oauth2/v2.1/verify", strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("verify line id token: %w", err)
	}
	defer resp.Body.Close()

	var payload lineVerifyResponse
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return nil, ErrInvalidLiffToken
	}
	if resp.StatusCode != http.StatusOK || payload.Sub == "" {
		return nil, ErrInvalidLiffToken
	}
	return &payload, nil
}
