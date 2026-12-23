package services

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"go-hephaestus/internal/config"
	"go-hephaestus/internal/core/domain"
	"go-hephaestus/internal/logger"
	"go-hephaestus/internal/repository"
)

type AuthService struct {
	userRepo     *repository.UserRepository
	configRepo   *repository.ConfigRepository
	emailService *EmailService
	setupMu      sync.Mutex
}

func NewAuthService(userRepo *repository.UserRepository, configRepo *repository.ConfigRepository, emailService *EmailService) *AuthService {
	return &AuthService{
		userRepo:     userRepo,
		configRepo:   configRepo,
		emailService: emailService,
	}
}

// ErrMFARequired signals that the password is valid but a TOTP code is needed.
var ErrMFARequired = errors.New("MFA code required")

// ErrEmailNotVerified signals that the account email must be verified first.
var ErrEmailNotVerified = errors.New("email address is not verified; check your inbox or ask an admin to resend the verification email")

func (s *AuthService) Login(ctx context.Context, username, password, mfaCode string, neverExpire bool, ipAddress ...string) (*domain.User, string, error) {
	ip := ""
	if len(ipAddress) > 0 && ipAddress[0] != "" {
		ip = ipAddress[0]
	} else if ctxIp, ok := ctx.Value(domain.ClientIPContextKey{}).(string); ok {
		ip = ctxIp
	}

	user, err := s.userRepo.GetByUsername(ctx, username)
	if err != nil {
		logger.Warn("Auth", fmt.Sprintf("Login failed: Username '%s' not found", username))
		_ = s.userRepo.LogActivity(ctx, "Auth", "Login Failed", fmt.Sprintf("Username '%s' not found", username), "FAILED", nil, ip)
		return nil, "", errors.New("invalid username or password")
	}

	if !config.CheckPasswordHash(password, user.PasswordHash) {
		logger.Warn("Auth", fmt.Sprintf("Login failed: Incorrect password for user '%s'", username))
		_ = s.userRepo.LogActivity(ctx, "Auth", "Login Failed", fmt.Sprintf("Incorrect password for '%s'", username), "FAILED", &user.ID, ip)
		return nil, "", errors.New("invalid username or password")
	}

	if user.Email != "" && !user.EmailVerified && s.emailService != nil && s.emailService.Enabled(ctx) {
		return nil, "", ErrEmailNotVerified
	}

	if user.MFAEnabled {
		if mfaCode == "" {
			return nil, "", ErrMFARequired
		}
		step, ok := VerifyTOTP(user.MFASecret, mfaCode)
		if !ok || step <= user.MFALastStep {
			logger.Warn("Auth", fmt.Sprintf("Login failed: Invalid or reused MFA code for user '%s'", username))
			_ = s.userRepo.LogActivity(ctx, "Auth", "Login Failed", fmt.Sprintf("Invalid MFA code for '%s'", username), "FAILED", &user.ID, ip)
			return nil, "", errors.New("invalid MFA code")
		}
		_ = s.userRepo.UpdateMFALastStep(ctx, user.ID, step)
	}

	// Generate secure 32-byte session token
	tokenBytes := make([]byte, 32)
	if _, err := rand.Read(tokenBytes); err != nil {
		return nil, "", fmt.Errorf("failed to generate session token: %w", err)
	}
	rawToken := hex.EncodeToString(tokenBytes)
	tokenHash := config.HashToken(rawToken)

	// Session duration (HCP-SEC-007): max 30 days if rememberMe/neverExpire, otherwise 24 hours
	duration := 24 * time.Hour
	if neverExpire {
		duration = 30 * 24 * time.Hour
	}
	_, err = s.userRepo.CreateSession(ctx, user.ID, tokenHash, duration)
	if err != nil {
		return nil, "", fmt.Errorf("failed to create session: %w", err)
	}

	logger.Info("Auth", fmt.Sprintf("Login success: User '%s' authenticated (neverExpire=%t)", username, neverExpire))
	_ = s.userRepo.LogActivity(ctx, "Auth", "Login Success", fmt.Sprintf("User '%s' logged in", username), "SUCCESS", &user.ID, ip)
	return user, rawToken, nil
}

func (s *AuthService) Logout(ctx context.Context, rawToken string, ipAddress ...string) error {
	ip := ""
	if len(ipAddress) > 0 && ipAddress[0] != "" {
		ip = ipAddress[0]
	} else if ctxIp, ok := ctx.Value(domain.ClientIPContextKey{}).(string); ok {
		ip = ctxIp
	}

	tokenHash := config.HashToken(rawToken)
	_, user, err := s.userRepo.GetSessionByToken(ctx, tokenHash)
	if err == nil && user != nil {
		logger.Info("Auth", fmt.Sprintf("User '%s' logged out", user.Username))
		_ = s.userRepo.LogActivity(ctx, "Auth", "Logout", fmt.Sprintf("User '%s' logged out", user.Username), "SUCCESS", &user.ID, ip)
	}
	return s.userRepo.DeleteSession(ctx, tokenHash)
}

func (s *AuthService) ValidateSession(ctx context.Context, rawToken string) (*domain.User, error) {
	tokenHash := config.HashToken(rawToken)
	_, user, err := s.userRepo.GetSessionByToken(ctx, tokenHash)
	if err != nil {
		return nil, errors.New("invalid or expired session")
	}
	return user, nil
}

func (s *AuthService) ChangePassword(ctx context.Context, userID int, oldPassword, newPassword string, ipAddress ...string) error {
	ip := ""
	if len(ipAddress) > 0 && ipAddress[0] != "" {
		ip = ipAddress[0]
	} else if ctxIp, ok := ctx.Value(domain.ClientIPContextKey{}).(string); ok {
		ip = ctxIp
	}

	user, err := s.userRepo.GetByID(ctx, userID)
	if err != nil {
		return errors.New("user not found")
	}

	if !config.CheckPasswordHash(oldPassword, user.PasswordHash) {
		logger.Warn("Auth", fmt.Sprintf("Password change failed for user '%s': current password incorrect", user.Username))
		return errors.New("current password is incorrect")
	}

	if len(newPassword) < 10 {
		return errors.New("new password must be at least 10 characters")
	}

	newHash, err := config.HashPassword(newPassword)
	if err != nil {
		return fmt.Errorf("failed to hash password: %w", err)
	}

	err = s.userRepo.UpdatePassword(ctx, userID, newHash, false)
	if err == nil {
		logger.Info("Auth", fmt.Sprintf("User '%s' changed password successfully", user.Username))
		_ = s.userRepo.LogActivity(ctx, "User", "Change Password", "User changed password successfully", "SUCCESS", &userID, ip)
	}
	return err
}

func (s *AuthService) IsSetupCompleted(ctx context.Context) bool {
	val, err := s.configRepo.GetAppConfig(ctx, "setup_completed")
	if err != nil {
		return false
	}
	return val == "true"
}

func (s *AuthService) CompleteSetup(ctx context.Context, adminUsername, adminPassword string, ipAddress ...string) (*domain.User, string, error) {
	ip := ""
	if len(ipAddress) > 0 && ipAddress[0] != "" {
		ip = ipAddress[0]
	} else if ctxIp, ok := ctx.Value(domain.ClientIPContextKey{}).(string); ok {
		ip = ctxIp
	}

	// Atomic lock to eliminate setup race conditions (HCP-SEC-011)
	s.setupMu.Lock()
	defer s.setupMu.Unlock()

	if s.IsSetupCompleted(ctx) {
		return nil, "", errors.New("setup has already been completed")
	}

	adminUsername = strings.TrimSpace(adminUsername)
	adminPassword = strings.TrimSpace(adminPassword)
	if adminUsername == "" || adminPassword == "" {
		return nil, "", errors.New("admin username and password are required")
	}

	if len(adminPassword) < 10 {
		return nil, "", errors.New("admin password must be at least 10 characters")
	}

	hash, err := config.HashPassword(adminPassword)
	if err != nil {
		return nil, "", err
	}

	user, err := s.userRepo.CreateInitialAdmin(ctx, adminUsername, hash)
	if err != nil {
		return nil, "", fmt.Errorf("failed to create admin user: %w", err)
	}

	logger.Info("Setup", fmt.Sprintf("Initial setup completed. Master admin '%s' initialized", adminUsername))
	_ = s.userRepo.LogActivity(ctx, "Setup", "Initial Setup Completed", fmt.Sprintf("Admin user '%s' created", adminUsername), "SUCCESS", &user.ID, ip)

	// Auto-login newly created admin with standard 24h session
	tokenBytes := make([]byte, 32)
	if _, err := rand.Read(tokenBytes); err != nil {
		return nil, "", fmt.Errorf("setup completed, but auto-login failed; please sign in: %w", err)
	}
	rawToken := hex.EncodeToString(tokenBytes)
	tokenHash := config.HashToken(rawToken)
	if _, err := s.userRepo.CreateSession(ctx, user.ID, tokenHash, 24*time.Hour); err != nil {
		return nil, "", fmt.Errorf("setup completed, but auto-login failed; please sign in: %w", err)
	}

	return user, rawToken, nil
}

// ==================== MFA ====================

func (s *AuthService) MFAStatus(ctx context.Context, userID int) (bool, error) {
	user, err := s.userRepo.GetByID(ctx, userID)
	if err != nil {
		return false, errors.New("user not found")
	}
	return user.MFAEnabled, nil
}

// MFASetup generates a new pending secret; MFA is not active until confirmed with a valid code.
func (s *AuthService) MFASetup(ctx context.Context, userID int) (string, string, error) {
	user, err := s.userRepo.GetByID(ctx, userID)
	if err != nil {
		return "", "", errors.New("user not found")
	}
	secret, err := GenerateTOTPSecret()
	if err != nil {
		return "", "", err
	}
	if err := s.userRepo.SetPendingMFASecret(ctx, userID, secret); err != nil {
		return "", "", err
	}
	return secret, TOTPProvisioningURI("Hephaestus Control Panel", user.Username, secret), nil
}

func (s *AuthService) MFAEnable(ctx context.Context, userID int, code string, ipAddress ...string) error {
	ip := ""
	if len(ipAddress) > 0 {
		ip = ipAddress[0]
	}
	user, err := s.userRepo.GetByID(ctx, userID)
	if err != nil {
		return errors.New("user not found")
	}
	if user.MFASecret == "" {
		return errors.New("MFA setup has not been started")
	}
	step, ok := VerifyTOTP(user.MFASecret, code)
	if !ok {
		return errors.New("invalid MFA code")
	}
	if err := s.userRepo.EnableMFA(ctx, userID, step); err != nil {
		return err
	}
	_ = s.userRepo.LogActivity(ctx, "Auth", "MFA Enabled", fmt.Sprintf("User '%s' enabled MFA", user.Username), "SUCCESS", &userID, ip)
	return nil
}

func (s *AuthService) MFADisable(ctx context.Context, userID int, code string, ipAddress ...string) error {
	ip := ""
	if len(ipAddress) > 0 {
		ip = ipAddress[0]
	}
	user, err := s.userRepo.GetByID(ctx, userID)
	if err != nil {
		return errors.New("user not found")
	}
	if !user.MFAEnabled {
		return errors.New("MFA is not enabled")
	}
	step, ok := VerifyTOTP(user.MFASecret, code)
	if !ok || step <= user.MFALastStep {
		return errors.New("invalid MFA code")
	}
	if err := s.userRepo.DisableMFA(ctx, userID); err != nil {
		return err
	}
	_ = s.userRepo.LogActivity(ctx, "Auth", "MFA Disabled", fmt.Sprintf("User '%s' disabled MFA", user.Username), "SUCCESS", &userID, ip)
	return nil
}

// MFAResetByAdmin disables MFA for another user and invalidates their sessions.
func (s *AuthService) MFAResetByAdmin(ctx context.Context, actorID, targetID int, ipAddress ...string) error {
	ip := ""
	if len(ipAddress) > 0 {
		ip = ipAddress[0]
	}
	user, err := s.userRepo.GetByID(ctx, targetID)
	if err != nil {
		return errors.New("user not found")
	}
	if err := s.userRepo.DisableMFA(ctx, targetID); err != nil {
		return err
	}
	_ = s.userRepo.DeleteUserSessions(ctx, targetID)
	_ = s.userRepo.LogActivity(ctx, "Auth", "MFA Reset", fmt.Sprintf("Admin reset MFA for user '%s'", user.Username), "SUCCESS", &actorID, ip)
	return nil
}

// ==================== Email verification ====================

// IssueEmailVerification stores a fresh token and emails a verification link.
func (s *AuthService) IssueEmailVerification(ctx context.Context, userID int, baseURL string) error {
	user, err := s.userRepo.GetByID(ctx, userID)
	if err != nil {
		return errors.New("user not found")
	}
	if user.Email == "" {
		return errors.New("user has no email address")
	}
	if s.emailService == nil || !s.emailService.Enabled(ctx) {
		return errors.New("SMTP is not configured or disabled")
	}

	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return err
	}
	raw := hex.EncodeToString(buf)
	if err := s.userRepo.CreateEmailToken(ctx, userID, config.HashToken(raw), 24*time.Hour); err != nil {
		return err
	}
	link := strings.TrimRight(baseURL, "/") + "/verify-email?token=" + raw
	if err := s.emailService.SendVerification(ctx, user.Email, user.Username, link); err != nil {
		return fmt.Errorf("failed to send verification email: %w", err)
	}
	return nil
}

// VerifyEmail consumes a verification token and marks the account email verified.
func (s *AuthService) VerifyEmail(ctx context.Context, rawToken string) error {
	rawToken = strings.TrimSpace(rawToken)
	if rawToken == "" {
		return errors.New("verification token is required")
	}
	userID, err := s.userRepo.ConsumeEmailToken(ctx, config.HashToken(rawToken))
	if err != nil {
		return errors.New("invalid or expired verification link")
	}
	_ = s.userRepo.LogActivity(ctx, "Auth", "Email Verified", fmt.Sprintf("User ID %d verified email", userID), "SUCCESS", &userID)
	return nil
}
